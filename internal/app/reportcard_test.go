package app

import (
	"encoding/json"
	"net/http"
	"strconv"
	"testing"

	"school-management/internal/progress"
)

type reportCardPayload struct {
	ReportCard ReportCard `json:"report_card"`
}

func readReportCard(t *testing.T, handler http.Handler, target string, cookie *http.Cookie) ReportCard {
	t.Helper()
	recorder := performRequest(handler, http.MethodGet, target, "", cookie)
	if recorder.Code != http.StatusOK {
		t.Fatalf("GET %s = %d: %s", target, recorder.Code, recorder.Body.String())
	}
	var payload reportCardPayload
	if err := json.Unmarshal(recorder.Body.Bytes(), &payload); err != nil {
		t.Fatal(err)
	}
	return payload.ReportCard
}

// TestStudentReportCardIsTheirOwnWithGrades: the demo student's card has the
// seeded marks, every subject carries the grade the scale gives, and the GPA
// matches those grade points.
func TestStudentReportCardIsTheirOwnWithGrades(t *testing.T) {
	application, handler := newTestServer(t)
	student := loginForTest(t, handler, "student", "Student123!")

	var ownID, otherID int64
	if err := application.db.QueryRow(`SELECT id FROM students WHERE student_code = 'STD-00001'`).Scan(&ownID); err != nil {
		t.Fatal(err)
	}
	if err := application.db.QueryRow(`SELECT id FROM students WHERE student_code = 'STD-00002'`).Scan(&otherID); err != nil {
		t.Fatal(err)
	}

	// Asking for another student's card still returns the student's own.
	card := readReportCard(t, handler, "/api/report-card?exam_type=half_yearly&student_id="+strconv.FormatInt(otherID, 10), student)
	if card.Student.ID != ownID {
		t.Fatalf("student received the card of student %d, want their own %d", card.Student.ID, ownID)
	}
	if card.Student.Username != "" {
		t.Fatalf("the login name should not be on a report card, got %q", card.Student.Username)
	}
	if card.Result == nil || len(card.Result.Lines) == 0 {
		t.Fatalf("expected the seeded half yearly marks on the card: %+v", card)
	}
	points := []float64{}
	for _, line := range card.Result.Lines {
		letter, point := progress.Grade(line.Percentage)
		if line.Grade != letter || line.GradePoint != point {
			t.Fatalf("%s: grade %s %.2f, want %s %.2f", line.SubjectName, line.Grade, line.GradePoint, letter, point)
		}
		points = append(points, point)
	}
	gpa, letter := progress.GPA(points)
	if card.Result.GPA != gpa || card.Result.Grade != letter {
		t.Fatalf("GPA %.2f %s, want %.2f %s", card.Result.GPA, card.Result.Grade, gpa, letter)
	}
}

// TestStaffReportCardNeedsAStudent: staff must name the student, unknown
// students and exam types are refused, and a student with no marks still gets
// a card, just without a result.
func TestStaffReportCardNeedsAStudent(t *testing.T) {
	application, handler := newTestServer(t)
	for _, account := range []struct{ Username, Password string }{{"admin", "Admin123!"}, {"teacher", "Teacher123!"}} {
		cookie := loginForTest(t, handler, account.Username, account.Password)

		if got := performRequest(handler, http.MethodGet, "/api/report-card?exam_type=annual", "", cookie); got.Code != http.StatusBadRequest {
			t.Fatalf("%s without student_id = %d, want 400", account.Username, got.Code)
		}
		if got := performRequest(handler, http.MethodGet, "/api/report-card?exam_type=annual&student_id=999999", "", cookie); got.Code != http.StatusNotFound {
			t.Fatalf("%s with unknown student = %d, want 404", account.Username, got.Code)
		}
		if got := performRequest(handler, http.MethodGet, "/api/report-card?exam_type=final&student_id=1", "", cookie); got.Code != http.StatusBadRequest {
			t.Fatalf("%s with bad exam type = %d, want 400", account.Username, got.Code)
		}
	}

	admin := loginForTest(t, handler, "admin", "Admin123!")
	var withMarks int64
	if err := application.db.QueryRow(`SELECT id FROM students WHERE student_code = 'STD-00003'`).Scan(&withMarks); err != nil {
		t.Fatal(err)
	}
	card := readReportCard(t, handler, "/api/report-card?exam_type=annual&student_id="+strconv.FormatInt(withMarks, 10), admin)
	if card.Result == nil || card.Result.Grade == "" || card.Student.StudentCode != "STD-00003" {
		t.Fatalf("admin card for STD-00003 is incomplete: %+v", card)
	}

	// A newly registered student has no marks yet.
	created, _ := registerStudentForTest(t, handler, admin, 77)
	fresh := readReportCard(t, handler, "/api/report-card?exam_type=annual&student_id="+strconv.FormatInt(created, 10), admin)
	if fresh.Result != nil {
		t.Fatalf("a student with no marks should have no result: %+v", fresh)
	}
	if fresh.Attendance.Percent != nil || fresh.Attendance.RecordedDays != 0 {
		t.Fatalf("a new student should have no attendance yet: %+v", fresh.Attendance)
	}
}
