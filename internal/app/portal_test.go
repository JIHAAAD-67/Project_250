package app

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// registerStudent creates a student through the API and returns the response.
func registerStudent(t *testing.T, handler http.Handler, cookie *http.Cookie, classID int64, name string, roll int) *httptest.ResponseRecorder {
	t.Helper()
	body := `{"full_name":"` + name + `","roll_number":` + jsonNumber(int64(roll)) +
		`,"class_id":` + jsonNumber(classID) +
		`,"date_of_birth":"2016-01-01","father_name":"F ` + name + `","mother_name":"M ` + name +
		`","guardian_phone":"01700000000","password":"StrongPass123"}`
	return performRequest(handler, http.MethodPost, "/api/students", body, cookie)
}

// firstClassID returns the id of the first seeded class.
func firstClassID(t *testing.T, handler http.Handler, cookie *http.Cookie) int64 {
	t.Helper()
	response := performRequest(handler, http.MethodGet, "/api/classes", "", cookie)
	var payload struct {
		Classes []Class `json:"classes"`
	}
	if err := json.Unmarshal(response.Body.Bytes(), &payload); err != nil {
		t.Fatal(err)
	}
	if len(payload.Classes) == 0 {
		t.Fatal("expected a seeded class")
	}
	return payload.Classes[0].ID
}

// TestStudentIDIsGeneratedInSequence checks the STD-00001 format: the admin
// never types an ID, and each new student gets the next number.
func TestStudentIDIsGeneratedInSequence(t *testing.T) {
	_, handler := newTestServer(t)
	admin := loginForTest(t, handler, "admin", "Admin123!")
	classID := firstClassID(t, handler, admin)

	// Six students are seeded as STD-00001..STD-00006.
	for index, expected := range []string{"STD-00007", "STD-00008"} {
		expectedLogin := "std" + expected[4:]
		// Each new student needs an unused roll number in the class.
		created := registerStudent(t, handler, admin, classID, "Pupil"+expected[4:], 90+index)
		if created.Code != http.StatusCreated {
			t.Fatalf("create student: %d %s", created.Code, created.Body.String())
		}
		var payload struct {
			StudentID string `json:"student_id"`
			LoginID   string `json:"login_id"`
		}
		if err := json.Unmarshal(created.Body.Bytes(), &payload); err != nil {
			t.Fatal(err)
		}
		if payload.StudentID != expected || payload.LoginID != expectedLogin {
			t.Fatalf("generated IDs = %q / %q, want %q / %q", payload.StudentID, payload.LoginID, expected, expectedLogin)
		}
		// The generated login ID really works with the chosen password.
		loginForTest(t, handler, payload.LoginID, "StrongPass123")
	}
}

// TestRegistrationRequiresGuardianDetails confirms the new fields are required.
func TestRegistrationRequiresGuardianDetails(t *testing.T) {
	_, handler := newTestServer(t)
	admin := loginForTest(t, handler, "admin", "Admin123!")
	classID := firstClassID(t, handler, admin)

	body := `{"full_name":"No Guardian","roll_number":77,"class_id":` + jsonNumber(classID) +
		`,"date_of_birth":"","father_name":"","mother_name":"","guardian_phone":"","password":"StrongPass123"}`
	recorder := performRequest(handler, http.MethodPost, "/api/students", body, admin)
	if recorder.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 without guardian details, got %d: %s", recorder.Code, recorder.Body.String())
	}
}

