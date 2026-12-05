package app

import (
	"encoding/json"
	"net/http"
	"path/filepath"
	"strconv"
	"testing"
	"time"

	"school-management/internal/database"
)

// TestLoginLocksOutAfterRepeatedFailures checks the password-guessing limit:
// once maxLoginFailures wrong passwords have been tried for one username, even
// the CORRECT password is refused until the lockout expires.
func TestLoginLocksOutAfterRepeatedFailures(t *testing.T) {
	_, handler := newTestServer(t)
	wrong := `{"username":"admin","password":"DefinitelyNotThePassword1!"}`

	for attempt := 1; attempt <= maxLoginFailures; attempt++ {
		recorder := performRequest(handler, http.MethodPost, "/api/login", wrong, nil)
		if recorder.Code != http.StatusUnauthorized {
			t.Fatalf("attempt %d: expected 401, got %d", attempt, recorder.Code)
		}
	}

	correct := `{"username":"admin","password":"Admin123!"}`
	recorder := performRequest(handler, http.MethodPost, "/api/login", correct, nil)
	if recorder.Code != http.StatusTooManyRequests {
		t.Fatalf("expected 429 once locked out, got %d: %s", recorder.Code, recorder.Body.String())
	}
}

// TestSuccessfulLoginClearsEarlierFailures makes sure an ordinary typo does not
// slowly build up towards a lockout.
func TestSuccessfulLoginClearsEarlierFailures(t *testing.T) {
	_, handler := newTestServer(t)
	wrong := `{"username":"teacher","password":"wrong-password"}`
	correct := `{"username":"teacher","password":"Teacher123!"}`

	// A few failures, then a success, then the same number of failures again.
	for round := 0; round < 2; round++ {
		for i := 0; i < maxLoginFailures-1; i++ {
			performRequest(handler, http.MethodPost, "/api/login", wrong, nil)
		}
		recorder := performRequest(handler, http.MethodPost, "/api/login", correct, nil)
		if recorder.Code != http.StatusOK {
			t.Fatalf("round %d: correct password should still work, got %d", round, recorder.Code)
		}
	}
}

// TestSessionSurvivesServerRestart opens the same database file with a brand
// new App, which is exactly what happens when the server is restarted. The
// cookie issued before the restart must still be accepted afterwards.
func TestSessionSurvivesServerRestart(t *testing.T) {
	dbPath := filepath.Join(t.TempDir(), "school.db")

	firstDB, err := database.Open(dbPath)
	if err != nil {
		t.Fatalf("open database: %v", err)
	}
	firstRun := New(firstDB)
	cookie := loginForTest(t, firstRun.Handler(), "admin", "Admin123!")
	if err := firstDB.Close(); err != nil {
		t.Fatalf("close database: %v", err)
	}

	secondDB, err := database.Open(dbPath)
	if err != nil {
		t.Fatalf("reopen database: %v", err)
	}
	t.Cleanup(func() { _ = secondDB.Close() })
	secondRun := New(secondDB)

	recorder := performRequest(secondRun.Handler(), http.MethodGet, "/api/me", "", cookie)
	if recorder.Code != http.StatusOK {
		t.Fatalf("session should survive a restart, got %d: %s", recorder.Code, recorder.Body.String())
	}
}

// TestDeletingStudentRevokesTheirSession proves the ON DELETE CASCADE rule on
// the sessions table does its job: removing an account immediately invalidates
// any browser still holding that account's cookie.
func TestDeletingStudentRevokesTheirSession(t *testing.T) {
	application, handler := newTestServer(t)
	studentCookie := loginForTest(t, handler, "student", "Student123!")

	// The cookie works to begin with.
	if recorder := performRequest(handler, http.MethodGet, "/api/me", "", studentCookie); recorder.Code != http.StatusOK {
		t.Fatalf("student session should start out valid, got %d", recorder.Code)
	}

	var studentID int64
	if err := application.db.QueryRow(`SELECT id FROM students WHERE student_code = 'STD-00001'`).Scan(&studentID); err != nil {
		t.Fatalf("find demo student: %v", err)
	}

	adminCookie := loginForTest(t, handler, "admin", "Admin123!")
	target := "/api/students/" + strconv.FormatInt(studentID, 10)
	if recorder := performRequest(handler, http.MethodDelete, target, "", adminCookie); recorder.Code != http.StatusOK {
		t.Fatalf("admin should be able to delete the student, got %d", recorder.Code)
	}

	// The deleted student's cookie must now be rejected.
	recorder := performRequest(handler, http.MethodGet, "/api/me", "", studentCookie)
	if recorder.Code != http.StatusUnauthorized {
		t.Fatalf("deleted account should lose its session, got %d: %s", recorder.Code, recorder.Body.String())
	}
}

