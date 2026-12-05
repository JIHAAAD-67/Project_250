// This file holds the pages a student sees after signing in, plus the two new
// things staff can send them:
//
//	getMyResult    - the Result page: marks, the class best in each subject,
//	                 and the student's position in the class
//	homework       - teachers write it, students in that class read it
//	fee status     - twelve months of paid/unpaid, changed by staff
//
// Everything here follows the same rule as the rest of the app: a student may
// only ever read their own records, and the student id is taken from the
// signed-in session, never from the request.
package app

import (
	"errors"
	"net/http"
	"sort"
	"strings"
	"time"

	"school-management/internal/progress"
)

// ResultLine is one subject's row on the Result page.
type ResultLine struct {
	SubjectID     int64   `json:"subject_id"`
	SubjectName   string  `json:"subject_name"`
	ObtainedMarks float64 `json:"obtained_marks"`
	FullMarks     float64 `json:"full_marks"`
	Percentage    float64 `json:"percentage"`
	// ClassHighest is the best mark any student in this class scored in this
	// subject for this exam. It lets a student compare without being shown
	// anybody else's name.
	ClassHighest float64 `json:"class_highest"`
	// Grade and GradePoint follow the Bangladesh grading scale, for example
	// 80% or more is A+ with 5.00 points (see progress.Grade).
	Grade      string  `json:"grade"`
	GradePoint float64 `json:"grade_point"`
}

// ResultSheet is the whole Result page for one student and one exam type.
type ResultSheet struct {
	Exam          *Exam        `json:"exam"`
	Lines         []ResultLine `json:"lines"`
	TotalObtained float64      `json:"total_obtained"`
	TotalFull     float64      `json:"total_full"`
	Percentage    float64      `json:"percentage"`
	// Position is the rank in the class by total marks, where 1 is the best.
	// Students who tie share a position.
	Position  int `json:"position"`
	ClassSize int `json:"class_size"`
	// GPA is the average grade point of the subjects; Grade is its letter.
	// Failing any subject makes the GPA 0.00 and the grade F.
	GPA   float64 `json:"gpa"`
	Grade string  `json:"grade"`
}

// getMyResult builds the Result page for the signed-in student.
//
// The student chooses Half Yearly or Annual, and the handler then:
//  1. finds that student's class;
//  2. finds the most recent exam of the chosen type for that class;
//  3. reads the student's mark in each subject;
//  4. reads the best mark in the class for each of those subjects;
//  5. works out the student's position by total marks.
func (a *App) getMyResult(w http.ResponseWriter, r *http.Request) {
	user, ok := a.requireUser(w, r, "student")
	if !ok {
		return
	}
	if user.StudentID == nil {
		writeError(w, http.StatusNotFound, "no_student_record", "This login is not linked to a student record yet.")
		return
	}

	examType := strings.TrimSpace(r.URL.Query().Get("exam_type"))
	if examType != "half_yearly" && examType != "annual" {
		writeError(w, http.StatusBadRequest, "invalid_exam_type", "Choose either Half Yearly or Annual.")
		return
	}

	var classID int64
	if err := a.db.QueryRow(`SELECT class_id FROM students WHERE id = ?`, *user.StudentID).Scan(&classID); err != nil {
		writeError(w, http.StatusInternalServerError, "database_error", "Could not load your class.")
		return
	}

	// The newest exam of this type for this class is the one shown.
	// The same rule the mark sheet uses picks the exam, so a student always
	// sees exactly the marks their teacher typed in.
	exam, err := chooseExam(a.db, classID, examType)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "database_error", "Could not load the exam.")
		return
	}
	if exam == nil {
		// Not an error: the exam simply has not been held yet.
		writeJSON(w, http.StatusOK, map[string]any{"result": nil, "message": "No marks have been recorded for this exam yet."})
		return
	}

	sheet, err := a.buildResultSheet(*user.StudentID, classID, *exam)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "database_error", "Could not build your result.")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"result": sheet})
}

