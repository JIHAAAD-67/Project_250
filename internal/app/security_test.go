package app

import (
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
