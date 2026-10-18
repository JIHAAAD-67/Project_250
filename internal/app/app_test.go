package app

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"school-management/internal/database"
)

func newTestServer(t *testing.T) (*App, http.Handler) {
	t.Helper()
	db, err := database.Open(filepath.Join(t.TempDir(), "school.db"))
	if err != nil {
		t.Fatalf("open test database: %v", err)
	}
	t.Cleanup(func() { _ = db.Close() })
	application := New(db)
	return application, application.Handler()
}

func loginForTest(t *testing.T, handler http.Handler, username, password string) *http.Cookie {
	t.Helper()
	body := `{"username":"` + username + `","password":"` + password + `"}`
	request := httptest.NewRequest(http.MethodPost, "/api/login", strings.NewReader(body))
	request.Header.Set("Content-Type", "application/json")
	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, request)
	if recorder.Code != http.StatusOK {
		t.Fatalf("login %q returned %d: %s", username, recorder.Code, recorder.Body.String())
	}
	for _, cookie := range recorder.Result().Cookies() {
		if cookie.Name == sessionCookie {
			return cookie
		}
	}
	t.Fatal("login did not return a session cookie")
	return nil
}

func performRequest(handler http.Handler, method, target, body string, cookie *http.Cookie) *httptest.ResponseRecorder {
	request := httptest.NewRequest(method, target, strings.NewReader(body))
	if body != "" {
		request.Header.Set("Content-Type", "application/json")
	}
	if cookie != nil {
		request.AddCookie(cookie)
	}
	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, request)
	return recorder
}

func TestHealthEndpoint(t *testing.T) {
	_, handler := newTestServer(t)
	recorder := performRequest(handler, http.MethodGet, "/api/health", "", nil)
	if recorder.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200: %s", recorder.Code, recorder.Body.String())
	}
}

func TestPrivateRouteRequiresLogin(t *testing.T) {
	_, handler := newTestServer(t)
	recorder := performRequest(handler, http.MethodGet, "/api/students", "", nil)
	if recorder.Code != http.StatusUnauthorized {
		t.Fatalf("status = %d, want 401", recorder.Code)
	}
}

func TestStudentCannotCreateAnotherStudent(t *testing.T) {
	_, handler := newTestServer(t)
	cookie := loginForTest(t, handler, "student", "Student123!")
	recorder := performRequest(handler, http.MethodPost, "/api/students", `{}`, cookie)
	if recorder.Code != http.StatusForbidden {
		t.Fatalf("status = %d, want 403: %s", recorder.Code, recorder.Body.String())
	}
}

func TestStudentOnlySeesOwnProfileAndResults(t *testing.T) {
	_, handler := newTestServer(t)
	cookie := loginForTest(t, handler, "student", "Student123!")

	studentsResponse := performRequest(handler, http.MethodGet, "/api/students", "", cookie)
	if studentsResponse.Code != http.StatusOK {
		t.Fatalf("students status = %d: %s", studentsResponse.Code, studentsResponse.Body.String())
	}
	var studentsPayload struct {
		Students []Student `json:"students"`
	}
	if err := json.Unmarshal(studentsResponse.Body.Bytes(), &studentsPayload); err != nil {
		t.Fatal(err)
	}
	if len(studentsPayload.Students) != 1 || studentsPayload.Students[0].StudentCode != "STU-001" {
		t.Fatalf("student could see unexpected profiles: %+v", studentsPayload.Students)
	}

	resultsResponse := performRequest(handler, http.MethodGet, "/api/results", "", cookie)
	if resultsResponse.Code != http.StatusOK {
		t.Fatalf("results status = %d: %s", resultsResponse.Code, resultsResponse.Body.String())
	}
	var resultPayload struct {
		Results []MarkRecord `json:"results"`
	}
	if err := json.Unmarshal(resultsResponse.Body.Bytes(), &resultPayload); err != nil {
		t.Fatal(err)
	}
	for _, result := range resultPayload.Results {
		if result.StudentCode != "STU-001" {
			t.Fatalf("student saw another student's result: %+v", result)
		}
	}
	if len(resultPayload.Results) == 0 {
		t.Fatal("expected seeded results for the demo student")
	}
}