// TestMyResultShowsClassHighestAndPosition is the main test for the Result
// page. The seeded half yearly marks are:
//
//	STD-00001  35 + 38 + 32 + 36 = 141
//	STD-00002  81 + 74 + 78 + 80 = 313
//	STD-00003  95 + 88 + 91 + 93 = 367
//	STD-00004  55 + 62 + 58 + 60 = 235
//
// (Mathematics, English, Science, Bangla), so the demo student is last of
// four, and the best marks in the class are 95, 88, 91 and 93.
func TestMyResultShowsClassHighestAndPosition(t *testing.T) {
	_, handler := newTestServer(t)
	student := loginForTest(t, handler, "student", "Student123!")

	recorder := performRequest(handler, http.MethodGet, "/api/my-result?exam_type=half_yearly", "", student)
	if recorder.Code != http.StatusOK {
		t.Fatalf("result status = %d: %s", recorder.Code, recorder.Body.String())
	}
	var payload struct {
		Result *ResultSheet `json:"result"`
	}
	if err := json.Unmarshal(recorder.Body.Bytes(), &payload); err != nil {
		t.Fatal(err)
	}
	sheet := payload.Result
	if sheet == nil {
		t.Fatal("expected a result sheet for the seeded half yearly exam")
	}
	if sheet.TotalObtained != 141 || sheet.TotalFull != 400 {
		t.Fatalf("totals = %v/%v, want 141/400", sheet.TotalObtained, sheet.TotalFull)
	}
	if sheet.Position != 4 || sheet.ClassSize != 4 {
		t.Fatalf("position = %d of %d, want 4 of 4", sheet.Position, sheet.ClassSize)
	}
	wantHighest := map[string]float64{"Mathematics": 95, "English": 88, "Science": 91, "Bangla": 93}
	if len(sheet.Lines) != 4 {
		t.Fatalf("expected 4 subjects, got %d", len(sheet.Lines))
	}
	for _, line := range sheet.Lines {
		if want, ok := wantHighest[line.SubjectName]; !ok || line.ClassHighest != want {
			t.Fatalf("%s class highest = %v, want %v", line.SubjectName, line.ClassHighest, want)
		}
	}
}

// TestMyResultRejectsAnUnknownExamType keeps the choice to the two the page offers.
func TestMyResultRejectsAnUnknownExamType(t *testing.T) {
	_, handler := newTestServer(t)
	student := loginForTest(t, handler, "student", "Student123!")
	recorder := performRequest(handler, http.MethodGet, "/api/my-result?exam_type=monthly", "", student)
	if recorder.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 for an unknown exam type, got %d", recorder.Code)
	}
}

// TestAnnualResultDiffersFromHalfYearly proves the selector really changes the
// data rather than always showing the same exam.
func TestAnnualResultDiffersFromHalfYearly(t *testing.T) {
	_, handler := newTestServer(t)
	student := loginForTest(t, handler, "student", "Student123!")

	totals := map[string]float64{}
	for _, examType := range []string{"half_yearly", "annual"} {
		recorder := performRequest(handler, http.MethodGet, "/api/my-result?exam_type="+examType, "", student)
		var payload struct {
			Result *ResultSheet `json:"result"`
		}
		if err := json.Unmarshal(recorder.Body.Bytes(), &payload); err != nil {
			t.Fatal(err)
		}
		if payload.Result == nil {
			t.Fatalf("no result for %s", examType)
		}
		totals[examType] = payload.Result.TotalObtained
	}
	// Half yearly is 141, annual is 41 + 45 + 39 + 42 = 167.
	if totals["half_yearly"] != 141 || totals["annual"] != 167 {
		t.Fatalf("totals = %v, want half_yearly 141 and annual 167", totals)
	}
}

// TestOnlyAdminCanPublishNotices records the new rule: notices come from the
// administration, so a teacher may read the board but not write to it.
func TestOnlyAdminCanPublishNotices(t *testing.T) {
	_, handler := newTestServer(t)
	notice := `{"title":"Sports day","body":"The sports day is on Friday."}`

	teacher := loginForTest(t, handler, "teacher", "Teacher123!")
	if recorder := performRequest(handler, http.MethodPost, "/api/notices", notice, teacher); recorder.Code != http.StatusForbidden {
		t.Fatalf("teacher posting a notice = %d, want 403", recorder.Code)
	}
	student := loginForTest(t, handler, "student", "Student123!")
	if recorder := performRequest(handler, http.MethodPost, "/api/notices", notice, student); recorder.Code != http.StatusForbidden {
		t.Fatalf("student posting a notice = %d, want 403", recorder.Code)
	}
	admin := loginForTest(t, handler, "admin", "Admin123!")
	if recorder := performRequest(handler, http.MethodPost, "/api/notices", notice, admin); recorder.Code != http.StatusCreated {
		t.Fatalf("admin posting a notice = %d, want 201", recorder.Code)
	}
	// Both other roles must still be able to READ the board.
	for name, cookie := range map[string]*http.Cookie{"teacher": teacher, "student": student} {
		if recorder := performRequest(handler, http.MethodGet, "/api/notices", "", cookie); recorder.Code != http.StatusOK {
			t.Fatalf("%s reading notices = %d, want 200", name, recorder.Code)
		}
	}
}

