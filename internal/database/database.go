package database

import (
	"database/sql"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"golang.org/x/crypto/bcrypt"
	_ "modernc.org/sqlite"
)

// Open creates the database folder, opens SQLite, creates the schema, and
// inserts a small set of demo data when it is missing. Existing records remain.
func Open(path string) (*sql.DB, error) {
	if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
		return nil, fmt.Errorf("create database directory: %w", err)
	}

	db, err := sql.Open("sqlite", path)
	if err != nil {
		return nil, fmt.Errorf("open sqlite: %w", err)
	}

	// SQLite is sufficient for this single-instance student project. A single
	// connection also keeps the foreign-key PRAGMA consistent for this app.
	db.SetMaxOpenConns(1)
	db.SetMaxIdleConns(1)

	if err := db.Ping(); err != nil {
		db.Close()
		return nil, fmt.Errorf("ping sqlite: %w", err)
	}

	if _, err := db.Exec(`PRAGMA foreign_keys = ON;`); err != nil {
		db.Close()
		return nil, fmt.Errorf("enable sqlite foreign keys: %w", err)
	}

	if err := migrate(db); err != nil {
		db.Close()
		return nil, err
	}

	if err := seedDemoData(db); err != nil {
		db.Close()
		return nil, err
	}

	return db, nil
}

func migrate(db *sql.DB) error {
	const schema = `
	CREATE TABLE IF NOT EXISTS users (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		username TEXT NOT NULL COLLATE NOCASE UNIQUE,
		full_name TEXT NOT NULL,
		password_hash TEXT NOT NULL,
		role TEXT NOT NULL CHECK (role IN ('admin', 'teacher', 'student')),
		created_at TEXT NOT NULL DEFAULT CURRENT_TIMESTAMP
	);

	CREATE TABLE IF NOT EXISTS classes (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		name TEXT NOT NULL,
		section TEXT NOT NULL,
		academic_year INTEGER NOT NULL,
		UNIQUE(name, section, academic_year)
	);

	CREATE TABLE IF NOT EXISTS students (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		student_code TEXT NOT NULL COLLATE NOCASE UNIQUE,
		full_name TEXT NOT NULL,
		roll_number INTEGER NOT NULL CHECK (roll_number > 0),
		class_id INTEGER NOT NULL,
		date_of_birth TEXT,
		user_id INTEGER UNIQUE,
		created_at TEXT NOT NULL DEFAULT CURRENT_TIMESTAMP,
		FOREIGN KEY (class_id) REFERENCES classes(id) ON DELETE RESTRICT,
		FOREIGN KEY (user_id) REFERENCES users(id) ON DELETE SET NULL,
		UNIQUE(class_id, roll_number)
	);

	CREATE TABLE IF NOT EXISTS subjects (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		code TEXT NOT NULL COLLATE NOCASE UNIQUE,
		name TEXT NOT NULL COLLATE NOCASE UNIQUE
	);

	CREATE TABLE IF NOT EXISTS attendance (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		student_id INTEGER NOT NULL,
		attendance_date TEXT NOT NULL,
		status TEXT NOT NULL CHECK (status IN ('present', 'absent', 'late')),
		recorded_by INTEGER,
		created_at TEXT NOT NULL DEFAULT CURRENT_TIMESTAMP,
		FOREIGN KEY (student_id) REFERENCES students(id) ON DELETE CASCADE,
		FOREIGN KEY (recorded_by) REFERENCES users(id) ON DELETE SET NULL,
		UNIQUE(student_id, attendance_date)
	);

	CREATE TABLE IF NOT EXISTS exams (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		name TEXT NOT NULL,
		class_id INTEGER NOT NULL,
		exam_date TEXT NOT NULL,
		created_by INTEGER,
		created_at TEXT NOT NULL DEFAULT CURRENT_TIMESTAMP,
		FOREIGN KEY (class_id) REFERENCES classes(id) ON DELETE RESTRICT,
		FOREIGN KEY (created_by) REFERENCES users(id) ON DELETE SET NULL,
		UNIQUE(name, class_id, exam_date)
	);

	CREATE TABLE IF NOT EXISTS marks (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		student_id INTEGER NOT NULL,
		subject_id INTEGER NOT NULL,
		exam_id INTEGER NOT NULL,
		obtained_marks REAL NOT NULL CHECK (obtained_marks >= 0),
		full_marks REAL NOT NULL CHECK (full_marks > 0 AND obtained_marks <= full_marks),
		entered_by INTEGER,
		created_at TEXT NOT NULL DEFAULT CURRENT_TIMESTAMP,
		FOREIGN KEY (student_id) REFERENCES students(id) ON DELETE CASCADE,
		FOREIGN KEY (subject_id) REFERENCES subjects(id) ON DELETE RESTRICT,
		FOREIGN KEY (exam_id) REFERENCES exams(id) ON DELETE CASCADE,
		FOREIGN KEY (entered_by) REFERENCES users(id) ON DELETE SET NULL,
		UNIQUE(student_id, subject_id, exam_id)
	);

	CREATE TABLE IF NOT EXISTS notices (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		title TEXT NOT NULL,
		body TEXT NOT NULL,
		created_by INTEGER,
		created_at TEXT NOT NULL DEFAULT CURRENT_TIMESTAMP,
		FOREIGN KEY (created_by) REFERENCES users(id) ON DELETE SET NULL
	);

	CREATE INDEX IF NOT EXISTS idx_students_class ON students(class_id);
	CREATE INDEX IF NOT EXISTS idx_attendance_date ON attendance(attendance_date);
	CREATE INDEX IF NOT EXISTS idx_marks_exam ON marks(exam_id, subject_id);
	CREATE INDEX IF NOT EXISTS idx_notices_created ON notices(created_at);
	`

	// Execute statements individually so the schema does not depend on a
	// driver's multi-statement Exec behavior.
	for _, statement := range strings.Split(schema, ";") {
		statement = strings.TrimSpace(statement)
		if statement == "" {
			continue
		}
		if _, err := db.Exec(statement); err != nil {
			return fmt.Errorf("create database schema: %w", err)
		}
	}
	return nil
}

