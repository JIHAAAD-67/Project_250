package app

import (
	"database/sql"
	"net/http"
	"strings"

	"golang.org/x/crypto/bcrypt"
)

type Class struct {
	ID           int64  `json:"id"`
	Name         string `json:"name"`
	Section      string `json:"section"`
	AcademicYear int    `json:"academic_year"`
}

type Subject struct {
	ID   int64  `json:"id"`
	Code string `json:"code"`
	Name string `json:"name"`
}

type Student struct {
	ID           int64  `json:"id"`
	StudentCode  string `json:"student_code"`
	FullName     string `json:"full_name"`
	RollNumber   int    `json:"roll_number"`
	ClassID      int64  `json:"class_id"`
	ClassName    string `json:"class_name"`
	Section      string `json:"section"`
	AcademicYear int    `json:"academic_year"`
	DateOfBirth  string `json:"date_of_birth,omitempty"`
	Username     string `json:"username,omitempty"`
}

func (a *App) listClasses(w http.ResponseWriter, r *http.Request) {
	user, ok := a.requireUser(w, r)
	if !ok {
		return
	}
	query := `SELECT id, name, section, academic_year FROM classes ORDER BY academic_year DESC, name, section`
	args := []any{}
	if user.Role == "student" {
		if user.StudentID == nil {
			writeJSON(w, http.StatusOK, map[string]any{"classes": []Class{}})
			return
		}
		query = `SELECT c.id, c.name, c.section, c.academic_year
			FROM classes c JOIN students s ON s.class_id = c.id WHERE s.id = ?
			ORDER BY c.academic_year DESC, c.name, c.section`
		args = append(args, *user.StudentID)
	}
	rows, err := a.db.Query(query, args...)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "database_error", "Could not load classes.")
		return
	}
	defer rows.Close()
	classes := make([]Class, 0)
	for rows.Next() {
		var item Class
		if err := rows.Scan(&item.ID, &item.Name, &item.Section, &item.AcademicYear); err != nil {
			writeError(w, http.StatusInternalServerError, "database_error", "Could not read classes.")
			return
		}
		classes = append(classes, item)
	}
	if err := rows.Err(); err != nil {
		writeError(w, http.StatusInternalServerError, "database_error", "Could not read classes.")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"classes": classes})
}

func (a *App) createClass(w http.ResponseWriter, r *http.Request) {
	if _, ok := a.requireUser(w, r, "admin"); !ok {
		return
	}
	var input struct {
		Name         string `json:"name"`
		Section      string `json:"section"`
		AcademicYear int    `json:"academic_year"`
	}
	if err := decodeJSON(w, r, &input); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_json", err.Error())
		return
	}
	input.Name = strings.TrimSpace(input.Name)
	input.Section = strings.TrimSpace(input.Section)
	if input.Name == "" || input.Section == "" || input.AcademicYear < 2000 || input.AcademicYear > 2100 {
		writeError(w, http.StatusBadRequest, "invalid_class", "Enter a class name, section, and a valid academic year.")
		return
	}
	result, err := a.db.Exec(`INSERT INTO classes (name, section, academic_year) VALUES (?, ?, ?)`, input.Name, input.Section, input.AcademicYear)
	if err != nil {
		if isUniqueError(err) {
			writeError(w, http.StatusConflict, "duplicate_class", "That class, section, and academic year already exist.")
			return
		}
		writeError(w, http.StatusInternalServerError, "database_error", "Could not create class.")
		return
	}
	id, _ := result.LastInsertId()
	writeJSON(w, http.StatusCreated, map[string]any{"class": Class{ID: id, Name: input.Name, Section: input.Section, AcademicYear: input.AcademicYear}})
}

func (a *App) listSubjects(w http.ResponseWriter, r *http.Request) {
	if _, ok := a.requireUser(w, r); !ok {
		return
	}
	rows, err := a.db.Query(`SELECT id, code, name FROM subjects ORDER BY name`)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "database_error", "Could not load subjects.")
		return
	}
	defer rows.Close()
	subjects := make([]Subject, 0)
	for rows.Next() {
		var item Subject
		if err := rows.Scan(&item.ID, &item.Code, &item.Name); err != nil {
			writeError(w, http.StatusInternalServerError, "database_error", "Could not read subjects.")
			return
		}
		subjects = append(subjects, item)
	}
	writeJSON(w, http.StatusOK, map[string]any{"subjects": subjects})
}

