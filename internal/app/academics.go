// This file holds the day-to-day academic work: marking attendance, creating
// exams, entering marks, and reading results.
//
// Two ideas appear repeatedly here and are worth explaining once:
//
//   - UPSERT. Attendance and marks use "INSERT ... ON CONFLICT ... DO UPDATE".
//     The first save creates the record; saving again CORRECTS the same record
//     instead of adding a duplicate. This is what makes the UNIQUE rules in the
//     schema useful rather than annoying.
//   - BULK SAVES. A teacher marks a whole class at once, so those handlers wrap
//     every row in one transaction: the register is saved completely, or not at
//     all. A half-saved class register would be worse than no save.
package app

import (
	"database/sql"
	"fmt"
	"net/http"
	"strings"
	"time"
)

// AttendanceRecord is one student's status on one day. The same struct serves
// two screens, which is why some fields are optional: the teacher's daily
// register fills in the class details, the student's own history does not.
type AttendanceRecord struct {
	StudentID   int64  `json:"student_id"`
	StudentCode string `json:"student_code"`
	FullName    string `json:"full_name"`
	RollNumber  int    `json:"roll_number"`
	ClassID     int64  `json:"class_id"`
	ClassName   string `json:"class_name,omitempty"`
	Section     string `json:"section,omitempty"`
	Date        string `json:"date"`
	Status      string `json:"status"` // present, absent, late, or unmarked
}

// Exam is one assessment for one class on one date.
//
// ExamType is either "half_yearly" or "annual". The student Result page offers
// exactly these two choices, so every exam must be one of them.
type Exam struct {
	ID           int64  `json:"id"`
	Name         string `json:"name"`
	ExamType     string `json:"exam_type"`
	ClassID      int64  `json:"class_id"`
	ClassName    string `json:"class_name"`
	Section      string `json:"section"`
	AcademicYear int    `json:"academic_year"`
	ExamDate     string `json:"exam_date"`
}

// MarkRecord is one student's mark in one subject for one exam.
//
// Percentage is worked out in Go rather than stored, so it can never disagree
// with the marks it came from. HasMark distinguishes "scored 0" from "not
// entered yet", which a plain 0 could not express.
type MarkRecord struct {
	StudentID     int64   `json:"student_id"`
	StudentCode   string  `json:"student_code"`
	FullName      string  `json:"full_name"`
	RollNumber    int     `json:"roll_number"`
	SubjectID     int64   `json:"subject_id,omitempty"`
	SubjectName   string  `json:"subject_name,omitempty"`
	ExamID        int64   `json:"exam_id,omitempty"`
	ExamName      string  `json:"exam_name,omitempty"`
	ExamDate      string  `json:"exam_date,omitempty"`
	ObtainedMarks float64 `json:"obtained_marks"`
	FullMarks     float64 `json:"full_marks"`
	Percentage    float64 `json:"percentage"`
	HasMark       bool    `json:"has_mark"`
}