// TestOnlyTeacherCanSendHomework is the mirror rule: homework comes from the
// class teacher, so not even an admin writes it.
func TestOnlyTeacherCanSendHomework(t *testing.T) {
	_, handler := newTestServer(t)
	admin := loginForTest(t, handler, "admin", "Admin123!")
	classID := firstClassID(t, handler, admin)
	assignment := `{"class_id":` + jsonNumber(classID) + `,"subject_id":` + jsonNumber(firstSubjectID(t, handler, admin)) +
		`,"title":"Read chapter 5","body":"Read chapter 5 and write a summary."}`

	if recorder := performRequest(handler, http.MethodPost, "/api/homework", assignment, admin); recorder.Code != http.StatusForbidden {
		t.Fatalf("admin sending homework = %d, want 403", recorder.Code)
	}
	student := loginForTest(t, handler, "student", "Student123!")
	if recorder := performRequest(handler, http.MethodPost, "/api/homework", assignment, student); recorder.Code != http.StatusForbidden {
		t.Fatalf("student sending homework = %d, want 403", recorder.Code)
	}
	teacher := loginForTest(t, handler, "teacher", "Teacher123!")
	if recorder := performRequest(handler, http.MethodPost, "/api/homework", assignment, teacher); recorder.Code != http.StatusCreated {
		t.Fatalf("teacher sending homework = %d, want 201: %s", recorder.Code, recorder.Body.String())
	}
}

// TestStudentSeesOnlyTheirOwnClassHomework checks the privacy rule for the
// H.W page: an assignment written for another class must not appear.
func TestStudentSeesOnlyTheirOwnClassHomework(t *testing.T) {
	application, handler := newTestServer(t)
	teacher := loginForTest(t, handler, "teacher", "Teacher123!")

	// The demo student is in Class 8. Find the other class.
	var otherClassID int64
	if err := application.db.QueryRow(`
		SELECT id FROM classes WHERE id <> (SELECT class_id FROM students WHERE student_code = 'STD-00001') LIMIT 1
	`).Scan(&otherClassID); err != nil {
		t.Fatalf("find another class: %v", err)
	}
	body := `{"class_id":` + jsonNumber(otherClassID) + `,"subject_id":` + jsonNumber(firstSubjectID(t, handler, teacher)) +
		`,"title":"Other class work","body":"Only for the other class."}`
	if recorder := performRequest(handler, http.MethodPost, "/api/homework", body, teacher); recorder.Code != http.StatusCreated {
		t.Fatalf("create homework for the other class = %d", recorder.Code)
	}

	student := loginForTest(t, handler, "student", "Student123!")
	recorder := performRequest(handler, http.MethodGet, "/api/homework", "", student)
	var payload struct {
		Homework []Homework `json:"homework"`
	}
	if err := json.Unmarshal(recorder.Body.Bytes(), &payload); err != nil {
		t.Fatal(err)
	}
	for _, item := range payload.Homework {
		if item.ClassID == otherClassID {
			t.Fatalf("student saw homework for another class: %+v", item)
		}
	}
}

// firstSubjectID returns the id of one seeded subject, read through the API.
func firstSubjectID(t *testing.T, handler http.Handler, cookie *http.Cookie) int64 {
	t.Helper()
	recorder := performRequest(handler, http.MethodGet, "/api/subjects", "", cookie)
	var payload struct {
		Subjects []Subject `json:"subjects"`
	}
	if err := json.Unmarshal(recorder.Body.Bytes(), &payload); err != nil || len(payload.Subjects) == 0 {
		t.Fatalf("expected a seeded subject: %v %s", err, recorder.Body.String())
	}
	return payload.Subjects[0].ID
}

