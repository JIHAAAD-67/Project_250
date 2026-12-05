// This file holds the "master data" of the school: the records that other
// features are built on top of. Classes and subjects must exist before a
// student can be enrolled, and students must exist before attendance can be
// marked or marks can be entered.
//
// Who may do what here:
//
//	admin   - may create, edit and delete everything in this file
//	teacher - may read the lists
//	student - may read the class list and their OWN student record only
package app

import (
	"database/sql"
	"fmt"
	"net/http"
	"strings"

	"golang.org/x/crypto/bcrypt"
)

// Class is one class-and-section group for one academic year, such as
// "Class 8, Section A, 2026".
type Class struct {
	ID           int64  `json:"id"`
	Name         string `json:"name"`
	Section      string `json:"section"`
	AcademicYear int    `json:"academic_year"`
}

// Subject is a taught subject, for example MATH / Mathematics.
type Subject struct {
	ID   int64  `json:"id"`
	Code string `json:"code"`
	Name string `json:"name"`
}

// Student is one student's profile.
//
// ClassName, Section and AcademicYear are not stored in the students table;
// they are fetched by joining the classes table so the UI can show "Class 8 A"
// instead of a meaningless class_id number. Username comes from the linked
// login account, if the student has one.
type Student struct {
	ID           int64  `json:"id"`
	StudentCode  string `json:"student_code"` // the school's own code, e.g. STU-001
	FullName     string `json:"full_name"`
	RollNumber   int    `json:"roll_number"`
	ClassID      int64  `json:"class_id"`
	ClassName    string `json:"class_name"`
	Section      string `json:"section"`
	AcademicYear int    `json:"academic_year"`
	DateOfBirth  string `json:"date_of_birth,omitempty"`
	Username     string `json:"username,omitempty"`
	// Guardian details, shown on the student's own dashboard.
	FatherName    string `json:"father_name,omitempty"`
	MotherName    string `json:"mother_name,omitempty"`
	GuardianPhone string `json:"guardian_phone,omitempty"`
}

// listClasses returns the classes. Anyone signed in may call it, but a student
// receives only the class they belong to.
func (a *App) listClasses(w http.ResponseWriter, r *http.Request) {
	user, ok := a.requireUser(w, r)
	if !ok {
		return
	}
	// Staff see every class...
	query := `SELECT id, name, section, academic_year FROM classes ORDER BY academic_year DESC, name, section`
	args := []any{}
	// ...but for a student the query is replaced with one that joins through
	// the students table and filters to that single student.
	if user.Role == "student" {
		if user.StudentID == nil {
			// A student login with no linked record: return an empty list
			// rather than an error, so the page still works.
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
	// Close the result set when the function ends, whichever way it ends.
	defer rows.Close()
	// make(..., 0) rather than nil so empty results become [] in JSON, not null.
	classes := make([]Class, 0)
	// rows.Next() steps through the results one row at a time.
	for rows.Next() {
		var item Class
		// Scan copies the columns of the current row into these variables, in
		// the same order as the SELECT. & passes their addresses so Scan can
		// write into them.
		if err := rows.Scan(&item.ID, &item.Name, &item.Section, &item.AcademicYear); err != nil {
			writeError(w, http.StatusInternalServerError, "database_error", "Could not read classes.")
			return
		}
		classes = append(classes, item)
	}
	// A failure part-way through reading would otherwise return a
	// short list with a success status, which would look like real data.
	if err := rows.Err(); err != nil {
		writeError(w, http.StatusInternalServerError, "database_error", "Could not read classes.")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"classes": classes})
}

// createClass adds a class. Admin only.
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
	// TrimSpace removes stray spaces so " Class 8 " cannot become a second,
	// different-looking class.
	input.Name = strings.TrimSpace(input.Name)
	input.Section = strings.TrimSpace(input.Section)
	if input.Name == "" || input.Section == "" || input.AcademicYear < 2000 || input.AcademicYear > 2100 {
		writeError(w, http.StatusBadRequest, "invalid_class", "Enter a class name, section, and a valid academic year.")
		return
	}
	result, err := a.db.Exec(`INSERT INTO classes (name, section, academic_year) VALUES (?, ?, ?)`, input.Name, input.Section, input.AcademicYear)
	if err != nil {
		// The UNIQUE(name, section, academic_year) rule in the schema rejected
		// a duplicate. 409 Conflict explains that far better than a 500.
		if isUniqueError(err) {
			writeError(w, http.StatusConflict, "duplicate_class", "That class, section, and academic year already exist.")
			return
		}
		writeError(w, http.StatusInternalServerError, "database_error", "Could not create class.")
		return
	}
	// The database chose the new id, so ask for it and send the complete record
	// back. 201 Created is the correct status for "a new thing now exists".
	id, _ := result.LastInsertId()
	writeJSON(w, http.StatusCreated, map[string]any{"class": Class{ID: id, Name: input.Name, Section: input.Section, AcademicYear: input.AcademicYear}})
}