// getAttendance returns attendance records, and behaves differently per role.
//
//   - A student receives their own recent history (up to 120 days).
//   - A teacher or admin receives the register for one class on one date,
//     including students who have not been marked yet.
func (a *App) getAttendance(w http.ResponseWriter, r *http.Request) {
	user, ok := a.requireUser(w, r)
	if !ok {
		return
	}
	// ---- Student branch: only their own history ----
	if user.Role == "student" {
		if user.StudentID == nil {
			writeJSON(w, http.StatusOK, map[string]any{"records": []AttendanceRecord{}})
			return
		}
		// LIMIT 120 keeps the response small; newest first.
		rows, err := a.db.Query(`
			SELECT s.id, s.student_code, s.full_name, s.roll_number, s.class_id,
			       a.attendance_date, a.status
			FROM attendance a JOIN students s ON s.id = a.student_id
			WHERE s.id = ? ORDER BY a.attendance_date DESC LIMIT 120
		`, *user.StudentID)
		if err != nil {
			writeError(w, http.StatusInternalServerError, "database_error", "Could not load attendance.")
			return
		}
		defer rows.Close()
		records := make([]AttendanceRecord, 0)
		for rows.Next() {
			var item AttendanceRecord
			if err := rows.Scan(&item.StudentID, &item.StudentCode, &item.FullName, &item.RollNumber, &item.ClassID, &item.Date, &item.Status); err != nil {
				writeError(w, http.StatusInternalServerError, "database_error", "Could not read attendance.")
				return
			}
			records = append(records, item)
		}
		// A failure part-way through reading would otherwise return a
		// short list with a success status, which would look like real data.
		if err := rows.Err(); err != nil {
			writeError(w, http.StatusInternalServerError, "database_error", "Could not read attendance.")
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"records": records})
		return
	}

	// ---- Staff branch: the daily register for one class ----
	// No date in the address bar means "today".
	date := strings.TrimSpace(r.URL.Query().Get("date"))
	if date == "" {
		date = time.Now().Format("2006-01-02")
	}
	date, err := parseDate(date)
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid_date", err.Error())
		return
	}
	classID, err := parseID(r.URL.Query().Get("class_id"))
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid_class_id", "Select a class to load attendance.")
		return
	}
	if err := classExists(a.db, classID); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_class", "Select an existing class.")
		return
	}
	// This query is the heart of the register. It starts FROM students, not
	// from attendance, so every student in the class appears even if nobody has
	// marked them. The LEFT JOIN attaches that day's status where one exists,
	// and COALESCE turns the missing ones into the word 'unmarked'.
	// The first ? simply echoes the chosen date back in every row.
	rows, err := a.db.Query(`
		SELECT s.id, s.student_code, s.full_name, s.roll_number, s.class_id,
		       c.name, c.section, ?, COALESCE(a.status, 'unmarked')
		FROM students s
		JOIN classes c ON c.id = s.class_id
		LEFT JOIN attendance a ON a.student_id = s.id AND a.attendance_date = ?
		WHERE s.class_id = ?
		ORDER BY s.roll_number
	`, date, date, classID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "database_error", "Could not load attendance.")
		return
	}
	defer rows.Close()
	records := make([]AttendanceRecord, 0)
	for rows.Next() {
		var item AttendanceRecord
		if err := rows.Scan(&item.StudentID, &item.StudentCode, &item.FullName, &item.RollNumber, &item.ClassID,
			&item.ClassName, &item.Section, &item.Date, &item.Status); err != nil {
			writeError(w, http.StatusInternalServerError, "database_error", "Could not read attendance.")
			return
		}
		records = append(records, item)
	}
	// A failure part-way through reading would otherwise return a
	// short list with a success status, which would look like real data.
	if err := rows.Err(); err != nil {
		writeError(w, http.StatusInternalServerError, "database_error", "Could not read attendance.")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"date": date, "records": records})
}

