package app

import (
	"crypto/rand"
	"database/sql"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"

	"golang.org/x/crypto/bcrypt"
)

const sessionCookie = "shikkhasetu_session"

type User struct {
	ID        int64  `json:"id"`
	Username  string `json:"username"`
	FullName  string `json:"full_name"`
	Role      string `json:"role"`
	StudentID *int64 `json:"student_id,omitempty"`
}

type sessionRecord struct {
	User      User
	ExpiresAt time.Time
}

type App struct {
	db       *sql.DB
	mu       sync.RWMutex
	sessions map[string]sessionRecord
}

func New(db *sql.DB) *App {
	return &App{db: db, sessions: make(map[string]sessionRecord)}
}

// Handler registers all API routes and serves the static frontend from ./web.
func (a *App) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/health", a.health)
	mux.HandleFunc("POST /api/login", a.login)
	mux.HandleFunc("POST /api/logout", a.logout)
	mux.HandleFunc("GET /api/me", a.me)
	mux.HandleFunc("GET /api/dashboard", a.dashboard)
	mux.HandleFunc("GET /api/classes", a.listClasses)
	mux.HandleFunc("POST /api/classes", a.createClass)
	mux.HandleFunc("GET /api/subjects", a.listSubjects)
	mux.HandleFunc("POST /api/subjects", a.createSubject)
	mux.HandleFunc("GET /api/students", a.listStudents)
	mux.HandleFunc("POST /api/students", a.createStudent)
	mux.HandleFunc("PUT /api/students/{id}", a.updateStudent)
	mux.HandleFunc("DELETE /api/students/{id}", a.deleteStudent)
	mux.HandleFunc("GET /api/attendance", a.getAttendance)
	mux.HandleFunc("POST /api/attendance/bulk", a.saveAttendance)
	mux.HandleFunc("GET /api/exams", a.listExams)
	mux.HandleFunc("POST /api/exams", a.createExam)
	mux.HandleFunc("GET /api/marks", a.getMarks)
	mux.HandleFunc("POST /api/marks/bulk", a.saveMarks)
	mux.HandleFunc("GET /api/results", a.getResults)
	mux.HandleFunc("GET /api/student-progress", a.getStudentProgress)
	mux.HandleFunc("GET /api/notices", a.listNotices)
	mux.HandleFunc("POST /api/notices", a.createNotice)
	mux.Handle("/", http.FileServer(http.Dir("web")))
	return securityHeaders(mux)
}

func securityHeaders(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("Referrer-Policy", "same-origin")
		w.Header().Set("X-Frame-Options", "DENY")
		next.ServeHTTP(w, r)
	})
}

func (a *App) health(w http.ResponseWriter, r *http.Request) {
	if err := a.db.Ping(); err != nil {
		writeError(w, http.StatusServiceUnavailable, "database_unavailable", "Database is unavailable.")
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{
		"status":  "ok",
		"message": "ShikkhaSetu Go backend and SQLite are running",
	})
}

func (a *App) login(w http.ResponseWriter, r *http.Request) {
	var input struct {
		Username string `json:"username"`
		Password string `json:"password"`
	}
	if err := decodeJSON(w, r, &input); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_json", err.Error())
		return
	}
	input.Username = strings.TrimSpace(input.Username)
	if input.Username == "" || input.Password == "" {
		writeError(w, http.StatusBadRequest, "missing_credentials", "Enter both username and password.")
		return
	}

	var user User
	var passwordHash string
	var studentID sql.NullInt64
	err := a.db.QueryRow(`
		SELECT u.id, u.username, u.full_name, u.role, u.password_hash, s.id
		FROM users u
		LEFT JOIN students s ON s.user_id = u.id
		WHERE u.username = ?
	`, input.Username).Scan(&user.ID, &user.Username, &user.FullName, &user.Role, &passwordHash, &studentID)
	if err != nil || bcrypt.CompareHashAndPassword([]byte(passwordHash), []byte(input.Password)) != nil {
		writeError(w, http.StatusUnauthorized, "invalid_credentials", "Username or password is incorrect.")
		return
	}
	if studentID.Valid {
		user.StudentID = &studentID.Int64
	}

	tokenBytes := make([]byte, 32)
	if _, err := rand.Read(tokenBytes); err != nil {
		log.Printf("create session token: %v", err)
		writeError(w, http.StatusInternalServerError, "session_error", "Could not create a session.")
		return
	}
	token := base64.RawURLEncoding.EncodeToString(tokenBytes)
	expiresAt := time.Now().Add(8 * time.Hour)
	a.mu.Lock()
	a.sessions[token] = sessionRecord{User: user, ExpiresAt: expiresAt}
	a.mu.Unlock()

	http.SetCookie(w, &http.Cookie{
		Name: sessionCookie, Value: token, Path: "/", HttpOnly: true,
		Secure: false, SameSite: http.SameSiteLaxMode,
		Expires: expiresAt, MaxAge: 8 * 60 * 60,
	})
	writeJSON(w, http.StatusOK, map[string]any{"user": user})
}