// TestExpiredSessionsAreRejectedAndCleanedUp backdates a session so it counts
// as expired, then checks both that it stops working and that the tidy-up
// routine removes the row.
func TestExpiredSessionsAreRejectedAndCleanedUp(t *testing.T) {
	application, handler := newTestServer(t)
	cookie := loginForTest(t, handler, "teacher", "Teacher123!")

	past := time.Now().Add(-2 * time.Hour).UTC().Format(time.RFC3339)
	if _, err := application.db.Exec(`UPDATE sessions SET expires_at = ?`, past); err != nil {
		t.Fatalf("backdate session: %v", err)
	}

	if recorder := performRequest(handler, http.MethodGet, "/api/me", "", cookie); recorder.Code != http.StatusUnauthorized {
		t.Fatalf("expired session should be refused, got %d", recorder.Code)
	}

	if err := application.DeleteExpiredSessions(); err != nil {
		t.Fatalf("delete expired sessions: %v", err)
	}
	var remaining int
	if err := application.db.QueryRow(`SELECT COUNT(*) FROM sessions`).Scan(&remaining); err != nil {
		t.Fatalf("count sessions: %v", err)
	}
	if remaining != 0 {
		t.Fatalf("expected the expired row to be removed, %d still there", remaining)
	}
}

// TestLogoutRemovesTheSessionRow confirms logging out deletes the session on
// the server, so a copied cookie cannot be reused afterwards.
func TestLogoutRemovesTheSessionRow(t *testing.T) {
	application, handler := newTestServer(t)
	cookie := loginForTest(t, handler, "admin", "Admin123!")

	if recorder := performRequest(handler, http.MethodPost, "/api/logout", "", cookie); recorder.Code != http.StatusOK {
		t.Fatalf("logout should succeed, got %d", recorder.Code)
	}

	var remaining int
	if err := application.db.QueryRow(`SELECT COUNT(*) FROM sessions`).Scan(&remaining); err != nil {
		t.Fatalf("count sessions: %v", err)
	}
	if remaining != 0 {
		t.Fatalf("logout should delete the session row, %d still there", remaining)
	}

	if recorder := performRequest(handler, http.MethodGet, "/api/me", "", cookie); recorder.Code != http.StatusUnauthorized {
		t.Fatalf("the old cookie should no longer work, got %d", recorder.Code)
	}
}

// registerStudentForTest creates one student through the API and returns the
// numeric id the reset route needs in its path, plus the generated login ID.
func registerStudentForTest(t *testing.T, handler http.Handler, adminCookie *http.Cookie, roll int) (int64, string) {
	t.Helper()
	classResponse := performRequest(handler, http.MethodGet, "/api/classes", "", adminCookie)
	var classPayload struct {
		Classes []Class `json:"classes"`
	}
	if err := json.Unmarshal(classResponse.Body.Bytes(), &classPayload); err != nil {
		t.Fatal(err)
	}
	if len(classPayload.Classes) == 0 {
		t.Fatal("expected a seeded class")
	}
	body := `{"full_name":"Reset Target","roll_number":` + strconv.Itoa(roll) +
		`,"class_id":` + strconv.FormatInt(classPayload.Classes[0].ID, 10) +
		`,"date_of_birth":"","father_name":"Test Father","mother_name":"Test Mother",` +
		`"guardian_phone":"01700000000","password":"StrongPass123"}`
	created := performRequest(handler, http.MethodPost, "/api/students", body, adminCookie)
	if created.Code != http.StatusCreated {
		t.Fatalf("create student status = %d: %s", created.Code, created.Body.String())
	}
	var createdPayload struct {
		StudentID string `json:"student_id"`
		LoginID   string `json:"login_id"`
	}
	if err := json.Unmarshal(created.Body.Bytes(), &createdPayload); err != nil {
		t.Fatal(err)
	}
	// The create response carries the STD-00007 style code, not the row id, so
	// the list is used to turn one into the other.
	listResponse := performRequest(handler, http.MethodGet, "/api/students", "", adminCookie)
	var listPayload struct {
		Students []Student `json:"students"`
	}
	if err := json.Unmarshal(listResponse.Body.Bytes(), &listPayload); err != nil {
		t.Fatal(err)
	}
	for _, student := range listPayload.Students {
		if student.StudentCode == createdPayload.StudentID {
			return student.ID, createdPayload.LoginID
		}
	}
	t.Fatalf("newly created %s is missing from the student list", createdPayload.StudentID)
	return 0, ""
}

