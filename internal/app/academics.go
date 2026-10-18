package app

import (
	"database/sql"
	"net/http"
	"strings"
	"time"
)

type AttendanceRecord struct {
	StudentID   int64  `json:"student_id"`
	StudentCode string `json:"student_code"`
	FullName    string `json:"full_name"`
	RollNumber  int    `json:"roll_number"`
	ClassID     int64  `json:"class_id"`
	ClassName   string `json:"class_name,omitempty"`
	Section     string `json:"section,omitempty"`
	Date        string `json:"date"`
	Status      string `json:"status"`
}

type Exam struct {
	ID           int64  `json:"id"`
	Name         string `json:"name"`
	ClassID      int64  `json:"class_id"`
	ClassName    string `json:"class_name"`
	Section      string `json:"section"`
	AcademicYear int    `json:"academic_year"`
	ExamDate     string `json:"exam_date"`
}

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

func (a *App) getAttendance(w http.ResponseWriter, r *http.Request) {
	user, ok := a.requireUser(w, r)
	if !ok {
		return
	}
	if user.Role == "student" {
		if user.StudentID == nil {
			writeJSON(w, http.StatusOK, map[string]any{"records": []AttendanceRecord{}})
			return
		}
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
		writeJSON(w, http.StatusOK, map[string]any{"records": records})
		return
	}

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
	writeJSON(w, http.StatusOK, map[string]any{"date": date, "records": records})
}

func (a *App) saveAttendance(w http.ResponseWriter, r *http.Request) {
	user, ok := a.requireUser(w, r, "admin", "teacher")
	if !ok {
		return
	}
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
	if len(input.Records) == 0 || len(input.Records) > 500 {
		writeError(w, http.StatusBadRequest, "invalid_records", "Submit between 1 and 500 attendance records.")
		return
	}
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
		_, err := tx.Exec(`
			INSERT INTO attendance (student_id, attendance_date, status, recorded_by)
			VALUES (?, ?, ?, ?)
			ON CONFLICT(student_id, attendance_date)
			DO UPDATE SET status = excluded.status, recorded_by = excluded.recorded_by
		`, record.StudentID, date, record.Status, user.ID)
		if err != nil {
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

func (a *App) listExams(w http.ResponseWriter, r *http.Request) {
	user, ok := a.requireUser(w, r)
	if !ok {
		return
	}
	query := `
		SELECT e.id, e.name, e.class_id, c.name, c.section, c.academic_year, e.exam_date
		FROM exams e JOIN classes c ON c.id = e.class_id
	`
	args := []any{}
	if user.Role == "student" {
		if user.StudentID == nil {
			writeJSON(w, http.StatusOK, map[string]any{"exams": []Exam{}})
			return
		}
		query += ` JOIN students s ON s.class_id = e.class_id WHERE s.id = ?`
		args = append(args, *user.StudentID)
	}
	query += ` ORDER BY e.exam_date DESC, e.name`
	rows, err := a.db.Query(query, args...)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "database_error", "Could not load exams.")
		return
	}
	defer rows.Close()
	exams := make([]Exam, 0)
	for rows.Next() {
		var item Exam
		if err := rows.Scan(&item.ID, &item.Name, &item.ClassID, &item.ClassName, &item.Section, &item.AcademicYear, &item.ExamDate); err != nil {
			writeError(w, http.StatusInternalServerError, "database_error", "Could not read exams.")
			return
		}
		exams = append(exams, item)
	}
	writeJSON(w, http.StatusOK, map[string]any{"exams": exams})
}

func (a *App) createExam(w http.ResponseWriter, r *http.Request) {
	user, ok := a.requireUser(w, r, "admin", "teacher")
	if !ok {
		return
	}
	var input struct {
		Name     string `json:"name"`
		ClassID  int64  `json:"class_id"`
		ExamDate string `json:"exam_date"`
	}
	if err := decodeJSON(w, r, &input); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_json", err.Error())
		return
	}
	input.Name = strings.TrimSpace(input.Name)
	date, err := parseDate(input.ExamDate)
	if err != nil || input.Name == "" || len(input.Name) > 100 || input.ClassID <= 0 {
		writeError(w, http.StatusBadRequest, "invalid_exam", "Enter an exam name, class, and date in YYYY-MM-DD format.")
		return
	}
	if err := classExists(a.db, input.ClassID); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_class", "Select an existing class.")
		return
	}
	result, err := a.db.Exec(`INSERT INTO exams (name, class_id, exam_date, created_by) VALUES (?, ?, ?, ?)`, input.Name, input.ClassID, date, user.ID)
	if err != nil {
		if isUniqueError(err) {
			writeError(w, http.StatusConflict, "duplicate_exam", "An exam with that name, class, and date already exists.")
			return
		}
		writeError(w, http.StatusInternalServerError, "database_error", "Could not create exam.")
		return
	}
	id, _ := result.LastInsertId()
	var item Exam
	err = a.db.QueryRow(`SELECT e.id, e.name, e.class_id, c.name, c.section, c.academic_year, e.exam_date FROM exams e JOIN classes c ON c.id=e.class_id WHERE e.id=?`, id).
		Scan(&item.ID, &item.Name, &item.ClassID, &item.ClassName, &item.Section, &item.AcademicYear, &item.ExamDate)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "database_error", "Exam was created but could not be loaded.")
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{"exam": item})
}