// buildResultSheet does the arithmetic for one student in one exam.
func (a *App) buildResultSheet(studentID, classID int64, exam Exam) (*ResultSheet, error) {
	// Step 1: the best mark in the class for each subject in this exam.
	// MAX(...) with GROUP BY gives one row per subject.
	highest := make(map[int64]float64)
	rows, err := a.db.Query(`
		SELECT m.subject_id, MAX(m.obtained_marks)
		FROM marks m JOIN students s ON s.id = m.student_id
		WHERE m.exam_id = ? AND s.class_id = ?
		GROUP BY m.subject_id
	`, exam.ID, classID)
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		var subjectID int64
		var best float64
		if err := rows.Scan(&subjectID, &best); err != nil {
			rows.Close()
			return nil, err
		}
		highest[subjectID] = best
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return nil, err
	}
	if err := rows.Close(); err != nil {
		return nil, err
	}

	// Step 2: this student's own mark in each subject.
	sheet := &ResultSheet{Exam: &exam, Lines: make([]ResultLine, 0)}
	rows, err = a.db.Query(`
		SELECT sub.id, sub.name, m.obtained_marks, m.full_marks
		FROM marks m JOIN subjects sub ON sub.id = m.subject_id
		WHERE m.student_id = ? AND m.exam_id = ?
		ORDER BY sub.name
	`, studentID, exam.ID)
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		var line ResultLine
		if err := rows.Scan(&line.SubjectID, &line.SubjectName, &line.ObtainedMarks, &line.FullMarks); err != nil {
			rows.Close()
			return nil, err
		}
		if line.FullMarks > 0 {
			line.Percentage = line.ObtainedMarks * 100 / line.FullMarks
		}
		line.ClassHighest = highest[line.SubjectID]
		line.Grade, line.GradePoint = progress.Grade(line.Percentage)
		sheet.TotalObtained += line.ObtainedMarks
		sheet.TotalFull += line.FullMarks
		sheet.Lines = append(sheet.Lines, line)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return nil, err
	}
	if err := rows.Close(); err != nil {
		return nil, err
	}
	if sheet.TotalFull > 0 {
		sheet.Percentage = sheet.TotalObtained * 100 / sheet.TotalFull
	}
	points := make([]float64, 0, len(sheet.Lines))
	for _, line := range sheet.Lines {
		points = append(points, line.GradePoint)
	}
	sheet.GPA, sheet.Grade = progress.GPA(points)

	// Step 3: the position in class, worked out from every student's total.
	position, classSize, err := a.classPosition(studentID, classID, exam.ID)
	if err != nil {
		return nil, err
	}
	sheet.Position = position
	sheet.ClassSize = classSize
	return sheet, nil
}

// classPosition returns the student's rank by total marks and how many students
// in the class have marks for this exam.
//
// Ties share a position, the way school result sheets normally work: totals of
// 280, 250 and 250 give positions 1, 2 and 2, and the next student is 4th.
func (a *App) classPosition(studentID, classID, examID int64) (int, int, error) {
	type studentTotal struct {
		StudentID int64
		Total     float64
	}
	rows, err := a.db.Query(`
		SELECT m.student_id, SUM(m.obtained_marks)
		FROM marks m JOIN students s ON s.id = m.student_id
		WHERE m.exam_id = ? AND s.class_id = ?
		GROUP BY m.student_id
	`, examID, classID)
	if err != nil {
		return 0, 0, err
	}
	defer rows.Close()
	totals := make([]studentTotal, 0)
	for rows.Next() {
		var item studentTotal
		if err := rows.Scan(&item.StudentID, &item.Total); err != nil {
			return 0, 0, err
		}
		totals = append(totals, item)
	}
	if err := rows.Err(); err != nil {
		return 0, 0, err
	}

	// Highest total first.
	sort.Slice(totals, func(i, j int) bool { return totals[i].Total > totals[j].Total })

	position := 0
	for index, item := range totals {
		// A student with the same total as the one above shares their position,
		// otherwise the position is simply how many students come before, plus one.
		if index > 0 && item.Total == totals[index-1].Total {
			// keep the position already worked out for the previous student
		} else {
			position = index + 1
		}
		if item.StudentID == studentID {
			return position, len(totals), nil
		}
	}
	// The student has no marks for this exam, so they are not placed.
	return 0, len(totals), nil
}