// saveAttendance stores a whole class register in one go. Teacher or admin.
//
// Everything is validated BEFORE the transaction opens, so the database is not
// held while obviously bad input is rejected.
func (a *App) saveAttendance(w http.ResponseWriter, r *http.Request) {
	user, ok := a.requireUser(w, r, "admin", "teacher")
	if !ok {
		return
	}
	// One date plus a list of student/status pairs.
	var input struct {
		Date    string `json:"date"`
		Records []struct {
			StudentID int64  `json:"student_id"`
			Status    string `json:"status"`
		} `json:"records"`
	}
	if err := decodeJSON(w, r, &input); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_json", err.Error())
		return
	}
	date, err := parseDate(input.Date)
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid_date", err.Error())
		return
	}
	// Reject an empty save, and cap the size so one request cannot be abused.
	if len(input.Records) == 0 || len(input.Records) > 500 {
		writeError(w, http.StatusBadRequest, "invalid_records", "Submit between 1 and 500 attendance records.")
		return
	}
	// Check every record first: all or nothing, decided before any writing.
	for _, record := range input.Records {
		if record.StudentID <= 0 || (record.Status != "present" && record.Status != "absent" && record.Status != "late") {
			writeError(w, http.StatusBadRequest, "invalid_attendance", "Each record needs a student and a status of present, absent, or late.")
			return
		}
	}
	tx, err := a.db.Begin()
	if err != nil {
		writeError(w, http.StatusInternalServerError, "database_error", "Could not save attendance.")
		return
	}
	defer tx.Rollback()
	for _, record := range input.Records {
		// The upsert. ON CONFLICT names the UNIQUE(student_id, attendance_date)
		// rule from the schema: if a status for this student on this date
		// already exists, update it instead of failing. "excluded" refers to
		// the row that was being inserted, so excluded.status is the new value.
		// This is why a teacher can correct a mistake by simply saving again.
		_, err := tx.Exec(`
			INSERT INTO attendance (student_id, attendance_date, status, recorded_by)
			VALUES (?, ?, ?, ?)
			ON CONFLICT(student_id, attendance_date)
			DO UPDATE SET status = excluded.status, recorded_by = excluded.recorded_by
		`, record.StudentID, date, record.Status, user.ID)
		if err != nil {
			// A foreign-key failure means the student id does not exist, which
			// is the caller's mistake (400), not a server fault (500).
			if strings.Contains(strings.ToLower(err.Error()), "foreign key constraint") {
				writeError(w, http.StatusBadRequest, "invalid_student", "One of the selected students does not exist.")
			} else {
				writeError(w, http.StatusInternalServerError, "database_error", "Could not save attendance.")
			}
			return
		}
	}
	if err := tx.Commit(); err != nil {
		writeError(w, http.StatusInternalServerError, "database_error", "Could not finish saving attendance.")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"message": "Attendance saved.", "records_saved": len(input.Records)})
}

// listExams returns exams. A student sees only exams for their own class.
//
// Here the query is assembled piece by piece: a shared SELECT, an extra JOIN
// and WHERE for students, then a shared ORDER BY. The args slice collects the
// values for the ? placeholders in matching order.
func (a *App) listExams(w http.ResponseWriter, r *http.Request) {
	user, ok := a.requireUser(w, r)
	if !ok {
		return
	}
	query := `
		SELECT e.id, e.name, e.exam_type, e.class_id, c.name, c.section, c.academic_year, e.exam_date
		FROM exams e JOIN classes c ON c.id = e.class_id
	`
	args := []any{}
	if user.Role == "student" {
		if user.StudentID == nil {
			writeJSON(w, http.StatusOK, map[string]any{"exams": []Exam{}})
			return
		}
		// Joining students on the exam's class keeps only that student's exams.
		query += ` JOIN students s ON s.class_id = e.class_id WHERE s.id = ?`
		args = append(args, *user.StudentID)
	}
	query += ` ORDER BY e.exam_date DESC, e.name`
	// args... spreads the slice into separate arguments.
	rows, err := a.db.Query(query, args...)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "database_error", "Could not load exams.")
		return
	}
	defer rows.Close()
	exams := make([]Exam, 0)
	for rows.Next() {
		var item Exam
		if err := rows.Scan(&item.ID, &item.Name, &item.ExamType, &item.ClassID, &item.ClassName, &item.Section, &item.AcademicYear, &item.ExamDate); err != nil {
			writeError(w, http.StatusInternalServerError, "database_error", "Could not read exams.")
			return
		}
		exams = append(exams, item)
	}
	// A failure part-way through reading would otherwise return a
	// short list with a success status, which would look like real data.
	if err := rows.Err(); err != nil {
		writeError(w, http.StatusInternalServerError, "database_error", "Could not read exams.")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"exams": exams})
}

