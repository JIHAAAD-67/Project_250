package app

import (
	"net/http"
	"strings"
	"time"

	"school-management/internal/progress"
)

type StudentProgress struct {
	StudentID   int64  `json:"student_id"`
	StudentCode string `json:"student_code"`
	FullName    string `json:"full_name"`
	RollNumber  int    `json:"roll_number"`
	ClassID     int64  `json:"class_id"`
	ClassName   string `json:"class_name"`
	Section     string `json:"section"`
	progress.Summary
}

type Notice struct {
	ID        int64  `json:"id"`
	Title     string `json:"title"`
	Body      string `json:"body"`
	CreatedBy string `json:"created_by"`
	CreatedAt string `json:"created_at"`
}

func (a *App) dashboard(w http.ResponseWriter, r *http.Request) {
	user, ok := a.requireUser(w, r)
	if !ok {
		return
	}
	if user.Role == "student" {
		if user.StudentID == nil {
			writeJSON(w, http.StatusOK, map[string]any{"student_progress": nil})
			return
		}
		item, err := a.progressForStudent(*user.StudentID)
		if err != nil {
			writeError(w, http.StatusInternalServerError, "database_error", "Could not calculate student progress.")
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"student_progress": item})
		return
	}

	var totalStudents, totalTeachers, totalClasses int
	if err := a.db.QueryRow(`SELECT COUNT(*) FROM students`).Scan(&totalStudents); err != nil {
		writeError(w, http.StatusInternalServerError, "database_error", "Could not load dashboard.")
		return
	}
	if err := a.db.QueryRow(`SELECT COUNT(*) FROM users WHERE role = 'teacher'`).Scan(&totalTeachers); err != nil {
		writeError(w, http.StatusInternalServerError, "database_error", "Could not load dashboard.")
		return
	}
	if err := a.db.QueryRow(`SELECT COUNT(*) FROM classes`).Scan(&totalClasses); err != nil {
		writeError(w, http.StatusInternalServerError, "database_error", "Could not load dashboard.")
		return
	}
	var todayTotal, todayAttended int
	today := time.Now().Format("2006-01-02")
	if err := a.db.QueryRow(`
		SELECT COUNT(*), COALESCE(SUM(CASE WHEN status IN ('present', 'late') THEN 1 ELSE 0 END), 0)
		FROM attendance WHERE attendance_date = ?
	`, today).Scan(&todayTotal, &todayAttended); err != nil {
		writeError(w, http.StatusInternalServerError, "database_error", "Could not load attendance summary.")
		return
	}
	attendancePercent := 0.0
	if todayTotal > 0 {
		attendancePercent = float64(todayAttended) * 100 / float64(todayTotal)
	}
	progressItems, err := a.progressList(0)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "database_error", "Could not calculate student progress.")
		return
	}
	needsAttention := 0
	for _, item := range progressItems {
		if item.NeedsAttention {
			needsAttention++
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"total_students": totalStudents, "total_teachers": totalTeachers,
		"total_classes": totalClasses, "attendance_today_percent": attendancePercent,
		"students_needing_attention": needsAttention,
	})
}

func (a *App) getStudentProgress(w http.ResponseWriter, r *http.Request) {
	user, ok := a.requireUser(w, r)
	if !ok {
		return
	}
	if user.Role == "student" {
		if user.StudentID == nil {
			writeJSON(w, http.StatusOK, map[string]any{"students": []StudentProgress{}})
			return
		}
		item, err := a.progressForStudent(*user.StudentID)
		if err != nil {
			writeError(w, http.StatusInternalServerError, "database_error", "Could not calculate student progress.")
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"students": []StudentProgress{item}})
		return
	}
	var classID int64
	classRaw := strings.TrimSpace(r.URL.Query().Get("class_id"))
	if classRaw != "" {
		id, err := parseID(classRaw)
		if err != nil {
			writeError(w, http.StatusBadRequest, "invalid_class_id", err.Error())
			return
		}
		classID = id
	}
	items, err := a.progressList(classID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "database_error", "Could not calculate student progress.")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"students": items})
}