func (a *App) createSubject(w http.ResponseWriter, r *http.Request) {
	if _, ok := a.requireUser(w, r, "admin"); !ok {
		return
	}
	var input struct {
		Code string `json:"code"`
		Name string `json:"name"`
	}
	if err := decodeJSON(w, r, &input); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_json", err.Error())
		return
	}
	input.Code = strings.ToUpper(strings.TrimSpace(input.Code))
	input.Name = strings.TrimSpace(input.Name)
	if input.Code == "" || input.Name == "" || len(input.Code) > 20 || len(input.Name) > 100 {
		writeError(w, http.StatusBadRequest, "invalid_subject", "Enter a subject code and a name (up to 100 characters).")
		return
	}
	result, err := a.db.Exec(`INSERT INTO subjects (code, name) VALUES (?, ?)`, input.Code, input.Name)
	if err != nil {
		if isUniqueError(err) {
			writeError(w, http.StatusConflict, "duplicate_subject", "That subject code or name already exists.")
			return
		}
		writeError(w, http.StatusInternalServerError, "database_error", "Could not create subject.")
		return
	}
	id, _ := result.LastInsertId()
	writeJSON(w, http.StatusCreated, map[string]any{"subject": Subject{ID: id, Code: input.Code, Name: input.Name}})
}

func (a *App) listStudents(w http.ResponseWriter, r *http.Request) {
	user, ok := a.requireUser(w, r)
	if !ok {
		return
	}
	query := `
		SELECT s.id, s.student_code, s.full_name, s.roll_number, s.class_id,
		       c.name, c.section, c.academic_year, COALESCE(s.date_of_birth, ''), COALESCE(u.username, '')
		FROM students s
		JOIN classes c ON c.id = s.class_id
		LEFT JOIN users u ON u.id = s.user_id
	`
	args := []any{}
	if user.Role == "student" {
		if user.StudentID == nil {
			writeJSON(w, http.StatusOK, map[string]any{"students": []Student{}})
			return
		}
		query += ` WHERE s.id = ?`
		args = append(args, *user.StudentID)
	} else if classID := strings.TrimSpace(r.URL.Query().Get("class_id")); classID != "" {
		id, err := parseID(classID)
		if err != nil {
			writeError(w, http.StatusBadRequest, "invalid_class_id", err.Error())
			return
		}
		query += ` WHERE s.class_id = ?`
		args = append(args, id)
	}
	query += ` ORDER BY c.name, c.section, s.roll_number`
	rows, err := a.db.Query(query, args...)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "database_error", "Could not load students.")
		return
	}
	defer rows.Close()
	students := make([]Student, 0)
	for rows.Next() {
		var item Student
		if err := rows.Scan(&item.ID, &item.StudentCode, &item.FullName, &item.RollNumber, &item.ClassID,
			&item.ClassName, &item.Section, &item.AcademicYear, &item.DateOfBirth, &item.Username); err != nil {
			writeError(w, http.StatusInternalServerError, "database_error", "Could not read students.")
			return
		}
		students = append(students, item)
	}
	if err := rows.Err(); err != nil {
		writeError(w, http.StatusInternalServerError, "database_error", "Could not read students.")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"students": students})
}