// listSubjects returns every subject. Any signed-in user may read this list.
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
	// A failure part-way through reading would otherwise return a
	// short list with a success status, which would look like real data.
	if err := rows.Err(); err != nil {
		writeError(w, http.StatusInternalServerError, "database_error", "Could not read subjects.")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"subjects": subjects})
}

// createSubject adds a subject. Admin only.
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
	// Codes are stored in capitals so "math" and "MATH" cannot both be created.
	input.Code = strings.ToUpper(strings.TrimSpace(input.Code))
	input.Name = strings.TrimSpace(input.Name)
	// Length limits stop someone pasting an enormous value into the database.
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

// listStudents returns student profiles.
//
// This handler is a good example of role-based filtering. The query is built in
// three ways: a student gets a WHERE limiting results to their own record;
// staff may optionally filter by ?class_id=...; otherwise everyone is returned.
func (a *App) listStudents(w http.ResponseWriter, r *http.Request) {
	user, ok := a.requireUser(w, r)
	if !ok {
		return
	}
	// JOIN classes brings in the readable class name; LEFT JOIN users brings in
	// the login name but still returns students who have no account, where
	// COALESCE turns the resulting NULL into an empty string.
	query := `
		SELECT s.id, s.student_code, s.full_name, s.roll_number, s.class_id,
		       c.name, c.section, c.academic_year, COALESCE(s.date_of_birth, ''), COALESCE(u.username, ''),
		       COALESCE(s.father_name, ''), COALESCE(s.mother_name, ''), COALESCE(s.guardian_phone, '')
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
		// The crucial line for privacy: a student can only ever see themselves.
		// Note that the id comes from the SERVER's session, never from the
		// request, so it cannot be tampered with.
		query += ` WHERE s.id = ?`
		args = append(args, *user.StudentID)
	} else if classID := strings.TrimSpace(r.URL.Query().Get("class_id")); classID != "" {
		// r.URL.Query() reads the part after ? in the address bar.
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
			&item.ClassName, &item.Section, &item.AcademicYear, &item.DateOfBirth, &item.Username,
			&item.FatherName, &item.MotherName, &item.GuardianPhone); err != nil {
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

// createStudent registers a student profile AND its login account together.
// Admin only.
//
// This is the best example of a transaction in the project. Two rows must be
// created: one in users and one in students. Creating a login that belongs to
// no student, or a student who can never sign in, would both be wrong, so the
// two inserts are wrapped in a transaction and either both succeed or neither
// does.
func (a *App) createStudent(w http.ResponseWriter, r *http.Request) {
	if _, ok := a.requireUser(w, r, "admin"); !ok {
		return
	}
	// Note there is no student_code and no username here. Both the student ID
	// and the login ID are generated by the server (see below), so two admins
	// can never invent the same one. The admin only chooses the first password.
	var input struct {
		FullName      string `json:"full_name"`
		RollNumber    int    `json:"roll_number"`
		ClassID       int64  `json:"class_id"`
		DateOfBirth   string `json:"date_of_birth"`
		FatherName    string `json:"father_name"`
		MotherName    string `json:"mother_name"`
		GuardianPhone string `json:"guardian_phone"`
		Password      string `json:"password"`
	}
	if err := decodeJSON(w, r, &input); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_json", err.Error())
		return
	}
	input.FullName = strings.TrimSpace(input.FullName)
	input.DateOfBirth = strings.TrimSpace(input.DateOfBirth)
	input.FatherName = strings.TrimSpace(input.FatherName)
	input.MotherName = strings.TrimSpace(input.MotherName)
	input.GuardianPhone = strings.TrimSpace(input.GuardianPhone)
	// Validation happens in layers: required fields, then lengths, then the
	// password rule, then the date format, then that the class really exists.
	if input.FullName == "" || input.ClassID <= 0 || input.RollNumber <= 0 {
		writeError(w, http.StatusBadRequest, "invalid_student", "Name, class, and a positive roll number are required.")
		return
	}
	if input.FatherName == "" || input.MotherName == "" || input.GuardianPhone == "" {
		writeError(w, http.StatusBadRequest, "invalid_guardian", "Father's name, mother's name, and a guardian phone number are required.")
		return
	}
	if len(input.FullName) > 120 ||
		len(input.FatherName) > 120 || len(input.MotherName) > 120 || len(input.GuardianPhone) > 30 {
		writeError(w, http.StatusBadRequest, "invalid_student", "One or more text fields are too long.")
		return
	}
	if len(input.Password) < 8 {
		writeError(w, http.StatusBadRequest, "weak_password", "The initial student password must contain at least 8 characters.")
		return
	}
	// Date of birth is optional, so it is only checked when something was typed.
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
	// Hash the password BEFORE opening the transaction: bcrypt is deliberately
	// slow, and there is no reason to hold the database open while it runs.
	passwordHash, err := bcrypt.GenerateFromPassword([]byte(input.Password), bcrypt.DefaultCost)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "password_error", "Could not prepare the account password.")
		return
	}

	// Begin starts the transaction. From here on the work uses tx, not a.db.
	tx, err := a.db.Begin()
	if err != nil {
		writeError(w, http.StatusInternalServerError, "database_error", "Could not start student registration.")
		return
	}
	// This deferred Rollback is the safety net. If the function returns early
	// because of any error below, the rollback undoes everything. After a
	// successful Commit it simply does nothing, so it is always safe to defer.
	defer tx.Rollback()
	// Generate the student ID. Taking the highest number already used and
	// adding one keeps the sequence tidy, and doing it inside the transaction
	// stops two registrations picking the same number at the same moment.
	// SUBSTR(student_code, 5) drops the "STD-" prefix so the rest can be read
	// as a number.
	var highest int64
	if err := tx.QueryRow(`
		SELECT COALESCE(MAX(CAST(SUBSTR(student_code, 5) AS INTEGER)), 0)
		FROM students WHERE student_code LIKE 'STD-%'
	`).Scan(&highest); err != nil {
		writeError(w, http.StatusInternalServerError, "database_error", "Could not work out the next student ID.")
		return
	}
	// %05d pads with zeros to five digits, giving STD-00001, STD-00002 and so on.
	studentCode := fmt.Sprintf("STD-%05d", highest+1)
	// The login ID is the same number written the way people type a username:
	// STD-00007 becomes std00007. One number to remember, two clear uses.
	loginID := fmt.Sprintf("std%05d", highest+1)

	// First insert: the login account, using the generated login ID.
	userResult, err := tx.Exec(`INSERT INTO users (username, full_name, password_hash, role) VALUES (?, ?, ?, 'student')`, loginID, input.FullName, string(passwordHash))
	if err != nil {
		if isUniqueError(err) {
			writeError(w, http.StatusConflict, "duplicate_account", "The generated login ID "+loginID+" is already taken. Please contact the administrator.")
			return
		}
		writeError(w, http.StatusInternalServerError, "database_error", "Could not create student login.")
		return
	}
	// The students row needs the id the database just generated for the user.
	userID, err := userResult.LastInsertId()
	if err != nil {
		writeError(w, http.StatusInternalServerError, "database_error", "Could not create student login.")
		return
	}

	// Second insert: the student profile, linked to that account.
	// NULLIF(?, '') stores a real NULL when no date of birth was typed, instead
	// of an empty string pretending to be a date.
	studentResult, err := tx.Exec(`
		INSERT INTO students (student_code, full_name, roll_number, class_id, date_of_birth,
		                      father_name, mother_name, guardian_phone, user_id)
		VALUES (?, ?, ?, ?, NULLIF(?, ''), ?, ?, ?, ?)
	`, studentCode, input.FullName, input.RollNumber, input.ClassID, input.DateOfBirth,
		input.FatherName, input.MotherName, input.GuardianPhone, userID)
	if err != nil {
		if isUniqueError(err) {
			writeError(w, http.StatusConflict, "duplicate_student", "Student code or roll number is already in use for that class.")
			return
		}
		writeError(w, http.StatusInternalServerError, "database_error", "Could not save student record.")
		return
	}
	// Commit makes both inserts permanent. Until this line nothing is saved.
	if err := tx.Commit(); err != nil {
		writeError(w, http.StatusInternalServerError, "database_error", "Could not finish student registration.")
		return
	}
	id, _ := studentResult.LastInsertId()
	student := Student{
		ID: id, StudentCode: studentCode, FullName: input.FullName, RollNumber: input.RollNumber,
		ClassID: input.ClassID, DateOfBirth: input.DateOfBirth, Username: loginID,
		FatherName: input.FatherName, MotherName: input.MotherName, GuardianPhone: input.GuardianPhone,
	}
	// Both generated values are sent back so the page can show them to the
	// admin straight away, to pass on to the student.
	writeJSON(w, http.StatusCreated, map[string]any{
		"student":    student,
		"student_id": studentCode,
		"login_id":   loginID,
		"message":    "Student registered. Student ID " + studentCode + ", login ID " + loginID + ".",
	})
}

// updateStudent edits a student profile. Admin only.
//
// A transaction is used again because changing the name may have to update two
// tables: the students row and the linked users row, so the name shown on the
// profile and the name on the login never drift apart.
func (a *App) updateStudent(w http.ResponseWriter, r *http.Request) {
	if _, ok := a.requireUser(w, r, "admin"); !ok {
		return
	}
	// PathValue reads the {id} placeholder from the route
	// "PUT /api/students/{id}" registered in app.go.
	id, err := parseID(r.PathValue("id"))
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid_id", err.Error())
		return
	}
	// Note there is no password here: editing a profile must not silently
	// change someone's login password. There is no student_code either, because
	// the school code is assigned once at registration and never edited.
	var input struct {
		FullName      string `json:"full_name"`
		RollNumber    int    `json:"roll_number"`
		ClassID       int64  `json:"class_id"`
		DateOfBirth   string `json:"date_of_birth"`
		FatherName    string `json:"father_name"`
		MotherName    string `json:"mother_name"`
		GuardianPhone string `json:"guardian_phone"`
	}
	if err := decodeJSON(w, r, &input); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_json", err.Error())
		return
	}
	input.FullName = strings.TrimSpace(input.FullName)
	input.DateOfBirth = strings.TrimSpace(input.DateOfBirth)
	input.FatherName = strings.TrimSpace(input.FatherName)
	input.MotherName = strings.TrimSpace(input.MotherName)
	input.GuardianPhone = strings.TrimSpace(input.GuardianPhone)
	if input.FullName == "" || input.RollNumber <= 0 || input.ClassID <= 0 {
		writeError(w, http.StatusBadRequest, "invalid_student", "Name, class, and a positive roll number are required.")
		return
	}
	if input.FatherName == "" || input.MotherName == "" || input.GuardianPhone == "" {
		writeError(w, http.StatusBadRequest, "invalid_guardian", "Father's name, mother's name, and a guardian phone number are required.")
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
	// Find out whether this student has a login account before changing things.
	var userID sql.NullInt64
	if err := tx.QueryRow(`SELECT user_id FROM students WHERE id = ?`, id).Scan(&userID); err != nil {
		// Distinguish "no such student" (404) from a genuine database fault (500).
		if err == sql.ErrNoRows {
			writeError(w, http.StatusNotFound, "student_not_found", "Student was not found.")
		} else {
			writeError(w, http.StatusInternalServerError, "database_error", "Could not load student.")
		}
		return
	}
	_, err = tx.Exec(`
		UPDATE students
		SET full_name = ?, roll_number = ?, class_id = ?, date_of_birth = NULLIF(?, ''),
		    father_name = ?, mother_name = ?, guardian_phone = ?
		WHERE id = ?
	`, input.FullName, input.RollNumber, input.ClassID, input.DateOfBirth,
		input.FatherName, input.MotherName, input.GuardianPhone, id)
	if err != nil {
		if isUniqueError(err) {
			writeError(w, http.StatusConflict, "duplicate_student", "Student code or roll number is already in use for that class.")
			return
		}
		writeError(w, http.StatusInternalServerError, "database_error", "Could not update student.")
		return
	}
	// Only update the login name when a login actually exists.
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

// deleteStudent removes a student and their login. Admin only.
//
// Attendance rows and marks disappear automatically because those tables were
// declared with ON DELETE CASCADE in the schema. The users row is NOT automatic
// (students.user_id uses ON DELETE SET NULL, which protects the student record
// when an account is removed), so it is deleted explicitly here, inside the
// same transaction.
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
	// Read the linked account id first; after the student row is deleted there
	// would be no way to find it.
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

// classExists returns nil when a class with this id exists. Handlers call it
// before saving, so a bad class_id produces a clear "Select an existing class"
// message instead of a raw foreign-key error from the database.
func classExists(db *sql.DB, classID int64) error {
	var exists int
	return db.QueryRow(`SELECT 1 FROM classes WHERE id = ?`, classID).Scan(&exists)
}

// resetStudentPassword sets a new login password for one student. Admin only.
//
// Why this exists: a primary-school pupil who forgets a password has no other
// way back in. updateStudent deliberately refuses to touch passwords, and
// deleting the student in order to register them again would cascade away
// their attendance, marks and fee records and issue them a new student code.
//
// Three things happen together, so a reset always leaves a usable account:
//
//   - the new password replaces the stored bcrypt hash;
//   - every session row for that login is deleted, so a browser that was still
//     signed in is turned out instead of being left open;
//   - the failed-sign-in counter is cleared, so a pupil who locked the account
//     by guessing does not have to sit out the fifteen minutes as well.
func (a *App) resetStudentPassword(w http.ResponseWriter, r *http.Request) {
	if _, ok := a.requireUser(w, r, "admin"); !ok {
		return
	}
	// PathValue reads {id} from "PUT /api/students/{id}/password" in app.go.
	id, err := parseID(r.PathValue("id"))
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid_id", err.Error())
		return
	}
	var input struct {
		Password string `json:"password"`
	}
	if err := decodeJSON(w, r, &input); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_json", err.Error())
		return
	}
	// The same rule registration uses, so "an acceptable password" means one
	// thing across the whole application.
	if len(input.Password) < 8 {
		writeError(w, http.StatusBadRequest, "weak_password", "The new password must contain at least 8 characters.")
		return
	}
	// Find the login that belongs to this student before changing anything.
	var userID sql.NullInt64
	var username sql.NullString
	err = a.db.QueryRow(`
		SELECT s.user_id, u.username
		FROM students s LEFT JOIN users u ON u.id = s.user_id
		WHERE s.id = ?
	`, id).Scan(&userID, &username)
	if err != nil {
		// Separate "no such student" (404) from a real database fault (500).
		if err == sql.ErrNoRows {
			writeError(w, http.StatusNotFound, "student_not_found", "Student was not found.")
		} else {
			writeError(w, http.StatusInternalServerError, "database_error", "Could not load student.")
		}
		return
	}
	// students.user_id is ON DELETE SET NULL, so a student record can outlive
	// its login. There is no password to reset in that case.
	if !userID.Valid {
		writeError(w, http.StatusConflict, "no_login", "This student does not have a login account.")
		return
	}
	// Hash before opening the transaction: bcrypt is deliberately slow and
	// there is no reason to hold the database open while it runs.
	passwordHash, err := bcrypt.GenerateFromPassword([]byte(input.Password), bcrypt.DefaultCost)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "password_error", "Could not prepare the new password.")
		return
	}
	// A transaction keeps the two writes together: a password that changed
	// while old sessions survived would leave the student signed in on a
	// device with a password nobody knows.
	tx, err := a.db.Begin()
	if err != nil {
		writeError(w, http.StatusInternalServerError, "database_error", "Could not reset the password.")
		return
	}
	defer tx.Rollback()
	if _, err := tx.Exec(`UPDATE users SET password_hash = ? WHERE id = ?`, string(passwordHash), userID.Int64); err != nil {
		writeError(w, http.StatusInternalServerError, "database_error", "Could not save the new password.")
		return
	}
	if _, err := tx.Exec(`DELETE FROM sessions WHERE user_id = ?`, userID.Int64); err != nil {
		writeError(w, http.StatusInternalServerError, "database_error", "Could not sign the student out of old sessions.")
		return
	}
	if err := tx.Commit(); err != nil {
		writeError(w, http.StatusInternalServerError, "database_error", "Could not finish the password reset.")
		return
	}
	// Only once the change is safely committed. The counter lives in memory,
	// so clearing it cannot be rolled back with the transaction.
	if username.Valid {
		a.clearLoginFailures(username.String)
	}
	writeJSON(w, http.StatusOK, map[string]string{
		"message":  "Password reset. The student is signed out everywhere and can sign in with the new password.",
		"username": username.String,
	})
}