func (a *App) getMarks(w http.ResponseWriter, r *http.Request) {
	if _, ok := a.requireUser(w, r, "admin", "teacher"); !ok {
		return
	}
	examID, err := parseID(r.URL.Query().Get("exam_id"))
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid_exam_id", "Select an exam.")
		return
	}
	subjectID, err := parseID(r.URL.Query().Get("subject_id"))
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid_subject_id", "Select a subject.")
		return
	}
	var classID int64
	if err := a.db.QueryRow(`SELECT class_id FROM exams WHERE id = ?`, examID).Scan(&classID); err != nil {
		if err == sql.ErrNoRows {
			writeError(w, http.StatusNotFound, "exam_not_found", "Exam was not found.")
		} else {
			writeError(w, http.StatusInternalServerError, "database_error", "Could not load exam.")
		}
		return
	}
	rows, err := a.db.Query(`
		SELECT s.id, s.student_code, s.full_name, s.roll_number,
		       COALESCE(m.obtained_marks, 0), COALESCE(m.full_marks, 100), (m.id IS NOT NULL)
		FROM students s
		LEFT JOIN marks m ON m.student_id = s.id AND m.exam_id = ? AND m.subject_id = ?
		WHERE s.class_id = ? ORDER BY s.roll_number
	`, examID, subjectID, classID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "database_error", "Could not load marks.")
		return
	}
	defer rows.Close()
	items := make([]MarkRecord, 0)
	for rows.Next() {
		var item MarkRecord
		if err := rows.Scan(&item.StudentID, &item.StudentCode, &item.FullName, &item.RollNumber, &item.ObtainedMarks, &item.FullMarks, &item.HasMark); err != nil {
			writeError(w, http.StatusInternalServerError, "database_error", "Could not read marks.")
			return
		}
		if item.FullMarks > 0 {
			item.Percentage = item.ObtainedMarks * 100 / item.FullMarks
		}
		items = append(items, item)
	}
	writeJSON(w, http.StatusOK, map[string]any{"marks": items})
}

func (a *App) saveMarks(w http.ResponseWriter, r *http.Request) {
	user, ok := a.requireUser(w, r, "admin", "teacher")
	if !ok {
		return
	}
	var input struct {
		ExamID    int64   `json:"exam_id"`
		SubjectID int64   `json:"subject_id"`
		FullMarks float64 `json:"full_marks"`
		Entries   []struct {
			StudentID     int64   `json:"student_id"`
			ObtainedMarks float64 `json:"obtained_marks"`
		} `json:"entries"`
	}
	if err := decodeJSON(w, r, &input); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_json", err.Error())
		return
	}
	if input.ExamID <= 0 || input.SubjectID <= 0 || input.FullMarks <= 0 || input.FullMarks > 1000 || len(input.Entries) == 0 || len(input.Entries) > 500 {
		writeError(w, http.StatusBadRequest, "invalid_marks", "Select an exam and subject, use full marks from 1 to 1000, and submit at least one student.")
		return
	}
	var examClassID int64
	if err := a.db.QueryRow(`SELECT class_id FROM exams WHERE id = ?`, input.ExamID).Scan(&examClassID); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_exam", "Select an existing exam.")
		return
	}
	var subjectExists int
	if err := a.db.QueryRow(`SELECT 1 FROM subjects WHERE id = ?`, input.SubjectID).Scan(&subjectExists); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_subject", "Select an existing subject.")
		return
	}
	for _, entry := range input.Entries {
		if entry.StudentID <= 0 || entry.ObtainedMarks < 0 || entry.ObtainedMarks > input.FullMarks {
			writeError(w, http.StatusBadRequest, "marks_out_of_range", "Obtained marks must be between 0 and full marks.")
			return
		}
		classID, err := getClassIDFromStudent(a.db, entry.StudentID)
		if err != nil || classID != examClassID {
			writeError(w, http.StatusBadRequest, "student_exam_mismatch", "Every student must belong to the selected exam's class.")
			return
		}
	}
	tx, err := a.db.Begin()
	if err != nil {
		writeError(w, http.StatusInternalServerError, "database_error", "Could not save marks.")
		return
	}
	defer tx.Rollback()
	for _, entry := range input.Entries {
		_, err := tx.Exec(`
			INSERT INTO marks (student_id, subject_id, exam_id, obtained_marks, full_marks, entered_by)
			VALUES (?, ?, ?, ?, ?, ?)
			ON CONFLICT(student_id, subject_id, exam_id)
			DO UPDATE SET obtained_marks = excluded.obtained_marks,
			              full_marks = excluded.full_marks, entered_by = excluded.entered_by
		`, entry.StudentID, input.SubjectID, input.ExamID, entry.ObtainedMarks, input.FullMarks, user.ID)
		if err != nil {
			writeError(w, http.StatusInternalServerError, "database_error", "Could not save marks.")
			return
		}
	}
	if err := tx.Commit(); err != nil {
		writeError(w, http.StatusInternalServerError, "database_error", "Could not finish saving marks.")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"message": "Marks saved.", "records_saved": len(input.Entries)})
}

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
		a.writeStudentResults(w, *user.StudentID)
		return
	}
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
	writeJSON(w, http.StatusOK, map[string]any{"results": results})
}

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
	writeJSON(w, http.StatusOK, map[string]any{"results": results})
}
