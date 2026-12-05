// This file holds the teacher directory: how the admin registers a teacher,
// gives them login credentials, resets a forgotten password, and removes a
// teacher who has left.
//
// A teacher is simply a row in the users table with role 'teacher'. There is
// no separate teachers table, because the school keeps nothing about a teacher
// beyond the name and login. Every route here is admin only.
package app

import (
	"database/sql"
	"net/http"
	"regexp"
	"strings"

	"golang.org/x/crypto/bcrypt"
)

// Teacher is one entry in the teacher directory. The password hash is never
// part of it, so it can never be sent to a browser by mistake.
type Teacher struct {
	ID        int64  `json:"id"`
	Username  string `json:"username"`
	FullName  string `json:"full_name"`
	CreatedAt string `json:"created_at"`
}

// teacherUsername describes an acceptable login name: 3 to 30 characters of
// lowercase letters, digits, dots and underscores. Spaces and symbols are left
// out because the teacher has to type the name exactly on the sign-in page.
var teacherUsername = regexp.MustCompile(`^[a-z0-9._]{3,30}$`)

// listTeachers returns every teacher account. Admin only.
func (a *App) listTeachers(w http.ResponseWriter, r *http.Request) {
	if _, ok := a.requireUser(w, r, "admin"); !ok {
		return
	}
	rows, err := a.db.Query(`
		SELECT id, username, full_name, created_at
		FROM users WHERE role = 'teacher'
		ORDER BY full_name, username
	`)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "database_error", "Could not load teachers.")
		return
	}
	defer rows.Close()
	teachers := make([]Teacher, 0)
	for rows.Next() {
		var item Teacher
		if err := rows.Scan(&item.ID, &item.Username, &item.FullName, &item.CreatedAt); err != nil {
			writeError(w, http.StatusInternalServerError, "database_error", "Could not read teachers.")
			return
		}
		teachers = append(teachers, item)
	}
	if err := rows.Err(); err != nil {
		writeError(w, http.StatusInternalServerError, "database_error", "Could not read teachers.")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"teachers": teachers})
}

// createTeacher registers a teacher and gives them login credentials in one
// step. Admin only. The admin chooses both the username and the first
// password, then passes them on to the teacher.
func (a *App) createTeacher(w http.ResponseWriter, r *http.Request) {
	if _, ok := a.requireUser(w, r, "admin"); !ok {
		return
	}
	var input struct {
		FullName string `json:"full_name"`
		Username string `json:"username"`
		Password string `json:"password"`
	}
	if err := decodeJSON(w, r, &input); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_json", err.Error())
		return
	}
	input.FullName = strings.TrimSpace(input.FullName)
	// Lower-case the username so "Rahim" and "rahim" are not treated as two
	// people; the database compares usernames without case as well.
	input.Username = strings.ToLower(strings.TrimSpace(input.Username))
	if input.FullName == "" || len(input.FullName) > 120 {
		writeError(w, http.StatusBadRequest, "invalid_teacher", "Enter the teacher's full name (up to 120 characters).")
		return
	}
	if !teacherUsername.MatchString(input.Username) {
		writeError(w, http.StatusBadRequest, "invalid_username", "The username must be 3 to 30 characters: lowercase letters, numbers, dots or underscores.")
		return
	}
	// The same rule as student passwords, so "acceptable" means one thing.
	if len(input.Password) < 8 {
		writeError(w, http.StatusBadRequest, "weak_password", "The initial password must contain at least 8 characters.")
		return
	}
	passwordHash, err := bcrypt.GenerateFromPassword([]byte(input.Password), bcrypt.DefaultCost)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "password_error", "Could not prepare the account password.")
		return
	}
	result, err := a.db.Exec(`INSERT INTO users (username, full_name, password_hash, role) VALUES (?, ?, ?, 'teacher')`,
		input.Username, input.FullName, string(passwordHash))
	if err != nil {
		// users.username is UNIQUE, and it covers every role: a teacher cannot
		// take a username that already belongs to a student or the admin.
		if isUniqueError(err) {
			writeError(w, http.StatusConflict, "duplicate_username", "That username is already taken. Choose another one.")
			return
		}
		writeError(w, http.StatusInternalServerError, "database_error", "Could not register the teacher.")
		return
	}
	id, _ := result.LastInsertId()
	var teacher Teacher
	if err := a.db.QueryRow(`SELECT id, username, full_name, created_at FROM users WHERE id = ?`, id).
		Scan(&teacher.ID, &teacher.Username, &teacher.FullName, &teacher.CreatedAt); err != nil {
		writeError(w, http.StatusInternalServerError, "database_error", "The teacher was registered but could not be read back.")
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{
		"teacher": teacher,
		"message": "Teacher registered. They can sign in with the username " + teacher.Username + " and the password you chose.",
	})
}

