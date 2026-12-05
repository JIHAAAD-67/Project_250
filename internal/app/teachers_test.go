package app

import (
	"encoding/json"
	"net/http"
	"strconv"
	"strings"
	"testing"
)

// registerTeacherForTest creates a teacher through the API and returns the new
// account's id. The request is the same one the Teachers page sends.
func registerTeacherForTest(t *testing.T, handler http.Handler, adminCookie *http.Cookie, name, username, password string) int64 {
	t.Helper()
	body := `{"full_name":"` + name + `","username":"` + username + `","password":"` + password + `"}`
	created := performRequest(handler, http.MethodPost, "/api/teachers", body, adminCookie)
	if created.Code != http.StatusCreated {
		t.Fatalf("register teacher status = %d: %s", created.Code, created.Body.String())
	}
	var payload struct {
		Teacher Teacher `json:"teacher"`
	}
	if err := json.Unmarshal(created.Body.Bytes(), &payload); err != nil {
		t.Fatal(err)
	}
	return payload.Teacher.ID
}

// TestAdminRegistersTeacherWhoCanSignIn is the main path: the admin gives a
// new teacher a username and password, and the teacher can then use them.
func TestAdminRegistersTeacherWhoCanSignIn(t *testing.T) {
	_, handler := newTestServer(t)
	adminCookie := loginForTest(t, handler, "admin", "Admin123!")

	// Typed with capitals and spaces; it is stored trimmed and lower-cased.
	created := performRequest(handler, http.MethodPost, "/api/teachers",
		`{"full_name":"Abdul Karim","username":"  Karim.T ","password":"FirstPass123"}`, adminCookie)
	if created.Code != http.StatusCreated {
		t.Fatalf("register status = %d: %s", created.Code, created.Body.String())
	}
	var payload struct {
		Teacher Teacher `json:"teacher"`
	}
	if err := json.Unmarshal(created.Body.Bytes(), &payload); err != nil {
		t.Fatal(err)
	}
	if payload.Teacher.Username != "karim.t" || payload.Teacher.FullName != "Abdul Karim" {
		t.Fatalf("stored teacher = %+v, want karim.t / Abdul Karim", payload.Teacher)
	}

	// The new teacher signs in and reaches a teacher page.
	teacherCookie := loginForTest(t, handler, "karim.t", "FirstPass123")
	if got := performRequest(handler, http.MethodGet, "/api/dashboard", "", teacherCookie); got.Code != http.StatusOK {
		t.Fatalf("new teacher dashboard status = %d", got.Code)
	}

	// The directory lists both the seeded demo teacher and the new one.
	list := performRequest(handler, http.MethodGet, "/api/teachers", "", adminCookie)
	var listPayload struct {
		Teachers []Teacher `json:"teachers"`
	}
	if err := json.Unmarshal(list.Body.Bytes(), &listPayload); err != nil {
		t.Fatal(err)
	}
	usernames := make([]string, 0, len(listPayload.Teachers))
	for _, teacher := range listPayload.Teachers {
		usernames = append(usernames, teacher.Username)
	}
	joined := strings.Join(usernames, ",")
	if !strings.Contains(joined, "karim.t") || !strings.Contains(joined, "teacher") {
		t.Fatalf("teacher directory = %v, want karim.t and teacher", usernames)
	}
}

// TestRegisterTeacherValidation checks each rule the form describes.
func TestRegisterTeacherValidation(t *testing.T) {
	_, handler := newTestServer(t)
	adminCookie := loginForTest(t, handler, "admin", "Admin123!")
	cases := map[string]string{
		"missing name":       `{"full_name":"  ","username":"rahim","password":"FirstPass123"}`,
		"username too short": `{"full_name":"Rahim","username":"ra","password":"FirstPass123"}`,
		"username has space": `{"full_name":"Rahim","username":"rahim uddin","password":"FirstPass123"}`,
		"username symbol":    `{"full_name":"Rahim","username":"rahim!","password":"FirstPass123"}`,
		"short password":     `{"full_name":"Rahim","username":"rahim","password":"short"}`,
	}
	for name, body := range cases {
		if got := performRequest(handler, http.MethodPost, "/api/teachers", body, adminCookie); got.Code != http.StatusBadRequest {
			t.Errorf("%s: status = %d, want 400", name, got.Code)
		}
	}
}