// Homework is one assignment message written by a teacher for one class.
type Homework struct {
	ID        int64  `json:"id"`
	ClassID   int64  `json:"class_id"`
	ClassName string `json:"class_name"`
	Section   string `json:"section"`
	// The subject is empty (0 and "") for assignments sent before homework
	// recorded one, and for one whose subject was later deleted.
	SubjectID   int64  `json:"subject_id"`
	SubjectCode string `json:"subject_code"`
	SubjectName string `json:"subject_name"`
	Title       string `json:"title"`
	Body        string `json:"body"`
	CreatedBy   string `json:"created_by"`
	CreatedAt   string `json:"created_at"`
}

// homeworkSelect reads one assignment with its class, subject and author.
// listHomework and createHomework share it so both return the same fields.
const homeworkSelect = `
	SELECT h.id, h.class_id, c.name, c.section,
	       COALESCE(h.subject_id, 0), COALESCE(sub.code, ''), COALESCE(sub.name, ''),
	       h.title, h.body, COALESCE(u.full_name, 'Class teacher'), h.created_at
	FROM homework h
	JOIN classes c ON c.id = h.class_id
	LEFT JOIN subjects sub ON sub.id = h.subject_id
	LEFT JOIN users u ON u.id = h.created_by
`

// scanHomework fills a Homework from one row of homeworkSelect.
func scanHomework(row interface{ Scan(...any) error }, item *Homework) error {
	return row.Scan(&item.ID, &item.ClassID, &item.ClassName, &item.Section,
		&item.SubjectID, &item.SubjectCode, &item.SubjectName,
		&item.Title, &item.Body, &item.CreatedBy, &item.CreatedAt)
}

// listHomework returns assignments.
//
// A student receives only the rows for the class they are in. Staff receive
// every class, optionally narrowed with ?class_id=...
func (a *App) listHomework(w http.ResponseWriter, r *http.Request) {
	user, ok := a.requireUser(w, r)
	if !ok {
		return
	}
	query := homeworkSelect
	args := []any{}
	if user.Role == "student" {
		if user.StudentID == nil {
			writeJSON(w, http.StatusOK, map[string]any{"homework": []Homework{}})
			return
		}
		// Limit to the class this student belongs to. The id comes from the
		// session, so it cannot be changed by editing the request.
		query += ` WHERE h.class_id = (SELECT class_id FROM students WHERE id = ?)`
		args = append(args, *user.StudentID)
	} else if raw := strings.TrimSpace(r.URL.Query().Get("class_id")); raw != "" {
		classID, err := parseID(raw)
		if err != nil {
			writeError(w, http.StatusBadRequest, "invalid_class_id", err.Error())
			return
		}
		query += ` WHERE h.class_id = ?`
		args = append(args, classID)
	}
	query += ` ORDER BY h.created_at DESC, h.id DESC LIMIT 100`

	rows, err := a.db.Query(query, args...)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "database_error", "Could not load homework.")
		return
	}
	defer rows.Close()
	items := make([]Homework, 0)
	for rows.Next() {
		var item Homework
		if err := scanHomework(rows, &item); err != nil {
			writeError(w, http.StatusInternalServerError, "database_error", "Could not read homework.")
			return
		}
		items = append(items, item)
	}
	if err := rows.Err(); err != nil {
		writeError(w, http.StatusInternalServerError, "database_error", "Could not read homework.")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"homework": items})
}

