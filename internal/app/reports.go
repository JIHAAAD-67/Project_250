// This file turns stored records into the summaries the user actually reads:
// the dashboard counters, the Student Support Indicator, and the notice board.
//
// The important design decision here is the split of responsibilities:
//
//	this file                  - fetches the numbers out of SQLite
//	internal/progress package  - decides what those numbers mean
//
// Keeping the rules in a separate package means the judgement about a student
// can be unit-tested without a database, and anyone asking "why was this
// student flagged?" can be shown one short, readable file.
package app

import (
	"net/http"
	"strings"
	"time"

	"school-management/internal/progress"
)

// StudentProgress is one student's identity plus their calculated summary.
//
// progress.Summary is EMBEDDED: written without a field name, so its fields
// (status, reasons, attendance_percent and so on) appear as if they belonged to
// StudentProgress itself, and they land at the top level of the JSON rather
// than nested inside a "summary" object.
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

// Notice is one announcement on the notice board.
type Notice struct {
	ID        int64  `json:"id"`
	Title     string `json:"title"`
	Body      string `json:"body"`
	CreatedBy string `json:"created_by"` // the author's name, not their id
	CreatedAt string `json:"created_at"`
}

// dashboard builds the first screen after signing in.
//
// A student gets their own profile and attendance summary. Staff get
// school-wide counters: students, teachers, classes, and today's attendance.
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
		// The student dashboard also shows the profile card: name, school ID,
		// roll, parents' names, date of birth and guardian phone number.
		profile, err := a.studentProfile(*user.StudentID)
		if err != nil {
			writeError(w, http.StatusInternalServerError, "database_error", "Could not load your profile.")
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"student_progress": item, "profile": profile})
		return
	}

	// Three simple counts, each checked separately so a failure can be reported
	// rather than silently shown as zero.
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
	// Today's attendance in one query. The CASE expression scores 1 for each
	// present-or-late record and 0 otherwise, so SUM counts the attendees while
	// COUNT(*) counts everyone marked. COALESCE turns a NULL sum (nobody marked
	// yet) into 0.
	var todayTotal, todayAttended int
	today := time.Now().Format("2006-01-02")
	if err := a.db.QueryRow(`
		SELECT COUNT(*), COALESCE(SUM(CASE WHEN status IN ('present', 'late') THEN 1 ELSE 0 END), 0)
		FROM attendance WHERE attendance_date = ?
	`, today).Scan(&todayTotal, &todayAttended); err != nil {
		writeError(w, http.StatusInternalServerError, "database_error", "Could not load attendance summary.")
		return
	}
	// Guard the division: no records today must not crash the dashboard.
	attendancePercent := 0.0
	if todayTotal > 0 {
		attendancePercent = float64(todayAttended) * 100 / float64(todayTotal)
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"total_students": totalStudents, "total_teachers": totalTeachers,
		"total_classes": totalClasses, "attendance_today_percent": attendancePercent,
	})
}

// progressForStudent calculates the summary for exactly one student.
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

// calculateProgress gathers one student's numbers and hands them to the
// progress package, which applies the two rules.
//
// This function is the bridge between storage and judgement: it collects data
// but makes no decision, and progress.Calculate decides but reads no database.
func (a *App) calculateProgress(studentID int64) (progress.Summary, error) {
	// How many days were recorded, and how many of those the student attended.
	// Present and late both count as attended: a late student was still there.
	var totalAttendance, attended int
	err := a.db.QueryRow(`
		SELECT COUNT(*), COALESCE(SUM(CASE WHEN status IN ('present', 'late') THEN 1 ELSE 0 END), 0)
		FROM attendance WHERE student_id = ?
	`, studentID).Scan(&totalAttendance, &attended)
	if err != nil {
		return progress.Summary{}, err
	}
	// Convert each mark to a percentage in SQL, so subjects marked out of 50
	// and out of 100 can be averaged fairly.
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
	// The rules live in internal/progress/progress.go.
	return progress.Calculate(totalAttendance, attended, marks), nil
}

// listNotices returns the latest announcements. Every signed-in role may read
// the notice board, which is why requireUser is called with no role argument.
func (a *App) listNotices(w http.ResponseWriter, r *http.Request) {
	if _, ok := a.requireUser(w, r); !ok {
		return
	}
	// LEFT JOIN keeps a notice visible even if its author's account was deleted
	// (created_by becomes NULL), and COALESCE supplies a sensible author name.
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
	// A failure part-way through reading would otherwise return a
	// short list with a success status, which would look like real data.
	if err := rows.Err(); err != nil {
		writeError(w, http.StatusInternalServerError, "database_error", "Could not read notices.")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"notices": notices})
}

// createNotice publishes an announcement.
//
// Admin only. Notices come from the school administration, and teachers send
// work to their class through the homework page instead. Teachers and students
// can both read the notice board.
func (a *App) createNotice(w http.ResponseWriter, r *http.Request) {
	user, ok := a.requireUser(w, r, "admin")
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
	// Trimming first means a notice of only spaces counts as empty.
	if input.Title == "" || input.Body == "" || len(input.Title) > 120 || len(input.Body) > 3000 {
		writeError(w, http.StatusBadRequest, "invalid_notice", "Enter a title (up to 120 characters) and notice text (up to 3000 characters).")
		return
	}
	// The author is taken from the session, never from the request body, so
	// nobody can publish a notice under someone else's name.
	result, err := a.db.Exec(`INSERT INTO notices (title, body, created_by) VALUES (?, ?, ?)`, input.Title, input.Body, user.ID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "database_error", "Could not publish notice.")
		return
	}
	// Read it back so the browser receives the database-generated id and
	// timestamp, and can show the new notice immediately.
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
func (a *App) deleteNotice(w http.ResponseWriter, r *http.Request) {
    if _, ok := a.requireUser(w, r, "admin"); !ok {
        return
    }

    id, err := parseID(r.PathValue("id"))
    if err != nil {
        writeError(w, http.StatusBadRequest, "invalid_id", "Invalid notice ID.")
        return
    }

    result, err := a.db.Exec(`DELETE FROM notices WHERE id = ?`, id)
    if err != nil {
        writeError(w, http.StatusInternalServerError, "database_error", "Could not delete notice.")
        return
    }

    affected, err := result.RowsAffected()
    if err != nil {
        writeError(w, http.StatusInternalServerError, "database_error", "Could not verify notice deletion.")
        return
    }

    if affected == 0 {
        writeError(w, http.StatusNotFound, "notice_not_found", "Notice not found.")
        return
    }

    writeJSON(w, http.StatusOK, map[string]string{
        "message": "Notice deleted successfully.",
    })
}