// TestTeacherUsernameMustBeUnique covers every role: a teacher cannot take
// the admin's username or a student's login, in any letter case.
func TestTeacherUsernameMustBeUnique(t *testing.T) {
	_, handler := newTestServer(t)
	adminCookie := loginForTest(t, handler, "admin", "Admin123!")
	for _, taken := range []string{"teacher", "ADMIN", "student"} {
		body := `{"full_name":"Someone","username":"` + taken + `","password":"FirstPass123"}`
		if got := performRequest(handler, http.MethodPost, "/api/teachers", body, adminCookie); got.Code != http.StatusConflict {
			t.Errorf("username %q: status = %d, want 409", taken, got.Code)
		}
	}
	// The existing accounts are untouched.
	loginForTest(t, handler, "teacher", "Teacher123!")
	loginForTest(t, handler, "student", "Student123!")
}

// TestOnlyAdminManagesTeachers: a teacher must not be able to create more
// teachers or reset a colleague's password, and a student even less so.
func TestOnlyAdminManagesTeachers(t *testing.T) {
	_, handler := newTestServer(t)
	adminCookie := loginForTest(t, handler, "admin", "Admin123!")
	id := strconv.FormatInt(registerTeacherForTest(t, handler, adminCookie, "Rahim Uddin", "rahim", "FirstPass123"), 10)

	requests := [][3]string{
		{http.MethodGet, "/api/teachers", ""},
		{http.MethodPost, "/api/teachers", `{"full_name":"X","username":"intruder","password":"FirstPass123"}`},
		{http.MethodPut, "/api/teachers/" + id + "/password", `{"password":"TakenOver123"}`},
		{http.MethodDelete, "/api/teachers/" + id, ""},
	}
	callers := map[string]*http.Cookie{
		"teacher": loginForTest(t, handler, "teacher", "Teacher123!"),
		"student": loginForTest(t, handler, "student", "Student123!"),
	}
	for role, cookie := range callers {
		for _, request := range requests {
			if got := performRequest(handler, request[0], request[1], request[2], cookie); got.Code != http.StatusForbidden {
				t.Errorf("%s %s %s: status = %d, want 403", role, request[0], request[1], got.Code)
			}
		}
	}
	for _, request := range requests {
		if got := performRequest(handler, request[0], request[1], request[2], nil); got.Code != http.StatusUnauthorized {
			t.Errorf("signed out %s %s: status = %d, want 401", request[0], request[1], got.Code)
		}
	}
	// Nothing above changed the teacher's account.
	loginForTest(t, handler, "rahim", "FirstPass123")
}

// TestResetTeacherPassword mirrors the student reset: the old password stops
// working, the new one works, and an open session is signed out.
func TestResetTeacherPassword(t *testing.T) {
	_, handler := newTestServer(t)
	adminCookie := loginForTest(t, handler, "admin", "Admin123!")
	id := registerTeacherForTest(t, handler, adminCookie, "Rahim Uddin", "rahim", "FirstPass123")
	teacherCookie := loginForTest(t, handler, "rahim", "FirstPass123")

	target := "/api/teachers/" + strconv.FormatInt(id, 10) + "/password"
	if got := performRequest(handler, http.MethodPut, target, `{"password":"short"}`, adminCookie); got.Code != http.StatusBadRequest {
		t.Fatalf("weak reset status = %d, want 400", got.Code)
	}
	if got := performRequest(handler, http.MethodPut, target, `{"password":"SecondPass456"}`, adminCookie); got.Code != http.StatusOK {
		t.Fatalf("reset status = %d: %s", got.Code, got.Body.String())
	}
	old := performRequest(handler, http.MethodPost, "/api/login", `{"username":"rahim","password":"FirstPass123"}`, nil)
	if old.Code != http.StatusUnauthorized {
		t.Fatalf("old password should be refused, got %d", old.Code)
	}
	loginForTest(t, handler, "rahim", "SecondPass456")
	if got := performRequest(handler, http.MethodGet, "/api/dashboard", "", teacherCookie); got.Code != http.StatusUnauthorized {
		t.Fatalf("pre-reset session should be revoked, got %d", got.Code)
	}
}