// TestAdminResetsStudentPassword is the whole point of the route: a pupil who
// has forgotten a password gets a working one back, and the sessions opened
// under the old password stop working at the same moment.
func TestAdminResetsStudentPassword(t *testing.T) {
	_, handler := newTestServer(t)
	adminCookie := loginForTest(t, handler, "admin", "Admin123!")
	studentID, loginID := registerStudentForTest(t, handler, adminCookie, 91)

	// The pupil is signed in somewhere before the reset happens.
	studentCookie := loginForTest(t, handler, loginID, "StrongPass123")
	if live := performRequest(handler, http.MethodGet, "/api/students", "", studentCookie); live.Code != http.StatusOK {
		t.Fatalf("the student session should work before the reset, got %d", live.Code)
	}

	target := "/api/students/" + strconv.FormatInt(studentID, 10) + "/password"
	reset := performRequest(handler, http.MethodPut, target, `{"password":"BrandNewPass9"}`, adminCookie)
	if reset.Code != http.StatusOK {
		t.Fatalf("reset status = %d: %s", reset.Code, reset.Body.String())
	}

	// The old password is refused...
	old := performRequest(handler, http.MethodPost, "/api/login",
		`{"username":"`+loginID+`","password":"StrongPass123"}`, nil)
	if old.Code != http.StatusUnauthorized {
		t.Fatalf("the old password should be refused, got %d", old.Code)
	}
	// ...the new one works (loginForTest fails the test if it does not)...
	loginForTest(t, handler, loginID, "BrandNewPass9")
	// ...and the browser that was already signed in has been turned out.
	stale := performRequest(handler, http.MethodGet, "/api/students", "", studentCookie)
	if stale.Code != http.StatusUnauthorized {
		t.Fatalf("the pre-reset session should be revoked, got %d", stale.Code)
	}
}

// TestResetPasswordRejectsWeakPassword checks the eight-character rule, and
// that a refused reset leaves the existing password alone.
func TestResetPasswordRejectsWeakPassword(t *testing.T) {
	_, handler := newTestServer(t)
	adminCookie := loginForTest(t, handler, "admin", "Admin123!")
	studentID, loginID := registerStudentForTest(t, handler, adminCookie, 92)

	target := "/api/students/" + strconv.FormatInt(studentID, 10) + "/password"
	recorder := performRequest(handler, http.MethodPut, target, `{"password":"short"}`, adminCookie)
	if recorder.Code != http.StatusBadRequest {
		t.Fatalf("weak password status = %d, want 400", recorder.Code)
	}
	loginForTest(t, handler, loginID, "StrongPass123")
}