func TestAdminCanCreateClass(t *testing.T) {
	_, handler := newTestServer(t)
	cookie := loginForTest(t, handler, "admin", "Admin123!")
	body := `{"name":"Class 10","section":"B","academic_year":2040}`
	recorder := performRequest(handler, http.MethodPost, "/api/classes", body, cookie)
	if recorder.Code != http.StatusCreated {
		t.Fatalf("status = %d, want 201: %s", recorder.Code, recorder.Body.String())
	}
}

func TestLoginRejectsWrongPassword(t *testing.T) {
	_, handler := newTestServer(t)
	recorder := performRequest(handler, http.MethodPost, "/api/login", `{"username":"admin","password":"incorrect"}`, nil)
	if recorder.Code != http.StatusUnauthorized {
		t.Fatalf("status = %d, want 401: %s", recorder.Code, recorder.Body.String())
	}
}

func TestDashboardAndProgressReportLoad(t *testing.T) {
	_, handler := newTestServer(t)
	cookie := loginForTest(t, handler, "admin", "Admin123!")
	response := performRequest(handler, http.MethodGet, "/api/dashboard", "", cookie)
	if response.Code != http.StatusOK {
		t.Fatalf("dashboard status = %d: %s", response.Code, response.Body.String())
	}
	var dashboard struct {
		TotalStudents            int `json:"total_students"`
		StudentsNeedingAttention int `json:"students_needing_attention"`
	}
	if err := json.Unmarshal(response.Body.Bytes(), &dashboard); err != nil {
		t.Fatal(err)
	}
	if dashboard.TotalStudents < 1 || dashboard.StudentsNeedingAttention < 1 {
		t.Fatalf("unexpected dashboard summary: %+v", dashboard)
	}
	progressResponse := performRequest(handler, http.MethodGet, "/api/student-progress", "", cookie)
	if progressResponse.Code != http.StatusOK {
		t.Fatalf("progress status = %d: %s", progressResponse.Code, progressResponse.Body.String())
	}
	var progressPayload struct {
		Students []StudentProgress `json:"students"`
	}
	if err := json.Unmarshal(progressResponse.Body.Bytes(), &progressPayload); err != nil {
		t.Fatal(err)
	}
	foundDemo := false
	for _, item := range progressPayload.Students {
		if item.StudentCode == "STU-001" {
			foundDemo = true
			if item.AttendancePercent == nil || *item.AttendancePercent != 68 || item.AverageMark == nil || *item.AverageMark != 35 || !item.NeedsAttention {
				t.Fatalf("unexpected demo student's progress: %+v", item)
			}
		}
	}
	if !foundDemo {
		t.Fatal("progress report did not include STU-001")
	}
}

func TestTeacherCanSaveAndUpdateAttendance(t *testing.T) {
	_, handler := newTestServer(t)
	cookie := loginForTest(t, handler, "teacher", "Teacher123!")
	classID := int64(0)
	studentsResponse := performRequest(handler, http.MethodGet, "/api/students", "", cookie)
	if studentsResponse.Code != http.StatusOK {
		t.Fatalf("students status = %d: %s", studentsResponse.Code, studentsResponse.Body.String())
	}
	var studentsPayload struct {
		Students []Student `json:"students"`
	}
	if err := json.Unmarshal(studentsResponse.Body.Bytes(), &studentsPayload); err != nil {
		t.Fatal(err)
	}
	if len(studentsPayload.Students) == 0 {
		t.Fatal("expected demo students")
	}
	student := studentsPayload.Students[0]
	classID = student.ClassID
	date := "2040-05-12"
	body := `{"date":"` + date + `","records":[{"student_id":` + jsonNumber(student.ID) + `,"status":"late"}]}`
	response := performRequest(handler, http.MethodPost, "/api/attendance/bulk", body, cookie)
	if response.Code != http.StatusOK {
		t.Fatalf("save attendance status = %d: %s", response.Code, response.Body.String())
	}
	// Saving the same student/date updates the existing record.
	body = `{"date":"` + date + `","records":[{"student_id":` + jsonNumber(student.ID) + `,"status":"present"}]}`
	response = performRequest(handler, http.MethodPost, "/api/attendance/bulk", body, cookie)
	if response.Code != http.StatusOK {
		t.Fatalf("update attendance status = %d: %s", response.Code, response.Body.String())
	}
	register := performRequest(handler, http.MethodGet, "/api/attendance?date="+date+"&class_id="+jsonNumber(classID), "", cookie)
	if register.Code != http.StatusOK {
		t.Fatalf("read attendance status = %d: %s", register.Code, register.Body.String())
	}
	var registerPayload struct {
		Records []AttendanceRecord `json:"records"`
	}
	if err := json.Unmarshal(register.Body.Bytes(), &registerPayload); err != nil {
		t.Fatal(err)
	}
	found := false
	for _, record := range registerPayload.Records {
		if record.StudentID == student.ID {
			found = true
			if record.Status != "present" {
				t.Fatalf("status = %q, want present after update", record.Status)
			}
		}
	}
	if !found {
		t.Fatal("saved attendance record was not returned")
	}
}

