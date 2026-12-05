// Package database owns everything to do with storage: opening the SQLite file,
// creating the tables, and inserting the demo records used for the viva.
//
// How to explain this package to a teacher:
//
//   - migrate() holds the schema: the tables, their columns, and the rules
//     ("constraints") the database itself enforces.
//   - seedDemoData() puts a small, believable school into an empty database so
//     the app is never shown with blank screens.
//   - Both are written to be safe to run again. Starting the app a second time
//     does not duplicate anything and does not erase work already saved.
package database

import (
	"database/sql"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"golang.org/x/crypto/bcrypt"
	// The underscore means "import this package only for its side effect".
	// Importing it registers the "sqlite" driver with database/sql so that
	// sql.Open("sqlite", ...) below knows what to do. We never call it directly.
	// modernc.org/sqlite is SQLite rewritten in pure Go, so no C compiler and no
	// separate SQLite installation are needed.
	_ "modernc.org/sqlite"
)

// Open creates the database folder, opens SQLite, creates the schema, and
// inserts a small set of demo data when it is missing. Existing records remain.
//
// Each step checks for an error and closes the database before giving up, so a
// half-opened database is never handed back to the caller.
func Open(path string) (*sql.DB, error) {
	// SQLite stores the whole database in one file. Create the folder that will
	// hold it (data/) if it does not exist yet.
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

	// sql.Open does not actually contact the database, so Ping is what proves
	// the file is really usable.
	if err := db.Ping(); err != nil {
		db.Close()
		return nil, fmt.Errorf("ping sqlite: %w", err)
	}

	// SQLite ignores foreign keys unless this setting is switched on. Without it
	// the FOREIGN KEY lines in the schema below would be decoration only.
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

// migrate creates every table and index the application needs.
//
// Two ideas worth pointing out in the viva:
//
//   - "CREATE TABLE IF NOT EXISTS" means this function is safe to run on every
//     startup. Existing tables and the rows inside them are left untouched.
//   - The database enforces correctness itself through CHECK and UNIQUE rules.
//     Even if a bug slipped past the Go validation, SQLite would still refuse a
//     negative mark or a duplicate roll number. That is defence in depth.
func migrate(db *sql.DB) error {
	const schema = `
	CREATE TABLE IF NOT EXISTS users (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		-- COLLATE NOCASE makes usernames case-insensitive, so "Admin" and
		-- "admin" are treated as the same account and cannot both be created.
		username TEXT NOT NULL COLLATE NOCASE UNIQUE,
		full_name TEXT NOT NULL,
		-- Only the bcrypt hash is stored. The real password is never saved.
		password_hash TEXT NOT NULL,
		-- CHECK restricts this column to exactly these three words.
		role TEXT NOT NULL CHECK (role IN ('admin', 'teacher', 'student')),
		created_at TEXT NOT NULL DEFAULT CURRENT_TIMESTAMP
	);

	CREATE TABLE IF NOT EXISTS classes (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		name TEXT NOT NULL,
		section TEXT NOT NULL,
		academic_year INTEGER NOT NULL,
		-- The same class and section cannot be created twice in one year.
		UNIQUE(name, section, academic_year)
	);

	CREATE TABLE IF NOT EXISTS students (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		student_code TEXT NOT NULL COLLATE NOCASE UNIQUE,
		full_name TEXT NOT NULL,
		roll_number INTEGER NOT NULL CHECK (roll_number > 0),
		class_id INTEGER NOT NULL,
		date_of_birth TEXT,
		-- Guardian details shown on the student dashboard and entered during
		-- registration. They are optional so an older record stays valid.
		father_name TEXT,
		mother_name TEXT,
		guardian_phone TEXT,
		-- user_id links a student record to a login account. It is optional: a
		-- student may exist on paper without an account yet. UNIQUE stops two
		-- students sharing one login.
		user_id INTEGER UNIQUE,
		created_at TEXT NOT NULL DEFAULT CURRENT_TIMESTAMP,
		-- ON DELETE RESTRICT: a class that still has students cannot be deleted.
		FOREIGN KEY (class_id) REFERENCES classes(id) ON DELETE RESTRICT,
		-- ON DELETE SET NULL: deleting the login leaves the student record intact.
		FOREIGN KEY (user_id) REFERENCES users(id) ON DELETE SET NULL,
		-- Two students in one class cannot share a roll number.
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
		-- ON DELETE CASCADE: removing a student also removes their attendance.
		FOREIGN KEY (student_id) REFERENCES students(id) ON DELETE CASCADE,
		FOREIGN KEY (recorded_by) REFERENCES users(id) ON DELETE SET NULL,
		-- One student can have only ONE status per day. This is the rule that
		-- makes the "upsert" in saveAttendance work (see academics.go).
		UNIQUE(student_id, attendance_date)
	);

	CREATE TABLE IF NOT EXISTS exams (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		name TEXT NOT NULL,
		class_id INTEGER NOT NULL,
		-- Students choose between these two exam types on the Result page.
		exam_type TEXT NOT NULL DEFAULT 'half_yearly' CHECK (exam_type IN ('half_yearly', 'annual')),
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
		-- The database itself refuses marks above the full marks, and refuses a
		-- full-marks value of zero or less.
		full_marks REAL NOT NULL CHECK (full_marks > 0 AND obtained_marks <= full_marks),
		entered_by INTEGER,
		created_at TEXT NOT NULL DEFAULT CURRENT_TIMESTAMP,
		FOREIGN KEY (student_id) REFERENCES students(id) ON DELETE CASCADE,
		FOREIGN KEY (subject_id) REFERENCES subjects(id) ON DELETE RESTRICT,
		FOREIGN KEY (exam_id) REFERENCES exams(id) ON DELETE CASCADE,
		FOREIGN KEY (entered_by) REFERENCES users(id) ON DELETE SET NULL,
		-- One mark per student, per subject, per exam.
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

	-- Homework and assignments written by a teacher for one class. Students
	-- see only the rows belonging to the class they are in.
	CREATE TABLE IF NOT EXISTS homework (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		class_id INTEGER NOT NULL,
		title TEXT NOT NULL,
		body TEXT NOT NULL,
		subject_id INTEGER REFERENCES subjects(id) ON DELETE SET NULL,
		created_by INTEGER,
		created_at TEXT NOT NULL DEFAULT CURRENT_TIMESTAMP,
		FOREIGN KEY (class_id) REFERENCES classes(id) ON DELETE CASCADE,
		FOREIGN KEY (created_by) REFERENCES users(id) ON DELETE SET NULL
	);

	-- One row per student per month. A month with no row counts as unpaid, so
	-- a new student does not need twelve rows created up front.
	CREATE TABLE IF NOT EXISTS fee_status (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		student_id INTEGER NOT NULL,
		fee_year INTEGER NOT NULL,
		fee_month INTEGER NOT NULL CHECK (fee_month BETWEEN 1 AND 12),
		status TEXT NOT NULL CHECK (status IN ('paid', 'unpaid')),
		updated_by INTEGER,
		updated_at TEXT NOT NULL DEFAULT CURRENT_TIMESTAMP,
		FOREIGN KEY (student_id) REFERENCES students(id) ON DELETE CASCADE,
		FOREIGN KEY (updated_by) REFERENCES users(id) ON DELETE SET NULL,
		UNIQUE(student_id, fee_year, fee_month)
	);

	-- Sessions are stored here rather than only in memory, so signing in
	-- survives a server restart.
	CREATE TABLE IF NOT EXISTS sessions (
		-- The long random token that is sent to the browser in the cookie.
		token TEXT PRIMARY KEY,
		user_id INTEGER NOT NULL,
		-- Stored as RFC3339 text, for example 2026-10-19T21:30:00Z.
		expires_at TEXT NOT NULL,
		created_at TEXT NOT NULL DEFAULT CURRENT_TIMESTAMP,
		-- ON DELETE CASCADE revokes someone's sessions the moment their account
		-- is deleted, so a removed student cannot keep using an open browser.
		FOREIGN KEY (user_id) REFERENCES users(id) ON DELETE CASCADE
	);

	-- Indexes do not change what is stored. They make these common lookups
	-- faster, the way an index at the back of a book does.
	CREATE INDEX IF NOT EXISTS idx_students_class ON students(class_id);
	CREATE INDEX IF NOT EXISTS idx_attendance_date ON attendance(attendance_date);
	CREATE INDEX IF NOT EXISTS idx_marks_exam ON marks(exam_id, subject_id);
	CREATE INDEX IF NOT EXISTS idx_notices_created ON notices(created_at);
	CREATE INDEX IF NOT EXISTS idx_sessions_expires ON sessions(expires_at);
	CREATE INDEX IF NOT EXISTS idx_homework_class ON homework(class_id, created_at);
	CREATE INDEX IF NOT EXISTS idx_fee_student ON fee_status(student_id, fee_year);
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
	return addMissingColumns(db)
}

// addMissingColumns brings a database created by an earlier version of this app
// up to date.
//
// This is needed because CREATE TABLE IF NOT EXISTS leaves an existing table
// exactly as it was, so a column added to the schema above would never appear
// in a database that already exists. ALTER TABLE adds it without disturbing the
// records already saved.
func addMissingColumns(db *sql.DB) error {
	wanted := []struct{ Table, Column, Definition string }{
		{"students", "father_name", "TEXT"},
		{"students", "mother_name", "TEXT"},
		{"students", "guardian_phone", "TEXT"},
		{"exams", "exam_type", "TEXT NOT NULL DEFAULT 'half_yearly'"},
		// Homework sent before subjects were recorded keeps an empty subject;
		// the page simply shows no subject for those assignments.
		{"homework", "subject_id", "INTEGER REFERENCES subjects(id) ON DELETE SET NULL"},
	}
	for _, want := range wanted {
		exists, err := columnExists(db, want.Table, want.Column)
		if err != nil {
			return err
		}
		if exists {
			continue
		}
		// The table and column names come from the list just above, written in
		// this file, never from a user. Building the statement as text is
		// therefore safe here, unlike with values, which always use ? markers.
		statement := fmt.Sprintf("ALTER TABLE %s ADD COLUMN %s %s", want.Table, want.Column, want.Definition)
		if _, err := db.Exec(statement); err != nil {
			return fmt.Errorf("add column %s.%s: %w", want.Table, want.Column, err)
		}
		// Exams created before this column existed all take the default type,
		// half_yearly. An exam whose name mentions "annual" is almost certainly
		// the annual one, so correct those straight away. This runs only in the
		// moment the column is added, never again, so a teacher's later choice is
		// not overwritten.
		if want.Table == "exams" && want.Column == "exam_type" {
			if _, err := db.Exec(`UPDATE exams SET exam_type = 'annual' WHERE LOWER(name) LIKE '%annual%'`); err != nil {
				return fmt.Errorf("set exam types for existing exams: %w", err)
			}
		}
	}
	return nil
}

// columnExists reports whether a table already has a column of this name.
// PRAGMA table_info lists one row per column of the named table.
func columnExists(db *sql.DB, table, column string) (bool, error) {
	rows, err := db.Query(fmt.Sprintf("PRAGMA table_info(%s)", table))
	if err != nil {
		return false, err
	}
	defer rows.Close()
	for rows.Next() {
		// PRAGMA table_info returns: position, name, type, not-null, default, primary-key.
		var position, notNull, primaryKey int
		var name, columnType string
		var defaultValue any
		if err := rows.Scan(&position, &name, &columnType, &notNull, &defaultValue, &primaryKey); err != nil {
			return false, err
		}
		if strings.EqualFold(name, column) {
			return true, nil
		}
	}
	return false, rows.Err()
}

// seedDemoData fills an empty database with a small sample school: three login
// accounts, two classes, three subjects, six students, attendance, one exam
// with marks, and two notices.
//
// Every insert here is written so that running it again changes nothing. That
// is why "INSERT OR IGNORE" and the ensureX helpers are used: the demo data
// appears once, and real work done during a demonstration is never overwritten.
func seedDemoData(db *sql.DB) error {
	// The three documented demo logins used in the README and the viva.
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

	// The school now runs Class 1 to Class 5. An older demo database has
	// "Class 8" and "Class 9" instead, so rename those rows first. Renaming the
	// row itself keeps every student, exam, mark and attendance record linked
	// to it, which moving students between classes would not.
	year := time.Now().Year()
	for _, rename := range [][2]string{{"Class 8", "Class 4"}, {"Class 9", "Class 5"}} {
		if _, err := db.Exec(`
			UPDATE classes SET name = ?
			WHERE name = ? AND section = 'A' AND academic_year = ?
			  AND NOT EXISTS (SELECT 1 FROM classes WHERE name = ? AND section = 'A' AND academic_year = ?)
		`, rename[1], rename[0], year, rename[1], year); err != nil {
			return fmt.Errorf("rename demo class: %w", err)
		}
	}

	// Make sure all five classes exist and remember their ids by name.
	classIDs := make(map[string]int64)
	for _, name := range []string{"Class 1", "Class 2", "Class 3", "Class 4", "Class 5"} {
		id, err := ensureClass(db, name, "A", year)
		if err != nil {
			return err
		}
		classIDs[name] = id
	}
	class4ID, class5ID := classIDs["Class 4"], classIDs["Class 5"]

	subjectIDs := make(map[string]int64)
	for _, subject := range []struct{ Code, Name string }{
		{"MATH", "Mathematics"}, {"ENG", "English"}, {"SCI", "Science"}, {"BAN", "Bangla"},
	} {
		id, err := ensureSubject(db, subject.Code, subject.Name)
		if err != nil {
			return err
		}
		subjectIDs[subject.Name] = id
	}

	// Six sample students. Only the first one has a login account attached; the
	// rest show that a student record can exist without a login.
	// Older demo databases used codes like STU-001. Rename them to the
	// STD-00001 format first, so the inserts below recognise the same people
	// and do not add them a second time.
	for _, rename := range [][2]string{
		{"STU-001", "STD-00001"}, {"STU-002", "STD-00002"}, {"STU-003", "STD-00003"},
		{"STU-004", "STD-00004"}, {"STU-005", "STD-00005"}, {"STU-006", "STD-00006"},
	} {
		if _, err := db.Exec(`UPDATE students SET student_code = ? WHERE student_code = ?`, rename[1], rename[0]); err != nil {
			return fmt.Errorf("rename demo student code: %w", err)
		}
	}

	students := []struct {
		Code, Name            string
		Roll                  int
		ClassID               int64
		UserID                any
		Father, Mother, Phone string
		DateOfBirth           string
	}{
		{"STD-00001", "Nusrat Jahan", 1, class4ID, studentUserID, "Kamal Jahan", "Rahima Begum", "01711000001", "2016-04-12"},
		{"STD-00002", "Arif Hasan", 2, class4ID, nil, "Mizanur Hasan", "Shirin Akter", "01711000002", "2016-02-05"},
		{"STD-00003", "Samia Rahman", 3, class4ID, nil, "Habibur Rahman", "Nasrin Sultana", "01711000003", "2016-07-21"},
		{"STD-00004", "Rafi Ahmed", 4, class4ID, nil, "Jamal Ahmed", "Ruma Khatun", "01711000004", "2016-11-30"},
		{"STD-00005", "Tanvir Islam", 1, class5ID, nil, "Saiful Islam", "Parvin Akter", "01711000005", "2015-03-17"},
		{"STD-00006", "Mitu Akter", 2, class5ID, nil, "Delwar Hossain", "Salma Begum", "01711000006", "2015-09-08"},
	}
	for _, student := range students {
		// INSERT OR IGNORE: if the student_code already exists, do nothing
		// instead of reporting an error.
		if _, err := db.Exec(`
			INSERT OR IGNORE INTO students (student_code, full_name, roll_number, class_id, user_id,
			                                father_name, mother_name, guardian_phone, date_of_birth)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)
		`, student.Code, student.Name, student.Roll, student.ClassID, student.UserID,
			student.Father, student.Mother, student.Phone, student.DateOfBirth); err != nil {
			return fmt.Errorf("seed student %s: %w", student.Code, err)
		}
		// A database made before these columns existed has the student but no
		// guardian details, so fill in only the blanks.
		if _, err := db.Exec(`
			UPDATE students
			SET father_name = COALESCE(father_name, ?), mother_name = COALESCE(mother_name, ?),
			    guardian_phone = COALESCE(guardian_phone, ?), date_of_birth = COALESCE(date_of_birth, ?)
			WHERE student_code = ?
		`, student.Father, student.Mother, student.Phone, student.DateOfBirth, student.Code); err != nil {
			return fmt.Errorf("fill guardian details for %s: %w", student.Code, err)
		}
	}
	// Primary-school pupils need primary-school birth dates. Older demo
	// databases were seeded with dates for Class 8 and 9, so correct them, but
	// only where the date is still the original seeded one.
	for _, fix := range [][3]string{
		{"STD-00001", "2011-04-12", "2016-04-12"}, {"STD-00002", "2011-02-05", "2016-02-05"},
		{"STD-00003", "2011-07-21", "2016-07-21"}, {"STD-00004", "2011-11-30", "2016-11-30"},
		{"STD-00005", "2010-03-17", "2015-03-17"}, {"STD-00006", "2010-09-08", "2015-09-08"},
	} {
		if _, err := db.Exec(`UPDATE students SET date_of_birth = ? WHERE student_code = ? AND date_of_birth = ?`,
			fix[2], fix[0], fix[1]); err != nil {
			return fmt.Errorf("correct demo birth date: %w", err)
		}
	}

	// If the sample student existed before the demo account was created, link it.
	if _, err := db.Exec(`UPDATE students SET user_id = ? WHERE student_code = 'STD-00001' AND user_id IS NULL`, studentUserID); err != nil {
		return err
	}

	// Seed a 25-day attendance history once for the demo student. 17/25 days
	// attended gives a stable 68% example for the support indicator. On future
	// launches, preserve real edits rather than creating a new synthetic day.
	var demoStudentID int64
	if err := db.QueryRow(`SELECT id FROM students WHERE student_code = 'STD-00001'`).Scan(&demoStudentID); err != nil {
		return err
	}
	today := time.Now()
	var demoAttendanceCount int
	if err := db.QueryRow(`SELECT COUNT(*) FROM attendance WHERE student_id = ?`, demoStudentID).Scan(&demoAttendanceCount); err != nil {
		return err
	}
	// Only seed when this student has no attendance at all, so a teacher's real
	// edits during a demonstration survive a restart.
	if demoAttendanceCount == 0 {
		for day := 0; day < 25; day++ {
			// Walk backwards from today: day 0 is today, day 1 is yesterday, etc.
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
	for _, code := range []string{"STD-00002", "STD-00003", "STD-00004", "STD-00005", "STD-00006"} {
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
			// One "late" record so the UI can demonstrate all three statuses.
			if code == "STD-00004" && day == 2 {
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

	// An older demo database has one exam called "First Term Assessment".
	// Rename it so the two exam types the Result page offers are both present.
	if _, err := db.Exec(`UPDATE exams SET name = 'Half Yearly Examination', exam_type = 'half_yearly' WHERE name = 'First Term Assessment'`); err != nil {
		return fmt.Errorf("rename demo exam: %w", err)
	}

	// The Result page lets a student pick Half Yearly or Annual, so the demo
	// needs one exam of each type. ensureExam finds an exam before creating it,
	// which stops a new one appearing on every restart.
	halfYearlyID, err := ensureExam(db, "Half Yearly Examination", "half_yearly", class4ID,
		today.AddDate(0, 0, -60).Format("2006-01-02"), teacherID)
	if err != nil {
		return err
	}
	annualID, err := ensureExam(db, "Annual Examination", "annual", class4ID,
		today.AddDate(0, 0, -5).Format("2006-01-02"), teacherID)
	if err != nil {
		return err
	}

	// Marks for four students across the three subjects, all out of 100.
	// STD-00001's low marks (35, 38, 32, 36) are deliberate: together with her 68%
	// attendance they make the Student Support Indicator show both reasons.
	// The marks are also spread out enough for class positions to be obvious.
	demoMarks := map[string][]float64{
		"STD-00001": {35, 38, 32, 36},
		"STD-00002": {81, 74, 78, 80},
		"STD-00003": {95, 88, 91, 93},
		"STD-00004": {55, 62, 58, 60},
	}
	// Slightly different marks for the annual exam, so switching between the
	// two exam types on the Result page visibly changes the table.
	annualMarks := map[string][]float64{
		"STD-00001": {41, 45, 39, 42},
		"STD-00002": {84, 79, 83, 85},
		"STD-00003": {92, 90, 94, 95},
		"STD-00004": {61, 66, 64, 63},
	}
	// A map has no reliable order, so the subject names are listed separately to
	// guarantee mark[0] always belongs to Mathematics, mark[1] to English, etc.
	// The four numbers in each list above are, in order, these subjects.
	orderedSubjects := []string{"Mathematics", "English", "Science", "Bangla"}
	// Write both sets of marks: the half yearly exam and the annual one.
	for _, sheet := range []struct {
		ExamID int64
		Marks  map[string][]float64
	}{
		{halfYearlyID, demoMarks},
		{annualID, annualMarks},
	} {
		for code, marks := range sheet.Marks {
			var studentID int64
			if err := db.QueryRow(`SELECT id FROM students WHERE student_code = ?`, code).Scan(&studentID); err != nil {
				return err
			}
			for index, subjectName := range orderedSubjects {
				if _, err := db.Exec(`
					INSERT OR IGNORE INTO marks (student_id, subject_id, exam_id, obtained_marks, full_marks, entered_by)
					VALUES (?, ?, ?, ?, 100, ?)
				`, studentID, subjectIDs[subjectName], sheet.ExamID, marks[index], teacherID); err != nil {
					return fmt.Errorf("seed marks: %w", err)
				}
			}
		}
	}

	// One homework message so the student's H.W page is not empty.
	if _, err := db.Exec(`
		INSERT INTO homework (class_id, subject_id, title, body, created_by)
		SELECT ?, ?, ?, ?, ? WHERE NOT EXISTS (SELECT 1 FROM homework WHERE title = ? AND class_id = ?)
	`, class4ID, subjectIDs["Mathematics"], "Mathematics exercise 4.2", "Complete questions 1 to 10 from exercise 4.2 and bring your notebook to the next class.",
		teacherID, "Mathematics exercise 4.2", class4ID); err != nil {
		return fmt.Errorf("seed homework: %w", err)
	}
	// A database seeded before homework had a subject already holds this
	// assignment without one. Fill it in once; a subject set later is kept.
	if _, err := db.Exec(`UPDATE homework SET subject_id = ? WHERE title = ? AND class_id = ? AND subject_id IS NULL`,
		subjectIDs["Mathematics"], "Mathematics exercise 4.2", class4ID); err != nil {
		return fmt.Errorf("set subject on seed homework: %w", err)
	}

	// Mark the first few months of this year paid for the demo student, so the
	// fee page shows both states instead of a column of identical rows.
	var feeStudentID int64
	if err := db.QueryRow(`SELECT id FROM students WHERE student_code = 'STD-00001'`).Scan(&feeStudentID); err != nil {
		return err
	}
	for month := 1; month <= 6; month++ {
		if _, err := db.Exec(`
			INSERT OR IGNORE INTO fee_status (student_id, fee_year, fee_month, status, updated_by)
			VALUES (?, ?, ?, 'paid', ?)
		`, feeStudentID, today.Year(), month, adminID); err != nil {
			return fmt.Errorf("seed fee status: %w", err)
		}
	}

	// "INSERT ... SELECT ... WHERE NOT EXISTS" inserts the notice only if no
	// notice with that title is already stored.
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

// ensureUser returns the id of a demo login, creating it if it does not exist.
//
// bcrypt is a deliberately slow, salted hashing algorithm. Passwords are never
// stored in readable form, and a hash cannot be reversed back into a password.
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
	// Any error other than "no such row" is a real problem worth reporting.
	if err != sql.ErrNoRows {
		return 0, err
	}

	// The account does not exist yet, so hash the password and create it.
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

// ensureExam returns the id of a demo exam, creating it only when an exam with
// the same name and class is not already there. That keeps restarts from
// stacking up duplicate exams.
func ensureExam(db *sql.DB, name, examType string, classID int64, examDate string, createdBy int64) (int64, error) {
	var id int64
	err := db.QueryRow(`SELECT id FROM exams WHERE name = ? AND class_id = ? ORDER BY id LIMIT 1`, name, classID).Scan(&id)
	if err == nil {
		// Make sure an exam created before exam_type existed gets the right type.
		if _, updateErr := db.Exec(`UPDATE exams SET exam_type = ? WHERE id = ?`, examType, id); updateErr != nil {
			return 0, updateErr
		}
		return id, nil
	}
	if err != sql.ErrNoRows {
		return 0, err
	}
	result, err := db.Exec(`INSERT INTO exams (name, class_id, exam_type, exam_date, created_by) VALUES (?, ?, ?, ?, ?)`,
		name, classID, examType, examDate, createdBy)
	if err != nil {
		return 0, fmt.Errorf("seed exam %s: %w", name, err)
	}
	return result.LastInsertId()
}

// ensureClass creates the class if needed and returns its id either way.
func ensureClass(db *sql.DB, name, section string, year int) (int64, error) {
	if _, err := db.Exec(`INSERT OR IGNORE INTO classes (name, section, academic_year) VALUES (?, ?, ?)`, name, section, year); err != nil {
		return 0, err
	}
	var id int64
	err := db.QueryRow(`SELECT id FROM classes WHERE name = ? AND section = ? AND academic_year = ?`, name, section, year).Scan(&id)
	return id, err
}

// ensureSubject creates the subject if needed and returns its id either way.
func ensureSubject(db *sql.DB, code, name string) (int64, error) {
	if _, err := db.Exec(`INSERT OR IGNORE INTO subjects (code, name) VALUES (?, ?)`, code, name); err != nil {
		return 0, err
	}
	var id int64
	err := db.QueryRow(`SELECT id FROM subjects WHERE code = ?`, code).Scan(&id)
	return id, err
}