// createHomework publishes an assignment for one class.
//
// Teachers only. This is the mirror image of the notice board: the admin writes
// notices for the whole school, a teacher writes homework for their class.
func (a *App) createHomework(w http.ResponseWriter, r *http.Request) {
	user, ok := a.requireUser(w, r, "teacher")
	if !ok {
		return
	}
	var input struct {
		ClassID   int64  `json:"class_id"`
		SubjectID int64  `json:"subject_id"`
		Title     string `json:"title"`
		Body      string `json:"body"`
	}
	if err := decodeJSON(w, r, &input); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_json", err.Error())
		return
	}
	input.Title = strings.TrimSpace(input.Title)
	input.Body = strings.TrimSpace(input.Body)
	if input.ClassID <= 0 || input.Title == "" || input.Body == "" || len(input.Title) > 120 || len(input.Body) > 3000 {
		writeError(w, http.StatusBadRequest, "invalid_homework", "Choose a class and enter a title (up to 120 characters) and the assignment text (up to 3000 characters).")
		return
	}
	if err := classExists(a.db, input.ClassID); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_class", "Select an existing class.")
		return
	}
	// Every new assignment names its subject, so students can tell which
	// notebook it belongs in.
	if input.SubjectID <= 0 {
		writeError(w, http.StatusBadRequest, "invalid_subject", "Choose the subject of this assignment.")
		return
	}
	var subjectFound int
	if err := a.db.QueryRow(`SELECT 1 FROM subjects WHERE id = ?`, input.SubjectID).Scan(&subjectFound); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_subject", "Select an existing subject.")
		return
	}
	// The author comes from the session, so nobody can post under another name.
	result, err := a.db.Exec(`INSERT INTO homework (class_id, subject_id, title, body, created_by) VALUES (?, ?, ?, ?, ?)`,
		input.ClassID, input.SubjectID, input.Title, input.Body, user.ID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "database_error", "Could not publish the assignment.")
		return
	}
	id, _ := result.LastInsertId()
	var item Homework
	if err := scanHomework(a.db.QueryRow(homeworkSelect+` WHERE h.id = ?`, id), &item); err != nil {
		writeError(w, http.StatusInternalServerError, "database_error", "The assignment was saved but could not be loaded.")
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{"homework": item})
}

// FeeMonth is one month on the fee page.
type FeeMonth struct {
	Month     int    `json:"month"`
	MonthName string `json:"month_name"`
	Status    string `json:"status"` // "paid" or "unpaid"
}

// monthNames is used so the API returns readable names rather than numbers.
var monthNames = []string{
	"January", "February", "March", "April", "May", "June",
	"July", "August", "September", "October", "November", "December",
}

// getFees returns all twelve months of one year for one student.
//
// A student always gets their own record. Staff must name the student with
// ?student_id=... The year defaults to the current one and can be changed with
// ?year=...
//
// Months with no row in the table are reported as unpaid, which is why a newly
// registered student does not need twelve rows created up front.
func (a *App) getFees(w http.ResponseWriter, r *http.Request) {
	user, ok := a.requireUser(w, r)
	if !ok {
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
		id, err := parseID(r.URL.Query().Get("student_id"))
		if err != nil {
			writeError(w, http.StatusBadRequest, "invalid_student_id", "Choose a student to see their fee status.")
			return
		}
		studentID = id
	}

	year := time.Now().Year()
	if raw := strings.TrimSpace(r.URL.Query().Get("year")); raw != "" {
		parsed, err := parseYear(raw)
		if err != nil {
			writeError(w, http.StatusBadRequest, "invalid_year", err.Error())
			return
		}
		year = parsed
	}

	// Read the rows that exist, then fill in the rest as unpaid.
	saved := make(map[int]string)
	rows, err := a.db.Query(`SELECT fee_month, status FROM fee_status WHERE student_id = ? AND fee_year = ?`, studentID, year)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "database_error", "Could not load the fee status.")
		return
	}
	defer rows.Close()
	for rows.Next() {
		var month int
		var status string
		if err := rows.Scan(&month, &status); err != nil {
			writeError(w, http.StatusInternalServerError, "database_error", "Could not read the fee status.")
			return
		}
		saved[month] = status
	}
	if err := rows.Err(); err != nil {
		writeError(w, http.StatusInternalServerError, "database_error", "Could not read the fee status.")
		return
	}

	months := make([]FeeMonth, 0, 12)
	paidCount := 0
	for month := 1; month <= 12; month++ {
		status := "unpaid"
		if saved[month] == "paid" {
			status = "paid"
			paidCount++
		}
		months = append(months, FeeMonth{Month: month, MonthName: monthNames[month-1], Status: status})
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"student_id": studentID, "year": year, "months": months,
		"paid_months": paidCount, "unpaid_months": 12 - paidCount,
	})
}