// fullMarksPerSubject is the total for every subject paper. The mark sheet has
// one box per subject, and every box accepts a mark from 0 up to this number.
const fullMarksPerSubject = 100.0

// examNames gives an exam its readable name when the first marks of that type
// are saved for a class.
var examNames = map[string]string{
	"half_yearly": "Half Yearly Examination",
	"annual":      "Annual Examination",
}

// rowQuerier is anything that can run a one-row query. Both *sql.DB and
// *sql.Tx have this method, so chooseExam works inside a transaction and
// outside one.
type rowQuerier interface {
	QueryRow(query string, args ...any) *sql.Row
}

// chooseExam finds the Half Yearly or the Annual exam of a class.
//
// Teachers do not create exams by hand any more: every class simply has one
// exam of each type, created automatically the first time marks are saved.
// If an older database holds more than one exam of the same type for a class,
// the one with the most marks wins, so an empty leftover exam can never hide
// real results. It returns nil (and no error) when there is no exam yet.
func chooseExam(db rowQuerier, classID int64, examType string) (*Exam, error) {
	var exam Exam
	err := db.QueryRow(`
		SELECT e.id, e.name, e.exam_type, e.class_id, c.name, c.section, c.academic_year, e.exam_date
		FROM exams e JOIN classes c ON c.id = e.class_id
		WHERE e.class_id = ? AND e.exam_type = ?
		ORDER BY (SELECT COUNT(*) FROM marks m WHERE m.exam_id = e.id) DESC, e.exam_date DESC, e.id DESC
		LIMIT 1
	`, classID, examType).Scan(&exam.ID, &exam.Name, &exam.ExamType, &exam.ClassID,
		&exam.ClassName, &exam.Section, &exam.AcademicYear, &exam.ExamDate)
	if err == sql.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &exam, nil
}

// SheetRow is one student's line on the mark sheet.
//
// Marks lines up with the sheet's list of subjects: Marks[0] is the mark for
// the first subject, Marks[1] for the second, and so on. A nil entry (null in
// JSON) means no mark has been entered for that subject yet, which is not the
// same as a mark of zero.
type SheetRow struct {
	StudentID   int64      `json:"student_id"`
	StudentCode string     `json:"student_code"`
	FullName    string     `json:"full_name"`
	RollNumber  int        `json:"roll_number"`
	Marks       []*float64 `json:"marks"`
}

// getMarkSheet builds the grid a teacher fills in. Teacher or admin.
//
// The teacher chooses a class and an exam type. The reply has one row per
// student in that class and one box per subject, with any marks already saved
// filled in.
func (a *App) getMarkSheet(w http.ResponseWriter, r *http.Request) {
	if _, ok := a.requireUser(w, r, "admin", "teacher"); !ok {
		return
	}
	classID, err := parseID(r.URL.Query().Get("class_id"))
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid_class_id", "Choose a class.")
		return
	}
	examType := strings.TrimSpace(r.URL.Query().Get("exam_type"))
	if examType != "half_yearly" && examType != "annual" {
		writeError(w, http.StatusBadRequest, "invalid_exam_type", "Choose either Half Yearly or Annual.")
		return
	}
	if err := classExists(a.db, classID); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_class", "Select an existing class.")
		return
	}
	exam, err := chooseExam(a.db, classID, examType)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "database_error", "Could not load the exam.")
		return
	}

	// The columns of the grid: every subject, in alphabetical order.
	subjects, err := loadSubjects(a.db)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "database_error", "Could not load subjects.")
		return
	}
	column := make(map[int64]int, len(subjects)) // subject id -> column number
	for index, subject := range subjects {
		column[subject.ID] = index
	}

	// The rows of the grid: every student in the class, by roll number.
	sheet, err := loadSheetRows(a.db, classID, len(subjects))
	if err != nil {
		writeError(w, http.StatusInternalServerError, "database_error", "Could not load the students.")
		return
	}
	position := make(map[int64]int, len(sheet)) // student id -> row number
	for index, row := range sheet {
		position[row.StudentID] = index
	}

	// Fill in the boxes that already have a mark.
	if exam != nil {
		rows, err := a.db.Query(`SELECT student_id, subject_id, obtained_marks FROM marks WHERE exam_id = ?`, exam.ID)
		if err != nil {
			writeError(w, http.StatusInternalServerError, "database_error", "Could not load marks.")
			return
		}
		defer rows.Close()
		for rows.Next() {
			var studentID, subjectID int64
			var mark float64
			if err := rows.Scan(&studentID, &subjectID, &mark); err != nil {
				writeError(w, http.StatusInternalServerError, "database_error", "Could not read marks.")
				return
			}
			rowIndex, studentInClass := position[studentID]
			columnIndex, subjectKnown := column[subjectID]
			if studentInClass && subjectKnown {
				sheet[rowIndex].Marks[columnIndex] = &mark
			}
		}
		if err := rows.Err(); err != nil {
			writeError(w, http.StatusInternalServerError, "database_error", "Could not read marks.")
			return
		}
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"exam": exam, "full_marks": fullMarksPerSubject, "subjects": subjects, "students": sheet,
	})
}