func seedDemoData(db *sql.DB) error {
	adminID, err := ensureUser(db, "admin", "ShikkhaSetu Administrator", "admin", "Admin123!")
	if err != nil {
		return err
	}
	teacherID, err := ensureUser(db, "teacher", "Demo Teacher", "teacher", "Teacher123!")
	if err != nil {
		return err
	}
	studentUserID, err := ensureUser(db, "student", "Nusrat Jahan", "student", "Student123!")
	if err != nil {
		return err
	}

	class8ID, err := ensureClass(db, "Class 8", "A", time.Now().Year())
	if err != nil {
		return err
	}
	class9ID, err := ensureClass(db, "Class 9", "A", time.Now().Year())
	if err != nil {
		return err
	}

	subjectIDs := make(map[string]int64)
	for _, subject := range []struct{ Code, Name string }{
		{"MATH", "Mathematics"}, {"ENG", "English"}, {"SCI", "Science"},
	} {
		id, err := ensureSubject(db, subject.Code, subject.Name)
		if err != nil {
			return err
		}
		subjectIDs[subject.Name] = id
	}

	students := []struct {
		Code, Name string
		Roll       int
		ClassID    int64
		UserID     any
	}{
		{"STU-001", "Nusrat Jahan", 1, class8ID, studentUserID},
		{"STU-002", "Arif Hasan", 2, class8ID, nil},
		{"STU-003", "Samia Rahman", 3, class8ID, nil},
		{"STU-004", "Rafi Ahmed", 4, class8ID, nil},
		{"STU-005", "Tanvir Islam", 1, class9ID, nil},
		{"STU-006", "Mitu Akter", 2, class9ID, nil},
	}
	for _, student := range students {
		if _, err := db.Exec(`
			INSERT OR IGNORE INTO students (student_code, full_name, roll_number, class_id, user_id)
			VALUES (?, ?, ?, ?, ?)
		`, student.Code, student.Name, student.Roll, student.ClassID, student.UserID); err != nil {
			return fmt.Errorf("seed student %s: %w", student.Code, err)
		}
	}
	// If the sample student existed before the demo account was created, link it.
	if _, err := db.Exec(`UPDATE students SET user_id = ? WHERE student_code = 'STU-001' AND user_id IS NULL`, studentUserID); err != nil {
		return err
	}

	// Seed a 25-day attendance history once for the demo student. 17/25 days
	// attended gives a stable 68% example for the support indicator. On future
	// launches, preserve real edits rather than creating a new synthetic day.
	var demoStudentID int64
	if err := db.QueryRow(`SELECT id FROM students WHERE student_code = 'STU-001'`).Scan(&demoStudentID); err != nil {
		return err
	}
	today := time.Now()
	var demoAttendanceCount int
	if err := db.QueryRow(`SELECT COUNT(*) FROM attendance WHERE student_id = ?`, demoStudentID).Scan(&demoAttendanceCount); err != nil {
		return err
	}
	if demoAttendanceCount == 0 {
		for day := 0; day < 25; day++ {
			date := today.AddDate(0, 0, -day).Format("2006-01-02")
			status := "present"
			if day >= 17 {
				status = "absent"
			}
			if _, err := db.Exec(`
				INSERT OR IGNORE INTO attendance (student_id, attendance_date, status, recorded_by)
				VALUES (?, ?, ?, ?)
			`, demoStudentID, date, status, teacherID); err != nil {
				return fmt.Errorf("seed attendance: %w", err)
			}
		}
	}

	// Give the other demo students a few recent attendance records only if
	// they have no history yet.
	for _, code := range []string{"STU-002", "STU-003", "STU-004", "STU-005", "STU-006"} {
		var id int64
		if err := db.QueryRow(`SELECT id FROM students WHERE student_code = ?`, code).Scan(&id); err != nil {
			return err
		}
		var attendanceCount int
		if err := db.QueryRow(`SELECT COUNT(*) FROM attendance WHERE student_id = ?`, id).Scan(&attendanceCount); err != nil {
			return err
		}
		if attendanceCount > 0 {
			continue
		}
		for day := 0; day < 5; day++ {
			status := "present"
			if code == "STU-004" && day == 2 {
				status = "late"
			}
			date := today.AddDate(0, 0, -day).Format("2006-01-02")
			if _, err := db.Exec(`
				INSERT OR IGNORE INTO attendance (student_id, attendance_date, status, recorded_by)
				VALUES (?, ?, ?, ?)
			`, id, date, status, teacherID); err != nil {
				return err
			}
		}
	}

	// Find the demo exam by its stable identity before creating it. This avoids
	// adding a new synthetic exam every time the database is reopened.
	var examID int64
	err = db.QueryRow(`SELECT id FROM exams WHERE name = 'First Term Assessment' AND class_id = ? ORDER BY id LIMIT 1`, class8ID).Scan(&examID)
	if err == sql.ErrNoRows {
		examDate := today.AddDate(0, 0, -2).Format("2006-01-02")
		result, insertErr := db.Exec(`
			INSERT INTO exams (name, class_id, exam_date, created_by)
			VALUES ('First Term Assessment', ?, ?, ?)
		`, class8ID, examDate, teacherID)
		if insertErr != nil {
			return insertErr
		}
		examID, err = result.LastInsertId()
		if err != nil {
			return err
		}
	} else if err != nil {
		return err
	}

	demoMarks := map[string][]float64{
		"STU-001": {35, 38, 32},
		"STU-002": {81, 74, 78},
		"STU-003": {95, 88, 91},
		"STU-004": {55, 62, 58},
	}
	orderedSubjects := []string{"Mathematics", "English", "Science"}
	for code, marks := range demoMarks {
		var studentID int64
		if err := db.QueryRow(`SELECT id FROM students WHERE student_code = ?`, code).Scan(&studentID); err != nil {
			return err
		}
		for index, subjectName := range orderedSubjects {
			if _, err := db.Exec(`
				INSERT OR IGNORE INTO marks (student_id, subject_id, exam_id, obtained_marks, full_marks, entered_by)
				VALUES (?, ?, ?, ?, 100, ?)
			`, studentID, subjectIDs[subjectName], examID, marks[index], teacherID); err != nil {
				return fmt.Errorf("seed marks: %w", err)
			}
		}
	}

	if _, err := db.Exec(`
		INSERT INTO notices (title, body, created_by)
		SELECT ?, ?, ? WHERE NOT EXISTS (SELECT 1 FROM notices WHERE title = ?)
	`, "Examination preparation", "Please review the syllabus and ask your subject teacher if you need help.", adminID, "Examination preparation"); err != nil {
		return err
	}
	if _, err := db.Exec(`
		INSERT INTO notices (title, body, created_by)
		SELECT ?, ?, ? WHERE NOT EXISTS (SELECT 1 FROM notices WHERE title = ?)
	`, "Attendance reminder", "Regular attendance helps students keep up with classwork.", teacherID, "Attendance reminder"); err != nil {
		return err
	}

	return nil
}