func TestMarksValidationAndSave(t *testing.T) {
	application, handler := newTestServer(t)
	cookie := loginForTest(t, handler, "teacher", "Teacher123!")
	var examID, subjectID, studentID int64
	if err := application.db.QueryRow(`SELECT id FROM exams ORDER BY id LIMIT 1`).Scan(&examID); err != nil {
		t.Fatal(err)
	}
	if err := application.db.QueryRow(`SELECT id FROM subjects WHERE code = 'MATH'`).Scan(&subjectID); err != nil {
		t.Fatal(err)
	}
	if err := application.db.QueryRow(`SELECT id FROM students WHERE student_code = 'STU-001'`).Scan(&studentID); err != nil {
		t.Fatal(err)
	}
	invalidBody := `{"exam_id":` + jsonNumber(examID) + `,"subject_id":` + jsonNumber(subjectID) + `,"full_marks":100,"entries":[{"student_id":` + jsonNumber(studentID) + `,"obtained_marks":101}]}`
	invalidResponse := performRequest(handler, http.MethodPost, "/api/marks/bulk", invalidBody, cookie)
	if invalidResponse.Code != http.StatusBadRequest {
		t.Fatalf("out-of-range marks status = %d, want 400: %s", invalidResponse.Code, invalidResponse.Body.String())
	}
	validBody := `{"exam_id":` + jsonNumber(examID) + `,"subject_id":` + jsonNumber(subjectID) + `,"full_marks":100,"entries":[{"student_id":` + jsonNumber(studentID) + `,"obtained_marks":88}]}`
	validResponse := performRequest(handler, http.MethodPost, "/api/marks/bulk", validBody, cookie)
	if validResponse.Code != http.StatusOK {
		t.Fatalf("valid marks status = %d: %s", validResponse.Code, validResponse.Body.String())
	}
}

func jsonNumber(value int64) string {
	return strings.TrimSpace(strconv.FormatInt(value, 10))
}

func TestAdminCreatesStudentAndLinkedLogin(t *testing.T) {
	_, handler := newTestServer(t)
	adminCookie := loginForTest(t, handler, "admin", "Admin123!")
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
	classID := classPayload.Classes[0].ID
	body := `{"student_code":"STU-900","full_name":"New Student","roll_number":99,"class_id":` + jsonNumber(classID) + `,"date_of_birth":"","username":"student900","password":"StrongPass123"}`
	created := performRequest(handler, http.MethodPost, "/api/students", body, adminCookie)
	if created.Code != http.StatusCreated {
		t.Fatalf("create student status = %d: %s", created.Code, created.Body.String())
	}
	studentCookie := loginForTest(t, handler, "student900", "StrongPass123")
	profileResponse := performRequest(handler, http.MethodGet, "/api/students", "", studentCookie)
	var profilePayload struct {
		Students []Student `json:"students"`
	}
	if err := json.Unmarshal(profileResponse.Body.Bytes(), &profilePayload); err != nil {
		t.Fatal(err)
	}
	if len(profilePayload.Students) != 1 || profilePayload.Students[0].StudentCode != "STU-900" {
		t.Fatalf("new student's profile is not linked to login: %+v", profilePayload.Students)
	}
}