// TestOnlyAdminCanResetAPassword is the important one: resetting someone's
// password is exactly the kind of route a pupil would try to call directly.
func TestOnlyAdminCanResetAPassword(t *testing.T) {
	_, handler := newTestServer(t)
	adminCookie := loginForTest(t, handler, "admin", "Admin123!")
	studentID, loginID := registerStudentForTest(t, handler, adminCookie, 93)
	target := "/api/students/" + strconv.FormatInt(studentID, 10) + "/password"
	attempt := `{"password":"TakenOverPass1"}`

	studentCookie := loginForTest(t, handler, loginID, "StrongPass123")
	if got := performRequest(handler, http.MethodPut, target, attempt, studentCookie); got.Code != http.StatusForbidden {
		t.Fatalf("student reset status = %d, want 403", got.Code)
	}
	teacherCookie := loginForTest(t, handler, "teacher", "Teacher123!")
	if got := performRequest(handler, http.MethodPut, target, attempt, teacherCookie); got.Code != http.StatusForbidden {
		t.Fatalf("teacher reset status = %d, want 403", got.Code)
	}
	if got := performRequest(handler, http.MethodPut, target, attempt, nil); got.Code != http.StatusUnauthorized {
		t.Fatalf("signed-out reset status = %d, want 401", got.Code)
	}
	// None of those attempts changed the password.
	loginForTest(t, handler, loginID, "StrongPass123")
}

// TestResetPasswordClearsTheLockout covers the case that actually happens: a
// pupil guesses five times, locks the account, and only then asks for help.
// Without clearing the counter the new password would be refused for fifteen
// minutes and the reset would look broken.
func TestResetPasswordClearsTheLockout(t *testing.T) {
	_, handler := newTestServer(t)
	adminCookie := loginForTest(t, handler, "admin", "Admin123!")
	studentID, loginID := registerStudentForTest(t, handler, adminCookie, 94)

	wrong := `{"username":"` + loginID + `","password":"NotTheRightOne1"}`
	for attempt := 1; attempt <= maxLoginFailures; attempt++ {
		performRequest(handler, http.MethodPost, "/api/login", wrong, nil)
	}
	locked := performRequest(handler, http.MethodPost, "/api/login",
		`{"username":"`+loginID+`","password":"StrongPass123"}`, nil)
	if locked.Code != http.StatusTooManyRequests {
		t.Fatalf("the account should be locked out by now, got %d", locked.Code)
	}

	target := "/api/students/" + strconv.FormatInt(studentID, 10) + "/password"
	reset := performRequest(handler, http.MethodPut, target, `{"password":"BrandNewPass9"}`, adminCookie)
	if reset.Code != http.StatusOK {
		t.Fatalf("reset status = %d: %s", reset.Code, reset.Body.String())
	}
	loginForTest(t, handler, loginID, "BrandNewPass9")
}

// TestResetPasswordForUnknownStudent separates "no such student" from a real
// database fault, so a mistyped id reads as 404 rather than 500.
func TestResetPasswordForUnknownStudent(t *testing.T) {
	_, handler := newTestServer(t)
	adminCookie := loginForTest(t, handler, "admin", "Admin123!")
	recorder := performRequest(handler, http.MethodPut, "/api/students/999999/password",
		`{"password":"BrandNewPass9"}`, adminCookie)
	if recorder.Code != http.StatusNotFound {
		t.Fatalf("unknown student status = %d, want 404", recorder.Code)
	}
}

// TestResetPasswordForStudentWithoutLogin covers seeded pupils who have a
// student record but no login account. There is nothing to reset, and the
// answer says so plainly instead of pretending to succeed.
func TestResetPasswordForStudentWithoutLogin(t *testing.T) {
	_, handler := newTestServer(t)
	adminCookie := loginForTest(t, handler, "admin", "Admin123!")
	listResponse := performRequest(handler, http.MethodGet, "/api/students", "", adminCookie)
	var listPayload struct {
		Students []Student `json:"students"`
	}
	if err := json.Unmarshal(listResponse.Body.Bytes(), &listPayload); err != nil {
		t.Fatal(err)
	}
	var withoutLogin int64
	for _, student := range listPayload.Students {
		if student.Username == "" {
			withoutLogin = student.ID
			break
		}
	}
	if withoutLogin == 0 {
		t.Fatal("expected a seeded student without a login account")
	}
	target := "/api/students/" + strconv.FormatInt(withoutLogin, 10) + "/password"
	recorder := performRequest(handler, http.MethodPut, target, `{"password":"BrandNewPass9"}`, adminCookie)
	if recorder.Code != http.StatusConflict {
		t.Fatalf("no-login reset status = %d, want 409: %s", recorder.Code, recorder.Body.String())
	}
}