// TestHomeworkNeedsSubjectAndStudentSeesIt: a teacher must choose an existing
// subject, and the student of that class receives the subject's name with the
// assignment.
func TestHomeworkNeedsSubjectAndStudentSeesIt(t *testing.T) {
	application, handler := newTestServer(t)
	teacher := loginForTest(t, handler, "teacher", "Teacher123!")

	var classID, subjectID int64
	var subjectName string
	if err := application.db.QueryRow(`SELECT class_id FROM students WHERE student_code = 'STD-00001'`).Scan(&classID); err != nil {
		t.Fatalf("find the demo student's class: %v", err)
	}
	if err := application.db.QueryRow(`SELECT id, name FROM subjects WHERE code = 'SCI'`).Scan(&subjectID, &subjectName); err != nil {
		t.Fatalf("find the Science subject: %v", err)
	}
	class := jsonNumber(classID)

	for name, body := range map[string]string{
		"no subject":      `{"class_id":` + class + `,"title":"Plants","body":"Draw a plant."}`,
		"unknown subject": `{"class_id":` + class + `,"subject_id":999999,"title":"Plants","body":"Draw a plant."}`,
	} {
		recorder := performRequest(handler, http.MethodPost, "/api/homework", body, teacher)
		if recorder.Code != http.StatusBadRequest || !strings.Contains(recorder.Body.String(), "invalid_subject") {
			t.Fatalf("%s: status = %d, want 400 invalid_subject: %s", name, recorder.Code, recorder.Body.String())
		}
	}

	body := `{"class_id":` + class + `,"subject_id":` + jsonNumber(subjectID) + `,"title":"Plants","body":"Draw a plant and label its parts."}`
	recorder := performRequest(handler, http.MethodPost, "/api/homework", body, teacher)
	if recorder.Code != http.StatusCreated {
		t.Fatalf("create homework = %d: %s", recorder.Code, recorder.Body.String())
	}
	var created struct {
		Homework Homework `json:"homework"`
	}
	if err := json.Unmarshal(recorder.Body.Bytes(), &created); err != nil {
		t.Fatal(err)
	}
	if created.Homework.SubjectID != subjectID || created.Homework.SubjectName != subjectName {
		t.Fatalf("created homework subject = %d %q, want %d %q", created.Homework.SubjectID, created.Homework.SubjectName, subjectID, subjectName)
	}

	student := loginForTest(t, handler, "student", "Student123!")
	list := performRequest(handler, http.MethodGet, "/api/homework", "", student)
	var payload struct {
		Homework []Homework `json:"homework"`
	}
	if err := json.Unmarshal(list.Body.Bytes(), &payload); err != nil {
		t.Fatal(err)
	}
	for _, item := range payload.Homework {
		if item.ID == created.Homework.ID {
			if item.SubjectName != subjectName || item.SubjectCode != "SCI" {
				t.Fatalf("student sees subject %q (%q), want %q (SCI)", item.SubjectName, item.SubjectCode, subjectName)
			}
			return
		}
	}
	t.Fatalf("student did not receive the new assignment: %+v", payload.Homework)
}

// TestFeeStatusVisibleToStudentAndChangeableByStaff covers the fee page:
// twelve months are always returned, staff can change a month, and a student
// cannot change their own.
func TestFeeStatusVisibleToStudentAndChangeableByStaff(t *testing.T) {
	application, handler := newTestServer(t)
	student := loginForTest(t, handler, "student", "Student123!")

	recorder := performRequest(handler, http.MethodGet, "/api/fees", "", student)
	if recorder.Code != http.StatusOK {
		t.Fatalf("student reading fees = %d: %s", recorder.Code, recorder.Body.String())
	}
	var payload struct {
		Months []FeeMonth `json:"months"`
		Year   int        `json:"year"`
	}
	if err := json.Unmarshal(recorder.Body.Bytes(), &payload); err != nil {
		t.Fatal(err)
	}
	if len(payload.Months) != 12 {
		t.Fatalf("expected 12 months, got %d", len(payload.Months))
	}

	var studentID int64
	if err := application.db.QueryRow(`SELECT id FROM students WHERE student_code = 'STD-00001'`).Scan(&studentID); err != nil {
		t.Fatal(err)
	}
	change := `{"student_id":` + jsonNumber(studentID) + `,"year":` + jsonNumber(int64(payload.Year)) + `,"month":11,"status":"paid"}`

	// A student must not be able to mark their own fees paid.
	if recorder := performRequest(handler, http.MethodPost, "/api/fees", change, student); recorder.Code != http.StatusForbidden {
		t.Fatalf("student changing fees = %d, want 403", recorder.Code)
	}

	teacher := loginForTest(t, handler, "teacher", "Teacher123!")
	if recorder := performRequest(handler, http.MethodPost, "/api/fees", change, teacher); recorder.Code != http.StatusOK {
		t.Fatalf("teacher changing fees = %d: %s", recorder.Code, recorder.Body.String())
	}

	// The student should now see November as paid.
	recorder = performRequest(handler, http.MethodGet, "/api/fees", "", student)
	if err := json.Unmarshal(recorder.Body.Bytes(), &payload); err != nil {
		t.Fatal(err)
	}
	if payload.Months[10].Status != "paid" || payload.Months[10].MonthName != "November" {
		t.Fatalf("November = %+v, want paid", payload.Months[10])
	}
}

