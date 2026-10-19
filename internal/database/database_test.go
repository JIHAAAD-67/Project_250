package database

import (
	"database/sql"
	"path/filepath"
	"testing"

	"golang.org/x/crypto/bcrypt"
)

func TestOpenCreatesAndPreservesDemoData(t *testing.T) {
	path := filepath.Join(t.TempDir(), "data", "school.db")

	db, err := Open(path)
	if err != nil {
		t.Fatalf("first open: %v", err)
	}
	assertCount(t, db, `SELECT COUNT(*) FROM students`, 6)
	assertCount(t, db, `SELECT COUNT(*) FROM exams WHERE exam_type = 'half_yearly'`, 1)
	assertCount(t, db, `SELECT COUNT(*) FROM exams WHERE exam_type = 'annual'`, 1)
	assertCount(t, db, `SELECT COUNT(*) FROM attendance a JOIN students s ON s.id = a.student_id WHERE s.student_code = 'STD-00001'`, 25)
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}

	db, err = Open(path)
	if err != nil {
		t.Fatalf("second open: %v", err)
	}
	defer db.Close()
	assertCount(t, db, `SELECT COUNT(*) FROM students`, 6)
	assertCount(t, db, `SELECT COUNT(*) FROM exams WHERE exam_type = 'half_yearly'`, 1)
	assertCount(t, db, `SELECT COUNT(*) FROM exams WHERE exam_type = 'annual'`, 1)
	assertCount(t, db, `SELECT COUNT(*) FROM attendance a JOIN students s ON s.id = a.student_id WHERE s.student_code = 'STD-00001'`, 25)
}

func assertCount(t *testing.T, db interface{ QueryRow(string, ...any) *sql.Row }, query string, want int) {
	t.Helper()
	var got int
	if err := db.QueryRow(query).Scan(&got); err != nil {
		t.Fatalf("query %q: %v", query, err)
	}
	if got != want {
		t.Fatalf("query %q count = %d, want %d", query, got, want)
	}
}

func TestOpenRepairsStaleDemoPasswordHash(t *testing.T) {
	path := filepath.Join(t.TempDir(), "data", "school.db")
	db, err := Open(path)
	if err != nil {
		t.Fatalf("first open: %v", err)
	}
	if _, err := db.Exec(`UPDATE users SET password_hash = 'stale-hash' WHERE username = 'admin'`); err != nil {
		t.Fatalf("set stale hash: %v", err)
	}
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}

	db, err = Open(path)
	if err != nil {
		t.Fatalf("reopen: %v", err)
	}
	defer db.Close()

	var hash string
	if err := db.QueryRow(`SELECT password_hash FROM users WHERE username = 'admin'`).Scan(&hash); err != nil {
		t.Fatal(err)
	}
	if err := bcrypt.CompareHashAndPassword([]byte(hash), []byte("Admin123!")); err != nil {
		t.Fatalf("demo admin password was not repaired: %v", err)
	}
}
