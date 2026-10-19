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
	if len(studentsPayload.Students) != 1 || studentsPayload.Students[0].StudentCode != "STD-00001" {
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
		if result.StudentCode != "STD-00001" {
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

func TestDashboardLoadsForStaffAndStudent(t *testing.T) {
	_, handler := newTestServer(t)
	admin := loginForTest(t, handler, "admin", "Admin123!")
	response := performRequest(handler, http.MethodGet, "/api/dashboard", "", admin)
	if response.Code != http.StatusOK {
		t.Fatalf("dashboard status = %d: %s", response.Code, response.Body.String())
	}
	var dashboard struct {
		TotalStudents int `json:"total_students"`
		TotalClasses  int `json:"total_classes"`
	}
	if err := json.Unmarshal(response.Body.Bytes(), &dashboard); err != nil {
		t.Fatal(err)
	}
	// Six demo students, and the school runs Class 1 to Class 5.
	if dashboard.TotalStudents != 6 || dashboard.TotalClasses != 5 {
		t.Fatalf("unexpected dashboard summary: %+v", dashboard)
	}

	student := loginForTest(t, handler, "student", "Student123!")
	response = performRequest(handler, http.MethodGet, "/api/dashboard", "", student)
	var studentDashboard struct {
		Progress StudentProgress `json:"student_progress"`
		Profile  Student         `json:"profile"`
	}
	if err := json.Unmarshal(response.Body.Bytes(), &studentDashboard); err != nil {
		t.Fatal(err)
	}
	item := studentDashboard.Progress
	// 17 of 25 recorded days attended is 68%. Marks come from two exams of four
	// subjects each (35+38+32+36 and 41+45+39+42), so the average is
	// 308 / 8 = 38.5.
	if item.AttendancePercent == nil || *item.AttendancePercent != 68 ||
		item.AverageMark == nil || *item.AverageMark != 38.5 || item.Assessments != 8 {
		t.Fatalf("unexpected demo student's summary: %+v", item)
	}
	if studentDashboard.Profile.StudentCode != "STD-00001" || studentDashboard.Profile.ClassName != "Class 4" {
		t.Fatalf("unexpected demo student's profile: %+v", studentDashboard.Profile)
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

// sheetPayload is the shape of GET /api/marks/sheet, used by the tests below.
type sheetPayload struct {
	Exam     *Exam      `json:"exam"`
	Subjects []Subject  `json:"subjects"`
	Students []SheetRow `json:"students"`
}

func loadSheet(t *testing.T, handler http.Handler, cookie *http.Cookie, classID int64, examType string) sheetPayload {
	t.Helper()
	response := performRequest(handler, http.MethodGet,
		"/api/marks/sheet?class_id="+jsonNumber(classID)+"&exam_type="+examType, "", cookie)
	if response.Code != http.StatusOK {
		t.Fatalf("mark sheet status = %d: %s", response.Code, response.Body.String())
	}
	var payload sheetPayload
	if err := json.Unmarshal(response.Body.Bytes(), &payload); err != nil {
		t.Fatal(err)
	}
	return payload
}

func TestMarksValidationAndSave(t *testing.T) {
	application, handler := newTestServer(t)
	cookie := loginForTest(t, handler, "teacher", "Teacher123!")
	var classID, subjectID, studentID int64
	if err := application.db.QueryRow(`SELECT class_id, id FROM students WHERE student_code = 'STD-00001'`).Scan(&classID, &studentID); err != nil {
		t.Fatal(err)
	}
	if err := application.db.QueryRow(`SELECT id FROM subjects WHERE code = 'MATH'`).Scan(&subjectID); err != nil {
		t.Fatal(err)
	}

	// The grid: four demo students in the class, four subject boxes each.
	sheet := loadSheet(t, handler, cookie, classID, "half_yearly")
	if sheet.Exam == nil || len(sheet.Subjects) != 4 || len(sheet.Students) != 4 {
		t.Fatalf("unexpected sheet: exam=%v subjects=%d students=%d", sheet.Exam, len(sheet.Subjects), len(sheet.Students))
	}

	entry := func(mark string) string {
		return `{"class_id":` + jsonNumber(classID) + `,"exam_type":"half_yearly","entries":[{"student_id":` +
			jsonNumber(studentID) + `,"subject_id":` + jsonNumber(subjectID) + `,"obtained_marks":` + mark + `}]}`
	}
	if response := performRequest(handler, http.MethodPost, "/api/marks/sheet", entry("101"), cookie); response.Code != http.StatusBadRequest {
		t.Fatalf("out-of-range marks status = %d, want 400: %s", response.Code, response.Body.String())
	}
	if response := performRequest(handler, http.MethodPost, "/api/marks/sheet", entry("88"), cookie); response.Code != http.StatusOK {
		t.Fatalf("valid marks status = %d: %s", response.Code, response.Body.String())
	}

	// The saved mark appears in the right box when the sheet is loaded again.
	sheet = loadSheet(t, handler, cookie, classID, "half_yearly")
	for column, subject := range sheet.Subjects {
		if subject.ID != subjectID {
			continue
		}
		for _, row := range sheet.Students {
			if row.StudentID == studentID && (row.Marks[column] == nil || *row.Marks[column] != 88) {
				t.Fatalf("Mathematics box = %v, want 88", row.Marks[column])
			}
		}
	}

	// A student may not open the mark sheet at all.
	student := loginForTest(t, handler, "student", "Student123!")
	response := performRequest(handler, http.MethodGet, "/api/marks/sheet?class_id="+jsonNumber(classID)+"&exam_type=half_yearly", "", student)
	if response.Code != http.StatusForbidden {
		t.Fatalf("student opening the mark sheet = %d, want 403", response.Code)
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
	// No student_code is sent: the server generates it in the STD-00001 format.
	body := `{"full_name":"New Student","roll_number":99,"class_id":` + jsonNumber(classID) + `,"date_of_birth":"","father_name":"Test Father","mother_name":"Test Mother","guardian_phone":"01700000000","password":"StrongPass123"}`
	created := performRequest(handler, http.MethodPost, "/api/students", body, adminCookie)
	if created.Code != http.StatusCreated {
		t.Fatalf("create student status = %d: %s", created.Code, created.Body.String())
	}
	// The login ID is generated too, and returned so the admin can pass it on.
	var createdPayload struct {
		StudentID string `json:"student_id"`
		LoginID   string `json:"login_id"`
	}
	if err := json.Unmarshal(created.Body.Bytes(), &createdPayload); err != nil {
		t.Fatal(err)
	}
	if createdPayload.StudentID != "STD-00007" || createdPayload.LoginID != "std00007" {
		t.Fatalf("generated IDs = %+v, want STD-00007 / std00007", createdPayload)
	}
	studentCookie := loginForTest(t, handler, createdPayload.LoginID, "StrongPass123")
	profileResponse := performRequest(handler, http.MethodGet, "/api/students", "", studentCookie)
	var profilePayload struct {
		Students []Student `json:"students"`
	}
	if err := json.Unmarshal(profileResponse.Body.Bytes(), &profilePayload); err != nil {
		t.Fatal(err)
	}
	// Six students are seeded as STD-00001..STD-00006, so the next one is 7.
	if len(profilePayload.Students) != 1 || profilePayload.Students[0].StudentCode != "STD-00007" {
		t.Fatalf("new student's profile is not linked to login: %+v", profilePayload.Students)
	}
}