func (a *App) progressList(classID int64) ([]StudentProgress, error) {
	query := `
		SELECT s.id, s.student_code, s.full_name, s.roll_number, s.class_id, c.name, c.section
		FROM students s JOIN classes c ON c.id = s.class_id
	`
	args := []any{}
	if classID > 0 {
		query += ` WHERE s.class_id = ?`
		args = append(args, classID)
	}
	query += ` ORDER BY c.name, c.section, s.roll_number`
	rows, err := a.db.Query(query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := make([]StudentProgress, 0)
	for rows.Next() {
		var item StudentProgress
		if err := rows.Scan(&item.StudentID, &item.StudentCode, &item.FullName, &item.RollNumber,
			&item.ClassID, &item.ClassName, &item.Section); err != nil {
			rows.Close()
			return nil, err
		}
		items = append(items, item)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return nil, err
	}
	if err := rows.Close(); err != nil {
		return nil, err
	}
	for index := range items {
		items[index].Summary, err = a.calculateProgress(items[index].StudentID)
		if err != nil {
			return nil, err
		}
	}
	return items, nil
}

func (a *App) progressForStudent(studentID int64) (StudentProgress, error) {
	var item StudentProgress
	err := a.db.QueryRow(`
		SELECT s.id, s.student_code, s.full_name, s.roll_number, s.class_id, c.name, c.section
		FROM students s JOIN classes c ON c.id = s.class_id WHERE s.id = ?
	`, studentID).Scan(&item.StudentID, &item.StudentCode, &item.FullName, &item.RollNumber,
		&item.ClassID, &item.ClassName, &item.Section)
	if err != nil {
		return item, err
	}
	item.Summary, err = a.calculateProgress(studentID)
	return item, err
}

func (a *App) calculateProgress(studentID int64) (progress.Summary, error) {
	var totalAttendance, attended int
	err := a.db.QueryRow(`
		SELECT COUNT(*), COALESCE(SUM(CASE WHEN status IN ('present', 'late') THEN 1 ELSE 0 END), 0)
		FROM attendance WHERE student_id = ?
	`, studentID).Scan(&totalAttendance, &attended)
	if err != nil {
		return progress.Summary{}, err
	}
	rows, err := a.db.Query(`SELECT obtained_marks * 100.0 / full_marks FROM marks WHERE student_id = ? ORDER BY id`, studentID)
	if err != nil {
		return progress.Summary{}, err
	}
	defer rows.Close()
	marks := make([]float64, 0)
	for rows.Next() {
		var percentage float64
		if err := rows.Scan(&percentage); err != nil {
			return progress.Summary{}, err
		}
		marks = append(marks, percentage)
	}
	if err := rows.Err(); err != nil {
		return progress.Summary{}, err
	}
	return progress.Calculate(totalAttendance, attended, marks), nil
}

func (a *App) listNotices(w http.ResponseWriter, r *http.Request) {
	if _, ok := a.requireUser(w, r); !ok {
		return
	}
	rows, err := a.db.Query(`
		SELECT n.id, n.title, n.body, COALESCE(u.full_name, 'School administration'), n.created_at
		FROM notices n LEFT JOIN users u ON u.id = n.created_by
		ORDER BY n.created_at DESC, n.id DESC LIMIT 100
	`)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "database_error", "Could not load notices.")
		return
	}
	defer rows.Close()
	notices := make([]Notice, 0)
	for rows.Next() {
		var item Notice
		if err := rows.Scan(&item.ID, &item.Title, &item.Body, &item.CreatedBy, &item.CreatedAt); err != nil {
			writeError(w, http.StatusInternalServerError, "database_error", "Could not read notices.")
			return
		}
		notices = append(notices, item)
	}
	writeJSON(w, http.StatusOK, map[string]any{"notices": notices})
}

func (a *App) createNotice(w http.ResponseWriter, r *http.Request) {
	user, ok := a.requireUser(w, r, "admin", "teacher")
	if !ok {
		return
	}
	var input struct {
		Title string `json:"title"`
		Body  string `json:"body"`
	}
	if err := decodeJSON(w, r, &input); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_json", err.Error())
		return
	}
	input.Title = strings.TrimSpace(input.Title)
	input.Body = strings.TrimSpace(input.Body)
	if input.Title == "" || input.Body == "" || len(input.Title) > 120 || len(input.Body) > 3000 {
		writeError(w, http.StatusBadRequest, "invalid_notice", "Enter a title (up to 120 characters) and notice text (up to 3000 characters).")
		return
	}
	result, err := a.db.Exec(`INSERT INTO notices (title, body, created_by) VALUES (?, ?, ?)`, input.Title, input.Body, user.ID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "database_error", "Could not publish notice.")
		return
	}
	id, _ := result.LastInsertId()
	var item Notice
	err = a.db.QueryRow(`SELECT n.id, n.title, n.body, u.full_name, n.created_at FROM notices n LEFT JOIN users u ON u.id=n.created_by WHERE n.id=?`, id).
		Scan(&item.ID, &item.Title, &item.Body, &item.CreatedBy, &item.CreatedAt)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "database_error", "Notice was created but could not be loaded.")
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{"notice": item})
}