// TestClassesRunFromOneToFive records the school's class list.
func TestClassesRunFromOneToFive(t *testing.T) {
	_, handler := newTestServer(t)
	admin := loginForTest(t, handler, "admin", "Admin123!")
	response := performRequest(handler, http.MethodGet, "/api/classes", "", admin)
	var payload struct {
		Classes []Class `json:"classes"`
	}
	if err := json.Unmarshal(response.Body.Bytes(), &payload); err != nil {
		t.Fatal(err)
	}
	names := make([]string, 0, len(payload.Classes))
	for _, class := range payload.Classes {
		names = append(names, class.Name)
	}
	if strings.Join(names, ",") != "Class 1,Class 2,Class 3,Class 4,Class 5" {
		t.Fatalf("classes = %v, want Class 1 to Class 5", names)
	}
}

// TestTeachersCannotCreateExams records the rule that exams are not created
// by hand. There is no route for it any more, so the request is refused and,
// more importantly, no exam appears in the database.
func TestTeachersCannotCreateExams(t *testing.T) {
	application, handler := newTestServer(t)
	teacher := loginForTest(t, handler, "teacher", "Teacher123!")
	countExams := func() int {
		var count int
		if err := application.db.QueryRow(`SELECT COUNT(*) FROM exams`).Scan(&count); err != nil {
			t.Fatal(err)
		}
		return count
	}
	before := countExams()
	body := `{"name":"Extra exam","exam_type":"half_yearly","class_id":1,"exam_date":"2026-11-01"}`
	response := performRequest(handler, http.MethodPost, "/api/exams", body, teacher)
	if response.Code < 400 {
		t.Fatalf("creating an exam = %d, want it refused", response.Code)
	}
	if after := countExams(); after != before {
		t.Fatalf("exam count went from %d to %d", before, after)
	}
}

// TestFirstSaveCreatesTheExam checks that a class with no exam yet gets one
// automatically, named after its type, the first time marks are saved.
func TestFirstSaveCreatesTheExam(t *testing.T) {
	application, handler := newTestServer(t)
	teacher := loginForTest(t, handler, "teacher", "Teacher123!")

	// Class 5 has demo students but no exams yet.
	var classID, studentID, subjectID int64
	if err := application.db.QueryRow(`SELECT class_id, id FROM students WHERE student_code = 'STD-00005'`).Scan(&classID, &studentID); err != nil {
		t.Fatal(err)
	}
	if err := application.db.QueryRow(`SELECT id FROM subjects WHERE code = 'BAN'`).Scan(&subjectID); err != nil {
		t.Fatal(err)
	}
	if sheet := loadSheet(t, handler, teacher, classID, "annual"); sheet.Exam != nil {
		t.Fatalf("expected no annual exam yet, got %+v", sheet.Exam)
	}

	body := `{"class_id":` + jsonNumber(classID) + `,"exam_type":"annual","entries":[{"student_id":` +
		jsonNumber(studentID) + `,"subject_id":` + jsonNumber(subjectID) + `,"obtained_marks":77}]}`
	if response := performRequest(handler, http.MethodPost, "/api/marks/sheet", body, teacher); response.Code != http.StatusOK {
		t.Fatalf("save marks = %d: %s", response.Code, response.Body.String())
	}

	sheet := loadSheet(t, handler, teacher, classID, "annual")
	if sheet.Exam == nil || sheet.Exam.Name != "Annual Examination" || sheet.Exam.ExamType != "annual" {
		t.Fatalf("expected an automatic Annual Examination, got %+v", sheet.Exam)
	}
}