func ensureUser(db *sql.DB, username, fullName, role, password string) (int64, error) {
	var id int64
	var existingHash string
	err := db.QueryRow(`SELECT id, password_hash FROM users WHERE username = ?`, username).Scan(&id, &existingHash)
	if err == nil {
		// Demo credentials are documented for local coursework. If a database
		// already contains the same demo username with an old/invalid password
		// hash, repair that hash so the published demo login works reliably.
		if bcrypt.CompareHashAndPassword([]byte(existingHash), []byte(password)) == nil {
			return id, nil
		}
		hash, hashErr := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
		if hashErr != nil {
			return 0, fmt.Errorf("hash demo password: %w", hashErr)
		}
		_, updateErr := db.Exec(`UPDATE users SET full_name = ?, password_hash = ?, role = ? WHERE id = ?`, fullName, string(hash), role, id)
		if updateErr != nil {
			return 0, fmt.Errorf("repair demo user %s: %w", username, updateErr)
		}
		return id, nil
	}
	if err != sql.ErrNoRows {
		return 0, err
	}

	hash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	if err != nil {
		return 0, fmt.Errorf("hash demo password: %w", err)
	}
	result, err := db.Exec(`INSERT INTO users (username, full_name, password_hash, role) VALUES (?, ?, ?, ?)`, username, fullName, string(hash), role)
	if err != nil {
		return 0, fmt.Errorf("seed demo user %s: %w", username, err)
	}
	return result.LastInsertId()
}

func ensureClass(db *sql.DB, name, section string, year int) (int64, error) {
	if _, err := db.Exec(`INSERT OR IGNORE INTO classes (name, section, academic_year) VALUES (?, ?, ?)`, name, section, year); err != nil {
		return 0, err
	}
	var id int64
	err := db.QueryRow(`SELECT id FROM classes WHERE name = ? AND section = ? AND academic_year = ?`, name, section, year).Scan(&id)
	return id, err
}

func ensureSubject(db *sql.DB, code, name string) (int64, error) {
	if _, err := db.Exec(`INSERT OR IGNORE INTO subjects (code, name) VALUES (?, ?)`, code, name); err != nil {
		return 0, err
	}
	var id int64
	err := db.QueryRow(`SELECT id FROM subjects WHERE code = ?`, code).Scan(&id)
	return id, err
}