// setFeeStatus marks one month paid or unpaid. Admin and teacher only.
//
// It uses the same upsert idea as attendance: the first change creates the row,
// and later changes update that same row instead of adding duplicates.
func (a *App) setFeeStatus(w http.ResponseWriter, r *http.Request) {
	user, ok := a.requireUser(w, r, "admin", "teacher")
	if !ok {
		return
	}
	var input struct {
		StudentID int64  `json:"student_id"`
		Year      int    `json:"year"`
		Month     int    `json:"month"`
		Status    string `json:"status"`
	}
	if err := decodeJSON(w, r, &input); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_json", err.Error())
		return
	}
	if input.StudentID <= 0 || input.Month < 1 || input.Month > 12 {
		writeError(w, http.StatusBadRequest, "invalid_fee", "Choose a student and a month from 1 to 12.")
		return
	}
	if input.Year < 2000 || input.Year > 2100 {
		writeError(w, http.StatusBadRequest, "invalid_year", "Enter a year between 2000 and 2100.")
		return
	}
	if input.Status != "paid" && input.Status != "unpaid" {
		writeError(w, http.StatusBadRequest, "invalid_status", "Status must be either paid or unpaid.")
		return
	}
	var exists int
	if err := a.db.QueryRow(`SELECT 1 FROM students WHERE id = ?`, input.StudentID).Scan(&exists); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_student", "Select an existing student.")
		return
	}
	_, err := a.db.Exec(`
		INSERT INTO fee_status (student_id, fee_year, fee_month, status, updated_by)
		VALUES (?, ?, ?, ?, ?)
		ON CONFLICT(student_id, fee_year, fee_month)
		DO UPDATE SET status = excluded.status, updated_by = excluded.updated_by,
		              updated_at = CURRENT_TIMESTAMP
	`, input.StudentID, input.Year, input.Month, input.Status, user.ID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "database_error", "Could not save the fee status.")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"message": monthNames[input.Month-1] + " marked " + input.Status + ".",
	})
}

// errYearRange is returned when ?year= is outside the range the app accepts.
var errYearRange = errors.New("year must be between 2000 and 2100")

// parseYear turns the ?year= text into a number inside a sensible range.
func parseYear(raw string) (int, error) {
	year, err := parseID(raw)
	if err != nil || year < 2000 || year > 2100 {
		return 0, errYearRange
	}
	return int(year), nil
}

// studentProfile loads one student's full record, including the guardian
// details shown on their dashboard. The joins turn the class id into a
// readable class name, and COALESCE turns any missing optional detail into an
// empty string rather than a NULL.
func (a *App) studentProfile(studentID int64) (Student, error) {
	var item Student
	err := a.db.QueryRow(`
		SELECT s.id, s.student_code, s.full_name, s.roll_number, s.class_id,
		       c.name, c.section, c.academic_year,
		       COALESCE(s.date_of_birth, ''), COALESCE(u.username, ''),
		       COALESCE(s.father_name, ''), COALESCE(s.mother_name, ''), COALESCE(s.guardian_phone, '')
		FROM students s
		JOIN classes c ON c.id = s.class_id
		LEFT JOIN users u ON u.id = s.user_id
		WHERE s.id = ?
	`, studentID).Scan(&item.ID, &item.StudentCode, &item.FullName, &item.RollNumber, &item.ClassID,
		&item.ClassName, &item.Section, &item.AcademicYear, &item.DateOfBirth, &item.Username,
		&item.FatherName, &item.MotherName, &item.GuardianPhone)
	return item, err
}