func (a *App) logout(w http.ResponseWriter, r *http.Request) {
	if cookie, err := r.Cookie(sessionCookie); err == nil {
		a.mu.Lock()
		delete(a.sessions, cookie.Value)
		a.mu.Unlock()
	}
	http.SetCookie(w, &http.Cookie{
		Name: sessionCookie, Value: "", Path: "/", HttpOnly: true,
		Secure: false, SameSite: http.SameSiteLaxMode,
		Expires: time.Unix(0, 0), MaxAge: -1,
	})
	writeJSON(w, http.StatusOK, map[string]string{"message": "Logged out."})
}

func (a *App) me(w http.ResponseWriter, r *http.Request) {
	user, ok := a.currentUser(r)
	if !ok {
		writeError(w, http.StatusUnauthorized, "unauthorized", "Please sign in.")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"user": user})
}

func (a *App) currentUser(r *http.Request) (User, bool) {
	cookie, err := r.Cookie(sessionCookie)
	if err != nil || cookie.Value == "" {
		return User{}, false
	}
	a.mu.RLock()
	session, ok := a.sessions[cookie.Value]
	a.mu.RUnlock()
	if !ok {
		return User{}, false
	}
	if time.Now().After(session.ExpiresAt) {
		a.mu.Lock()
		delete(a.sessions, cookie.Value)
		a.mu.Unlock()
		return User{}, false
	}
	return session.User, true
}

func (a *App) requireUser(w http.ResponseWriter, r *http.Request, roles ...string) (User, bool) {
	user, ok := a.currentUser(r)
	if !ok {
		writeError(w, http.StatusUnauthorized, "unauthorized", "Please sign in to continue.")
		return User{}, false
	}
	if len(roles) > 0 {
		allowed := false
		for _, role := range roles {
			if user.Role == role {
				allowed = true
				break
			}
		}
		if !allowed {
			writeError(w, http.StatusForbidden, "forbidden", "Your account does not have permission to do this.")
			return User{}, false
		}
	}
	return user, true
}

func decodeJSON(w http.ResponseWriter, r *http.Request, target any) error {
	r.Body = http.MaxBytesReader(w, r.Body, 1<<20)
	decoder := json.NewDecoder(r.Body)
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(target); err != nil {
		return fmt.Errorf("invalid request body: %w", err)
	}
	return nil
}

func writeJSON(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	if err := json.NewEncoder(w).Encode(value); err != nil {
		log.Printf("write JSON response: %v", err)
	}
}

func writeError(w http.ResponseWriter, status int, code, message string) {
	writeJSON(w, status, map[string]string{"error": code, "message": message})
}

func parseID(raw string) (int64, error) {
	id, err := strconv.ParseInt(raw, 10, 64)
	if err != nil || id <= 0 {
		return 0, errors.New("ID must be a positive integer")
	}
	return id, nil
}

func parseDate(value string) (string, error) {
	parsed, err := time.Parse("2006-01-02", value)
	if err != nil {
		return "", errors.New("date must use YYYY-MM-DD format")
	}
	return parsed.Format("2006-01-02"), nil
}

func isUniqueError(err error) bool {
	if err == nil {
		return false
	}
	message := strings.ToLower(err.Error())
	return strings.Contains(message, "unique constraint") || strings.Contains(message, "constraint failed")
}