// loadSubjects returns every subject, alphabetically.
func loadSubjects(db *sql.DB) ([]Subject, error) {
	rows, err := db.Query(`SELECT id, code, name FROM subjects ORDER BY name`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	subjects := make([]Subject, 0)
	for rows.Next() {
		var item Subject
		if err := rows.Scan(&item.ID, &item.Code, &item.Name); err != nil {
			return nil, err
		}
		subjects = append(subjects, item)
	}
	return subjects, rows.Err()
}

// loadSheetRows returns one empty mark-sheet row per student in a class, each
// with room for one mark per subject.
func loadSheetRows(db *sql.DB, classID int64, subjectCount int) ([]SheetRow, error) {
	rows, err := db.Query(`SELECT id, student_code, full_name, roll_number FROM students WHERE class_id = ? ORDER BY roll_number`, classID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	sheet := make([]SheetRow, 0)
	for rows.Next() {
		row := SheetRow{Marks: make([]*float64, subjectCount)}
		if err := rows.Scan(&row.StudentID, &row.StudentCode, &row.FullName, &row.RollNumber); err != nil {
			return nil, err
		}
		sheet = append(sheet, row)
	}
	return sheet, rows.Err()
}

// saveMarkSheet stores the boxes a teacher filled in. Teacher or admin.
//
// Only boxes with a number in them are sent; an empty box is simply left as it
// was. Every mark is checked before anything is written, and the whole sheet
// is saved in one transaction, so a class's marks are never half saved.
func (a *App) saveMarkSheet(w http.ResponseWriter, r *http.Request) {
	user, ok := a.requireUser(w, r, "admin", "teacher")
	if !ok {
		return
	}
	var input struct {
		ClassID  int64  `json:"class_id"`
		ExamType string `json:"exam_type"`
		Entries  []struct {
			StudentID     int64   `json:"student_id"`
			SubjectID     int64   `json:"subject_id"`
			ObtainedMarks float64 `json:"obtained_marks"`
		} `json:"entries"`
	}
	if err := decodeJSON(w, r, &input); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_json", err.Error())
		return
	}
	if input.ClassID <= 0 || (input.ExamType != "half_yearly" && input.ExamType != "annual") {
		writeError(w, http.StatusBadRequest, "invalid_sheet", "Choose a class and either Half Yearly or Annual.")
		return
	}
	if len(input.Entries) == 0 || len(input.Entries) > 5000 {
		writeError(w, http.StatusBadRequest, "invalid_marks", "Enter at least one mark before saving.")
		return
	}
	if err := classExists(a.db, input.ClassID); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_class", "Select an existing class.")
		return
	}

	// Load the students of this class and the list of subjects once, so every
	// entry can be checked against them without a query per box.
	subjects, err := loadSubjects(a.db)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "database_error", "Could not load subjects.")
		return
	}
	knownSubject := make(map[int64]bool, len(subjects))
	for _, subject := range subjects {
		knownSubject[subject.ID] = true
	}
	students, err := loadSheetRows(a.db, input.ClassID, 0)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "database_error", "Could not load the students.")
		return
	}
	inClass := make(map[int64]bool, len(students))
	for _, student := range students {
		inClass[student.StudentID] = true
	}

	for _, entry := range input.Entries {
		if entry.ObtainedMarks < 0 || entry.ObtainedMarks > fullMarksPerSubject {
			writeError(w, http.StatusBadRequest, "marks_out_of_range",
				fmt.Sprintf("Every mark must be between 0 and %.0f.", fullMarksPerSubject))
			return
		}
		// Guard against a tampered request: a mark may only be given to a
		// student who really is in this class, for a subject that exists.
		if !inClass[entry.StudentID] || !knownSubject[entry.SubjectID] {
			writeError(w, http.StatusBadRequest, "invalid_entry", "Every mark must belong to a student in this class and an existing subject.")
			return
		}
	}

	tx, err := a.db.Begin()
	if err != nil {
		writeError(w, http.StatusInternalServerError, "database_error", "Could not save marks.")
		return
	}
	defer tx.Rollback()

	// Find this class's exam of the chosen type, or create it the first time
	// marks are saved. This is why teachers never need to create exams.
	exam, err := chooseExam(tx, input.ClassID, input.ExamType)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "database_error", "Could not load the exam.")
		return
	}
	var examID int64
	examName := examNames[input.ExamType]
	if exam != nil {
		examID, examName = exam.ID, exam.Name
	} else {
		result, err := tx.Exec(`INSERT INTO exams (name, exam_type, class_id, exam_date, created_by) VALUES (?, ?, ?, ?, ?)`,
			examName, input.ExamType, input.ClassID, time.Now().Format("2006-01-02"), user.ID)
		if err != nil {
			writeError(w, http.StatusInternalServerError, "database_error", "Could not create the exam.")
			return
		}
		examID, _ = result.LastInsertId()
	}

	for _, entry := range input.Entries {
		// The upsert again: a first save creates the mark, a later save
		// corrects the same mark instead of adding a duplicate.
		_, err := tx.Exec(`
			INSERT INTO marks (student_id, subject_id, exam_id, obtained_marks, full_marks, entered_by)
			VALUES (?, ?, ?, ?, ?, ?)
			ON CONFLICT(student_id, subject_id, exam_id)
			DO UPDATE SET obtained_marks = excluded.obtained_marks,
			              full_marks = excluded.full_marks, entered_by = excluded.entered_by
		`, entry.StudentID, entry.SubjectID, examID, entry.ObtainedMarks, fullMarksPerSubject, user.ID)
		if err != nil {
			writeError(w, http.StatusInternalServerError, "database_error", "Could not save marks.")
			return
		}
	}
	if err := tx.Commit(); err != nil {
		writeError(w, http.StatusInternalServerError, "database_error", "Could not finish saving marks.")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"message":       fmt.Sprintf("%d mark(s) saved for the %s.", len(input.Entries), examName),
		"records_saved": len(input.Entries),
	})
}