// TestTeacherRoutesNeverTouchOtherRoles sends the admin's own id and a
// student's login id to the teacher routes. Both must be refused as "not a
// teacher", or this page would become a way to reset or delete the admin.
func TestTeacherRoutesNeverTouchOtherRoles(t *testing.T) {
	_, handler := newTestServer(t)
	adminCookie := loginForTest(t, handler, "admin", "Admin123!")
	me := performRequest(handler, http.MethodGet, "/api/me", "", adminCookie)
	var mePayload struct {
		User struct {
			ID int64 `json:"id"`
		} `json:"user"`
	}
	if err := json.Unmarshal(me.Body.Bytes(), &mePayload); err != nil || mePayload.User.ID == 0 {
		t.Fatalf("could not read the admin's id: %v %s", err, me.Body.String())
	}
	studentLogin := loginForTest(t, handler, "student", "Student123!")
	studentMe := performRequest(handler, http.MethodGet, "/api/me", "", studentLogin)
	var studentPayload struct {
		User struct {
			ID int64 `json:"id"`
		} `json:"user"`
	}
	if err := json.Unmarshal(studentMe.Body.Bytes(), &studentPayload); err != nil || studentPayload.User.ID == 0 {
		t.Fatalf("could not read the student's id: %v %s", err, studentMe.Body.String())
	}

	for _, id := range []int64{mePayload.User.ID, studentPayload.User.ID} {
		base := "/api/teachers/" + strconv.FormatInt(id, 10)
		if got := performRequest(handler, http.MethodPut, base+"/password", `{"password":"TakenOver123"}`, adminCookie); got.Code != http.StatusNotFound {
			t.Errorf("reset of user %d: status = %d, want 404", id, got.Code)
		}
		if got := performRequest(handler, http.MethodDelete, base, "", adminCookie); got.Code != http.StatusNotFound {
			t.Errorf("delete of user %d: status = %d, want 404", id, got.Code)
		}
	}
	loginForTest(t, handler, "admin", "Admin123!")
	loginForTest(t, handler, "student", "Student123!")
}

// TestDeletingTeacherKeepsTheirHomework: a teacher who leaves loses the login,
// but the homework they set stays on the board, credited to "Class teacher".
func TestDeletingTeacherKeepsTheirHomework(t *testing.T) {
	_, handler := newTestServer(t)
	adminCookie := loginForTest(t, handler, "admin", "Admin123!")
	id := registerTeacherForTest(t, handler, adminCookie, "Rahim Uddin", "rahim", "FirstPass123")
	teacherCookie := loginForTest(t, handler, "rahim", "FirstPass123")

	classResponse := performRequest(handler, http.MethodGet, "/api/classes", "", adminCookie)
	var classPayload struct {
		Classes []Class `json:"classes"`
	}
	if err := json.Unmarshal(classResponse.Body.Bytes(), &classPayload); err != nil || len(classPayload.Classes) == 0 {
		t.Fatalf("expected a seeded class: %v", err)
	}
	classID := strconv.FormatInt(classPayload.Classes[0].ID, 10)
	homework := `{"class_id":` + classID + `,"subject_id":` + strconv.FormatInt(firstSubjectID(t, handler, teacherCookie), 10) +
		`,"title":"Rahim's reading task","body":"Read chapter 2."}`
	if got := performRequest(handler, http.MethodPost, "/api/homework", homework, teacherCookie); got.Code != http.StatusCreated {
		t.Fatalf("create homework status = %d: %s", got.Code, got.Body.String())
	}

	if got := performRequest(handler, http.MethodDelete, "/api/teachers/"+strconv.FormatInt(id, 10), "", adminCookie); got.Code != http.StatusOK {
		t.Fatalf("delete status = %d: %s", got.Code, got.Body.String())
	}
	// The account is gone and its open session no longer works.
	if got := performRequest(handler, http.MethodPost, "/api/login", `{"username":"rahim","password":"FirstPass123"}`, nil); got.Code != http.StatusUnauthorized {
		t.Fatalf("deleted teacher login status = %d, want 401", got.Code)
	}
	if got := performRequest(handler, http.MethodGet, "/api/dashboard", "", teacherCookie); got.Code != http.StatusUnauthorized {
		t.Fatalf("deleted teacher session status = %d, want 401", got.Code)
	}

	list := performRequest(handler, http.MethodGet, "/api/homework?class_id="+classID, "", adminCookie)
	var listPayload struct {
		Homework []Homework `json:"homework"`
	}
	if err := json.Unmarshal(list.Body.Bytes(), &listPayload); err != nil {
		t.Fatal(err)
	}
	for _, item := range listPayload.Homework {
		if item.Title == "Rahim's reading task" {
			if item.CreatedBy != "Class teacher" {
				t.Fatalf("author after deletion = %q, want Class teacher", item.CreatedBy)
			}
			return
		}
	}
	t.Fatalf("homework disappeared with the teacher: %s", list.Body.String())
}