func (a *App) createStudent(w http.ResponseWriter, r *http.Request) {
	if _, ok := a.requireUser(w, r, "admin"); !ok {
		return
	}
	var input struct {
		StudentCode string `json:"student_code"`
		FullName    string `json:"full_name"`
		RollNumber  int    `json:"roll_number"`
		ClassID     int64  `json:"class_id"`
		DateOfBirth string `json:"date_of_birth"`
		Username    string `json:"username"`
		Password    string `json:"password"`
	}
	if err := decodeJSON(w, r, &input); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_json", err.Error())
		return
	}
	input.StudentCode = strings.ToUpper(strings.TrimSpace(input.StudentCode))
	input.FullName = strings.TrimSpace(input.FullName)
	input.Username = strings.TrimSpace(input.Username)
	input.DateOfBirth = strings.TrimSpace(input.DateOfBirth)
	if input.StudentCode == "" || input.FullName == "" || input.Username == "" || input.ClassID <= 0 || input.RollNumber <= 0 {
		writeError(w, http.StatusBadRequest, "invalid_student", "Student code, name, username, class, and positive roll number are required.")
		return
	}
	if len(input.StudentCode) > 30 || len(input.FullName) > 120 || len(input.Username) > 60 {
		writeError(w, http.StatusBadRequest, "invalid_student", "One or more text fields are too long.")
		return
	}
	if len(input.Password) < 8 {
		writeError(w, http.StatusBadRequest, "weak_password", "The initial student password must contain at least 8 characters.")
		return
	}
	if input.DateOfBirth != "" {
		if _, err := parseDate(input.DateOfBirth); err != nil {
			writeError(w, http.StatusBadRequest, "invalid_date", "Date of birth must use YYYY-MM-DD format.")
			return
		}
	}
	if err := classExists(a.db, input.ClassID); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_class", "Select an existing class.")
		return
	}
	passwordHash, err := bcrypt.GenerateFromPassword([]byte(input.Password), bcrypt.DefaultCost)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "password_error", "Could not prepare the account password.")
		return
	}

	tx, err := a.db.Begin()
	if err != nil {
		writeError(w, http.StatusInternalServerError, "database_error", "Could not start student registration.")
		return
	}
	defer tx.Rollback()
	userResult, err := tx.Exec(`INSERT INTO users (username, full_name, password_hash, role) VALUES (?, ?, ?, 'student')`, input.Username, input.FullName, string(passwordHash))
	if err != nil {
		if isUniqueError(err) {
			writeError(w, http.StatusConflict, "duplicate_account", "Student code or username is already in use.")
			return
		}
		writeError(w, http.StatusInternalServerError, "database_error", "Could not create student login.")
		return
	}
	userID, err := userResult.LastInsertId()
	if err != nil {
		writeError(w, http.StatusInternalServerError, "database_error", "Could not create student login.")
		return
	}
	studentResult, err := tx.Exec(`
		INSERT INTO students (student_code, full_name, roll_number, class_id, date_of_birth, user_id)
		VALUES (?, ?, ?, ?, NULLIF(?, ''), ?)
	`, input.StudentCode, input.FullName, input.RollNumber, input.ClassID, input.DateOfBirth, userID)
	if err != nil {
		if isUniqueError(err) {
			writeError(w, http.StatusConflict, "duplicate_student", "Student code or roll number is already in use for that class.")
			return
		}
		writeError(w, http.StatusInternalServerError, "database_error", "Could not save student record.")
		return
	}
	if err := tx.Commit(); err != nil {
		writeError(w, http.StatusInternalServerError, "database_error", "Could not finish student registration.")
		return
	}
	id, _ := studentResult.LastInsertId()
	student := Student{ID: id, StudentCode: input.StudentCode, FullName: input.FullName, RollNumber: input.RollNumber, ClassID: input.ClassID, DateOfBirth: input.DateOfBirth, Username: input.Username}
	writeJSON(w, http.StatusCreated, map[string]any{"student": student, "message": "Student record and login created."})
}