// getResults returns exam results.
//
// A student is sent straight to writeStudentResults, which can only ever read
// their own marks. Staff get every result, optionally narrowed by ?class_id=...
func (a *App) getResults(w http.ResponseWriter, r *http.Request) {
	user, ok := a.requireUser(w, r)
	if !ok {
		return
	}
	if user.Role == "student" {
		if user.StudentID == nil {
			writeJSON(w, http.StatusOK, map[string]any{"results": []MarkRecord{}})
			return
		}
		// The id comes from the session, so a student cannot ask for someone else.
		a.writeStudentResults(w, *user.StudentID)
		return
	}
	// Three joins turn the id numbers in the marks table into readable names:
	// who the student is, which subject, and which exam. The last column works
	// out the percentage; the 100.0 forces decimal division in SQL.
	query := `
		SELECT s.id, s.student_code, s.full_name, s.roll_number,
		       sub.id, sub.name, e.id, e.name, e.exam_date,
		       m.obtained_marks, m.full_marks, (m.obtained_marks * 100.0 / m.full_marks)
		FROM marks m
		JOIN students s ON s.id = m.student_id
		JOIN subjects sub ON sub.id = m.subject_id
		JOIN exams e ON e.id = m.exam_id
	`
	args := []any{}
	if classRaw := strings.TrimSpace(r.URL.Query().Get("class_id")); classRaw != "" {
		classID, err := parseID(classRaw)
		if err != nil {
			writeError(w, http.StatusBadRequest, "invalid_class_id", err.Error())
			return
		}
		query += ` WHERE s.class_id = ?`
		args = append(args, classID)
	}
	query += ` ORDER BY e.exam_date DESC, s.roll_number, sub.name`
	rows, err := a.db.Query(query, args...)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "database_error", "Could not load results.")
		return
	}
	defer rows.Close()
	results := make([]MarkRecord, 0)
	for rows.Next() {
		var item MarkRecord
		if err := rows.Scan(&item.StudentID, &item.StudentCode, &item.FullName, &item.RollNumber,
			&item.SubjectID, &item.SubjectName, &item.ExamID, &item.ExamName, &item.ExamDate,
			&item.ObtainedMarks, &item.FullMarks, &item.Percentage); err != nil {
			writeError(w, http.StatusInternalServerError, "database_error", "Could not read results.")
			return
		}
		results = append(results, item)
	}
	// A failure part-way through reading would otherwise return a
	// short list with a success status, which would look like real data.
	if err := rows.Err(); err != nil {
		writeError(w, http.StatusInternalServerError, "database_error", "Could not read results.")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"results": results})
}

