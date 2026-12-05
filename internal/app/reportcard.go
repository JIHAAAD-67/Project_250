package app

import (
	"database/sql"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"
)

// ReportCardAttendance is the attendance box on a report card. It covers the
// academic year of the student's class.
type ReportCardAttendance struct {
	RecordedDays int `json:"recorded_days"`
	PresentDays  int `json:"present_days"` // present or late: the student was in class
	AbsentDays   int `json:"absent_days"`
	// Percent is nil (null in JSON) when no day has been recorded, so an empty
	// register is not shown as 0% attendance.
	Percent *float64 `json:"percent"`
}

// ReportCard is everything printed on one student's report card for one exam.
type ReportCard struct {
	Student    Student              `json:"student"`
	ExamType   string               `json:"exam_type"`
	Result     *ResultSheet         `json:"result"` // nil until marks are entered for this exam
	Attendance ReportCardAttendance `json:"attendance"`
	IssuedOn   string               `json:"issued_on"`
}

// getReportCard builds the printable report card for one student and one exam
// type (?exam_type=half_yearly or annual).
//
// A student always receives their own card: the student id comes from the
// session, and any ?student_id= in the request is ignored. Admins and
// teachers must name the student with ?student_id=...
func (a *App) getReportCard(w http.ResponseWriter, r *http.Request) {
	user, ok := a.requireUser(w, r)
	if !ok {
		return
	}
	examType := strings.TrimSpace(r.URL.Query().Get("exam_type"))
	if examType != "half_yearly" && examType != "annual" {
		writeError(w, http.StatusBadRequest, "invalid_exam_type", "Choose either Half Yearly or Annual.")
		return
	}

	var studentID int64
	if user.Role == "student" {
		if user.StudentID == nil {
			writeError(w, http.StatusNotFound, "no_student_record", "This login is not linked to a student record yet.")
			return
		}
		studentID = *user.StudentID
	} else {
		id, err := parseID(strings.TrimSpace(r.URL.Query().Get("student_id")))
		if err != nil {
			writeError(w, http.StatusBadRequest, "invalid_student_id", "Choose a student.")
			return
		}
		studentID = id
	}

	profile, err := a.studentProfile(studentID)
	if errors.Is(err, sql.ErrNoRows) {
		writeError(w, http.StatusNotFound, "student_not_found", "That student does not exist.")
		return
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, "database_error", "Could not load the student.")
		return
	}
	// The login name is not printed on a report card.
	profile.Username = ""

	card := ReportCard{Student: profile, ExamType: examType, IssuedOn: time.Now().Format("2006-01-02")}

	// The same exam the mark sheet and the Result page use.
	exam, err := chooseExam(a.db, profile.ClassID, examType)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "database_error", "Could not load the exam.")
		return
	}
	if exam != nil {
		card.Result, err = a.buildResultSheet(studentID, profile.ClassID, *exam)
		if err != nil {
			writeError(w, http.StatusInternalServerError, "database_error", "Could not build the result.")
			return
		}
		if len(card.Result.Lines) == 0 {
			// The class sat the exam but this student has no marks in it.
			card.Result = nil
		}
	}
	card.Attendance, err = a.yearAttendance(studentID, profile.AcademicYear)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "database_error", "Could not load attendance.")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"report_card": card})
}

// yearAttendance counts one student's attendance days within one year.
// Present and late both count as attended, as everywhere else in the app.
func (a *App) yearAttendance(studentID int64, year int) (ReportCardAttendance, error) {
	var result ReportCardAttendance
	// attendance_date is stored as YYYY-MM-DD text, so its first four
	// characters are the year.
	err := a.db.QueryRow(`
		SELECT COUNT(*),
		       COALESCE(SUM(CASE WHEN status IN ('present', 'late') THEN 1 ELSE 0 END), 0),
		       COALESCE(SUM(CASE WHEN status = 'absent' THEN 1 ELSE 0 END), 0)
		FROM attendance
		WHERE student_id = ? AND SUBSTR(attendance_date, 1, 4) = ?
	`, studentID, strconv.Itoa(year)).Scan(&result.RecordedDays, &result.PresentDays, &result.AbsentDays)
	if err != nil {
		return result, err
	}
	if result.RecordedDays > 0 {
		percent := float64(result.PresentDays) * 100 / float64(result.RecordedDays)
		result.Percent = &percent
	}
	return result, nil
}