func (a *App) updateStudent(w http.ResponseWriter, r *http.Request) {
	if _, ok := a.requireUser(w, r, "admin"); !ok {
		return
	}
	id, err := parseID(r.PathValue("id"))
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid_id", err.Error())
		return
	}
	var input struct {
		StudentCode string `json:"student_code"`
		FullName    string `json:"full_name"`
		RollNumber  int    `json:"roll_number"`
		ClassID     int64  `json:"class_id"`
		DateOfBirth string `json:"date_of_birth"`
	}
	if err := decodeJSON(w, r, &input); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_json", err.Error())
		return
	}
	input.StudentCode = strings.ToUpper(strings.TrimSpace(input.StudentCode))
	input.FullName = strings.TrimSpace(input.FullName)
	input.DateOfBirth = strings.TrimSpace(input.DateOfBirth)
	if input.StudentCode == "" || input.FullName == "" || input.RollNumber <= 0 || input.ClassID <= 0 {
		writeError(w, http.StatusBadRequest, "invalid_student", "Student code, name, class, and positive roll number are required.")
		return
	}
	if input.DateOfBirth != "" {
		if _, err := parseDate(input.DateOfBirth); err != nil {
			writeError(w, http.StatusBadRequest, "invalid_date", "Date of birth must use YYYY-MM-DD format.")
			return
		}
	}
	if err := classExists(a.db, input.ClassID); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_class", "Select an existing class.")
		return
	}
	tx, err := a.db.Begin()
	if err != nil {
		writeError(w, http.StatusInternalServerError, "database_error", "Could not update student.")
		return
	}
	defer tx.Rollback()
	var userID sql.NullInt64
	if err := tx.QueryRow(`SELECT user_id FROM students WHERE id = ?`, id).Scan(&userID); err != nil {
		if err == sql.ErrNoRows {
			writeError(w, http.StatusNotFound, "student_not_found", "Student was not found.")
		} else {
			writeError(w, http.StatusInternalServerError, "database_error", "Could not load student.")
		}
		return
	}
	_, err = tx.Exec(`UPDATE students SET student_code = ?, full_name = ?, roll_number = ?, class_id = ?, date_of_birth = NULLIF(?, '') WHERE id = ?`, input.StudentCode, input.FullName, input.RollNumber, input.ClassID, input.DateOfBirth, id)
	if err != nil {
		if isUniqueError(err) {
			writeError(w, http.StatusConflict, "duplicate_student", "Student code or roll number is already in use for that class.")
			return
		}
		writeError(w, http.StatusInternalServerError, "database_error", "Could not update student.")
		return
	}
	if userID.Valid {
		if _, err := tx.Exec(`UPDATE users SET full_name = ? WHERE id = ?`, input.FullName, userID.Int64); err != nil {
			writeError(w, http.StatusInternalServerError, "database_error", "Could not update student login name.")
			return
		}
	}
	if err := tx.Commit(); err != nil {
		writeError(w, http.StatusInternalServerError, "database_error", "Could not finish student update.")
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"message": "Student updated."})
}

func (a *App) deleteStudent(w http.ResponseWriter, r *http.Request) {
	if _, ok := a.requireUser(w, r, "admin"); !ok {
		return
	}
	id, err := parseID(r.PathValue("id"))
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid_id", err.Error())
		return
	}
	tx, err := a.db.Begin()
	if err != nil {
		writeError(w, http.StatusInternalServerError, "database_error", "Could not delete student.")
		return
	}
	defer tx.Rollback()
	var userID sql.NullInt64
	if err := tx.QueryRow(`SELECT user_id FROM students WHERE id = ?`, id).Scan(&userID); err != nil {
		if err == sql.ErrNoRows {
			writeError(w, http.StatusNotFound, "student_not_found", "Student was not found.")
		} else {
			writeError(w, http.StatusInternalServerError, "database_error", "Could not load student.")
		}
		return
	}
	if _, err := tx.Exec(`DELETE FROM students WHERE id = ?`, id); err != nil {
		writeError(w, http.StatusInternalServerError, "database_error", "Could not delete student record.")
		return
	}
	if userID.Valid {
		if _, err := tx.Exec(`DELETE FROM users WHERE id = ?`, userID.Int64); err != nil {
			writeError(w, http.StatusInternalServerError, "database_error", "Could not delete student login.")
			return
		}
	}
	if err := tx.Commit(); err != nil {
		writeError(w, http.StatusInternalServerError, "database_error", "Could not finish student deletion.")
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"message": "Student and linked login deleted."})
}

func classExists(db *sql.DB, classID int64) error {
	var exists int
	return db.QueryRow(`SELECT 1 FROM classes WHERE id = ?`, classID).Scan(&exists)
}

func getClassIDFromStudent(db *sql.DB, studentID int64) (int64, error) {
	var classID int64
	err := db.QueryRow(`SELECT class_id FROM students WHERE id = ?`, studentID).Scan(&classID)
	return classID, err
}