// writeStudentResults sends one student's own results, newest exam first.
//
// It is a separate function with the student id as a parameter so the WHERE
// clause is always present. Keeping it apart from getResults makes it easy to
// show in the viva that a student's view cannot leak another student's marks.
func (a *App) writeStudentResults(w http.ResponseWriter, studentID int64) {
	rows, err := a.db.Query(`
		SELECT s.id, s.student_code, s.full_name, s.roll_number,
		       sub.id, sub.name, e.id, e.name, e.exam_date,
		       m.obtained_marks, m.full_marks, (m.obtained_marks * 100.0 / m.full_marks)
		FROM marks m
		JOIN students s ON s.id = m.student_id
		JOIN subjects sub ON sub.id = m.subject_id
		JOIN exams e ON e.id = m.exam_id
		WHERE s.id = ? ORDER BY e.exam_date DESC, sub.name
	`, studentID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "database_error", "Could not load results.")
		return
	}
	defer rows.Close()
	results := make([]MarkRecord, 0)
	for rows.Next() {
		var item MarkRecord
		if err := rows.Scan(&item.StudentID, &item.StudentCode, &item.FullName, &item.RollNumber,
			&item.SubjectID, &item.SubjectName, &item.ExamID, &item.ExamName, &item.ExamDate,
			&item.ObtainedMarks, &item.FullMarks, &item.Percentage); err != nil {
			writeError(w, http.StatusInternalServerError, "database_error", "Could not read results.")
			return
		}
		results = append(results, item)
	}
	// A failure part-way through reading would otherwise return a
	// short list with a success status, which would look like real data.
	if err := rows.Err(); err != nil {
		writeError(w, http.StatusInternalServerError, "database_error", "Could not read results.")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"results": results})
}