// resetTeacherPassword sets a new password for a teacher. Admin only. As with
// students, the teacher is signed out everywhere and any sign-in lockout is
// cleared, so the new password works at once.
func (a *App) resetTeacherPassword(w http.ResponseWriter, r *http.Request) {
	if _, ok := a.requireUser(w, r, "admin"); !ok {
		return
	}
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
	if len(input.Password) < 8 {
		writeError(w, http.StatusBadRequest, "weak_password", "The new password must contain at least 8 characters.")
		return
	}
	// role = 'teacher' in every query keeps this route from ever touching the
	// admin's or a student's account, whatever id is sent.
	var username string
	if err := a.db.QueryRow(`SELECT username FROM users WHERE id = ? AND role = 'teacher'`, id).Scan(&username); err != nil {
		if err == sql.ErrNoRows {
			writeError(w, http.StatusNotFound, "teacher_not_found", "Teacher was not found.")
		} else {
			writeError(w, http.StatusInternalServerError, "database_error", "Could not load the teacher.")
		}
		return
	}
	passwordHash, err := bcrypt.GenerateFromPassword([]byte(input.Password), bcrypt.DefaultCost)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "password_error", "Could not prepare the new password.")
		return
	}
	tx, err := a.db.Begin()
	if err != nil {
		writeError(w, http.StatusInternalServerError, "database_error", "Could not reset the password.")
		return
	}
	defer tx.Rollback()
	if _, err := tx.Exec(`UPDATE users SET password_hash = ? WHERE id = ? AND role = 'teacher'`, string(passwordHash), id); err != nil {
		writeError(w, http.StatusInternalServerError, "database_error", "Could not save the new password.")
		return
	}
	if _, err := tx.Exec(`DELETE FROM sessions WHERE user_id = ?`, id); err != nil {
		writeError(w, http.StatusInternalServerError, "database_error", "Could not sign the teacher out of old sessions.")
		return
	}
	if err := tx.Commit(); err != nil {
		writeError(w, http.StatusInternalServerError, "database_error", "Could not finish the password reset.")
		return
	}
	a.clearLoginFailures(username)
	writeJSON(w, http.StatusOK, map[string]string{
		"message":  "Password reset. The teacher is signed out everywhere and can sign in with the new password.",
		"username": username,
	})
}

// deleteTeacher removes a teacher's account. Admin only.
//
// The work they did stays. Every column that records who entered something
// (attendance, marks, exams, homework, fees) is ON DELETE SET NULL, so those
// rows lose only the author's name; homework then shows "Class teacher".
// Their sessions are ON DELETE CASCADE, so an open browser is signed out.
func (a *App) deleteTeacher(w http.ResponseWriter, r *http.Request) {
	if _, ok := a.requireUser(w, r, "admin"); !ok {
		return
	}
	id, err := parseID(r.PathValue("id"))
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid_id", err.Error())
		return
	}
	result, err := a.db.Exec(`DELETE FROM users WHERE id = ? AND role = 'teacher'`, id)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "database_error", "Could not delete the teacher.")
		return
	}
	if count, _ := result.RowsAffected(); count == 0 {
		writeError(w, http.StatusNotFound, "teacher_not_found", "Teacher was not found.")
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"message": "Teacher account deleted. Records they entered are kept."})
}
