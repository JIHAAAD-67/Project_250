// Package app contains the web layer: the list of URL routes, the login and
// session system, the permission checks, and small shared helpers.
//
// The handlers themselves are split across four files so each one stays short:
//
//	app.go         - routes, login/logout/session, shared helpers (this file)
//	masterdata.go  - students, classes, subjects
//	academics.go   - attendance, exams, marks, results
//	reports.go     - dashboard, student progress, notices
//
// Almost every handler in this package follows the same five steps, which is
// the single most useful thing to say when explaining the code:
//
//  1. check who is signed in and whether their role is allowed
//  2. read the incoming JSON or query parameters
//  3. validate the values
//  4. talk to the database
//  5. write a JSON reply with a suitable HTTP status code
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

const (
	// The name of the browser cookie that carries the session token.
	sessionCookie = "shikkhasetu_session"
	// How long a session stays valid after signing in.
	sessionLifetime = 8 * time.Hour

	// Sign-in attempt limits. After maxLoginFailures wrong passwords for the
	// same username within loginFailureWindow, that username is refused for
	// loginLockout. This slows password guessing to a crawl without needing
	// any extra software.
	maxLoginFailures   = 5
	loginFailureWindow = 15 * time.Minute
	loginLockout       = 15 * time.Minute
)

// User describes the signed-in person. This is what gets sent to the browser,
// so note what is NOT here: the password hash never leaves the server.
type User struct {
	ID       int64  `json:"id"`
	Username string `json:"username"`
	FullName string `json:"full_name"`
	Role     string `json:"role"` // "admin", "teacher" or "student"
	// StudentID is set only for student accounts that are linked to a student
	// record. It is a pointer so it can be nil, and "omitempty" then leaves it
	// out of the JSON entirely. Handlers use it to show a student only their
	// own data.
	StudentID *int64 `json:"student_id,omitempty"`
}

// loginAttempts counts recent failed sign-ins for one username so that
// repeated password guessing can be locked out.
type loginAttempts struct {
	failures    int
	firstFailed time.Time
	lockedUntil time.Time
}

// App holds everything the handlers need. Passing one App around instead of
// using global variables keeps the dependencies visible and the tests easy.
type App struct {
	db *sql.DB
	// secureCookies marks the session cookie "Secure" so that browsers send it
	// only over HTTPS. Switched on with the -secure flag (see cmd/server).
	secureCookies bool
	// mu is a lock protecting the attempts map below. The web server handles
	// requests in parallel, so two sign-ins could touch the map at the same
	// moment, and without a lock that would corrupt it.
	mu sync.Mutex
	// attempts counts failed sign-ins per username. Only this small counter is
	// kept in memory. The sessions themselves live in the database, which is
	// why signing in now survives a server restart.
	attempts map[string]*loginAttempts
}

// New builds the application. Sessions are read from and written to the
// database, so nothing is lost when the server restarts.
func New(db *sql.DB) *App {
	return &App{db: db, attempts: make(map[string]*loginAttempts)}
}

// SetSecureCookies turns on the Secure cookie flag, for use behind HTTPS.
func (a *App) SetSecureCookies(secure bool) {
	a.secureCookies = secure
}

// Handler registers all API routes and serves the static frontend from ./web.
//
// Each line reads as "METHOD path -> the Go function that answers it". Go 1.22
// and later understand the method and the {id} placeholder directly, so no
// third-party router library is needed.
func (a *App) Handler() http.Handler {
	mux := http.NewServeMux()
	// Health and session routes.
	mux.HandleFunc("GET /api/health", a.health)
	mux.HandleFunc("POST /api/login", a.login)
	mux.HandleFunc("POST /api/logout", a.logout)
	mux.HandleFunc("GET /api/me", a.me)
	mux.HandleFunc("GET /api/dashboard", a.dashboard)
	// Classes and subjects (set up by the admin).
	mux.HandleFunc("GET /api/classes", a.listClasses)
	mux.HandleFunc("POST /api/classes", a.createClass)
	mux.HandleFunc("GET /api/subjects", a.listSubjects)
	mux.HandleFunc("POST /api/subjects", a.createSubject)
	// Students. The same /api/students/{id} path does different things
	// depending on the HTTP method: PUT edits, DELETE removes.
	mux.HandleFunc("GET /api/students", a.listStudents)
	mux.HandleFunc("POST /api/students", a.createStudent)
	mux.HandleFunc("PUT /api/students/{id}", a.updateStudent)
	mux.HandleFunc("DELETE /api/students/{id}", a.deleteStudent)
	// A forgotten password is the one account problem a pupil cannot solve
	// alone, so the admin gets a route that resets it without deleting them.
	mux.HandleFunc("PUT /api/students/{id}/password", a.resetStudentPassword)
	// The teacher directory: the admin registers teachers with login
	// credentials, resets a forgotten password, or removes an account.
	mux.HandleFunc("GET /api/teachers", a.listTeachers)
	mux.HandleFunc("POST /api/teachers", a.createTeacher)
	mux.HandleFunc("PUT /api/teachers/{id}/password", a.resetTeacherPassword)
	mux.HandleFunc("DELETE /api/teachers/{id}", a.deleteTeacher)
	// Attendance, exams and marks.
	mux.HandleFunc("GET /api/attendance", a.getAttendance)
	mux.HandleFunc("POST /api/attendance/bulk", a.saveAttendance)
	// Exams are not created by hand: every class has one Half Yearly and one
	// Annual exam, made automatically the first time marks are saved. The
	// mark sheet is a grid of students by subjects for one class and exam.
	mux.HandleFunc("GET /api/exams", a.listExams)
	mux.HandleFunc("GET /api/marks/sheet", a.getMarkSheet)
	mux.HandleFunc("POST /api/marks/sheet", a.saveMarkSheet)
	mux.HandleFunc("GET /api/results", a.getResults)
	mux.HandleFunc("GET /api/report-card", a.getReportCard)
	// Notices. Only an admin may publish one.
	mux.HandleFunc("GET /api/notices", a.listNotices)
	mux.HandleFunc("POST /api/notices", a.createNotice)
	mux.HandleFunc("DELETE /api/notices/{id}", a.deleteNotice)
	// The student portal: result sheet, homework and monthly fees.
	mux.HandleFunc("GET /api/my-result", a.getMyResult)
	mux.HandleFunc("GET /api/homework", a.listHomework)
	mux.HandleFunc("POST /api/homework", a.createHomework)
	mux.HandleFunc("GET /api/fees", a.getFees)
	mux.HandleFunc("POST /api/fees", a.setFeeStatus)
	// Anything that is not an /api/... route is treated as a file request and
	// served from the web folder: index.html, style.css and app.js.
	mux.Handle("/", revalidateFiles(http.FileServer(http.Dir("web"))))
	// Wrap everything so the security headers are added to every response.
	return securityHeaders(mux)
}

// revalidateFiles makes the browser check with the server before reusing its
// saved copy of index.html, style.css or app.js.
//
// Without it, browsers keep those files for a while on their own guess, so
// after an update a visitor could get the new app.js with the old style.css
// and see unstyled pages. "no-cache" still allows the saved copy: the browser
// asks "has it changed since Last-Modified?" and an unchanged file costs only
// a short 304 reply.
func revalidateFiles(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-cache")
		next.ServeHTTP(w, r)
	})
}

// securityHeaders is middleware: a function that wraps another handler so it
// can act before and after it. Here it adds three headers to every response.
func securityHeaders(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// Stop the browser guessing a file's type (a known attack route).
		w.Header().Set("X-Content-Type-Options", "nosniff")
		// Do not leak our URLs to other websites.
		w.Header().Set("Referrer-Policy", "same-origin")
		// Refuse to be displayed inside another site's frame (clickjacking).
		w.Header().Set("X-Frame-Options", "DENY")
		next.ServeHTTP(w, r) // hand control to the real handler
	})
}

// health reports whether the server and database are working. The little
// "Backend connected" pill in the top corner of the UI calls this.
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

// login checks a username and password and starts a session.
//
// The steps are worth memorising for the viva:
//  1. read the username and password out of the JSON body;
//  2. look the username up in the users table;
//  3. let bcrypt compare the typed password against the stored hash;
//  4. generate a long random token and remember it on the server;
//  5. send that token back as an HttpOnly cookie.
//
// The password is never used as the token, and the token means nothing on its
// own: it is only a key into the server's session list.
func (a *App) login(w http.ResponseWriter, r *http.Request) {
	// An anonymous struct describes exactly the shape of JSON we expect.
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

	// Stop here if this username is temporarily locked after too many wrong
	// passwords. 429 is the status code for "too many requests".
	if minutes, locked := a.loginLocked(input.Username); locked {
		writeError(w, http.StatusTooManyRequests, "too_many_attempts",
			fmt.Sprintf("Too many failed sign-in attempts. Please try again in %d minute(s).", minutes))
		return
	}

	var user User
	var passwordHash string
	// sql.NullInt64 can hold "a number" or "nothing", which is how a database
	// NULL is represented in Go. A student without a linked record gives NULL.
	var studentID sql.NullInt64
	// LEFT JOIN keeps the user row even when no matching student row exists.
	// The ? is a placeholder: the database receives the value separately from
	// the query text, which is what prevents SQL injection.
	err := a.db.QueryRow(`
		SELECT u.id, u.username, u.full_name, u.role, u.password_hash, s.id
		FROM users u
		LEFT JOIN students s ON s.user_id = u.id
		WHERE u.username = ?
	`, input.Username).Scan(&user.ID, &user.Username, &user.FullName, &user.Role, &passwordHash, &studentID)
	// Both failures give the SAME message on purpose. Saying "no such user"
	// would tell an attacker which usernames exist.
	if err != nil || bcrypt.CompareHashAndPassword([]byte(passwordHash), []byte(input.Password)) != nil {
		// Count the failure so repeated guessing eventually locks this username.
		a.recordLoginFailure(input.Username)
		writeError(w, http.StatusUnauthorized, "invalid_credentials", "Username or password is incorrect.")
		return
	}
	if studentID.Valid { // Valid is true when the column was not NULL
		user.StudentID = &studentID.Int64
	}

	// 32 random bytes from crypto/rand, the cryptographically secure generator.
	// A guessable token would let someone impersonate another user.
	tokenBytes := make([]byte, 32)
	if _, err := rand.Read(tokenBytes); err != nil {
		log.Printf("create session token: %v", err)
		writeError(w, http.StatusInternalServerError, "session_error", "Could not create a session.")
		return
	}
	// Convert the raw bytes into text that is safe to put in a cookie.
	token := base64.RawURLEncoding.EncodeToString(tokenBytes)
	expiresAt := time.Now().Add(sessionLifetime)
	// Save the session as a row so it survives a restart of the server.
	// Times are stored in UTC so that the stored text sorts correctly.
	if _, err := a.db.Exec(`INSERT INTO sessions (token, user_id, expires_at) VALUES (?, ?, ?)`,
		token, user.ID, expiresAt.UTC().Format(time.RFC3339)); err != nil {
		log.Printf("store session: %v", err)
		writeError(w, http.StatusInternalServerError, "session_error", "Could not create a session.")
		return
	}
	// The password was correct, so forget any earlier failed attempts.
	a.clearLoginFailures(input.Username)

	http.SetCookie(w, &http.Cookie{
		Name: sessionCookie, Value: token, Path: "/",
		// HttpOnly hides the cookie from JavaScript, so a cross-site scripting
		// bug cannot steal the session.
		HttpOnly: true,
		// Secure tells the browser to send the cookie only over HTTPS. It stays
		// off for the plain http://localhost demo and is switched on with the
		// -secure flag when the site is served over HTTPS.
		Secure: a.secureCookies,
		// SameSite=Strict stops any other website causing the browser to send
		// this cookie, which is what protects the API against cross-site
		// request forgery (CSRF).
		SameSite: http.SameSiteStrictMode,
		Expires:  expiresAt, MaxAge: int(sessionLifetime / time.Second),
	})
	writeJSON(w, http.StatusOK, map[string]any{"user": user})
}

// logout forgets the session on the server and clears the browser cookie.
// Deleting it server-side matters: a copied cookie becomes useless immediately.
func (a *App) logout(w http.ResponseWriter, r *http.Request) {
	if cookie, err := r.Cookie(sessionCookie); err == nil && cookie.Value != "" {
		// Deleting the row makes the token useless straight away, even if a
		// copy of the cookie still exists somewhere.
		if _, err := a.db.Exec(`DELETE FROM sessions WHERE token = ?`, cookie.Value); err != nil {
			log.Printf("delete session: %v", err)
		}
	}
	// An empty value with a date in the past tells the browser to drop it.
	http.SetCookie(w, &http.Cookie{
		Name: sessionCookie, Value: "", Path: "/", HttpOnly: true,
		Secure: a.secureCookies, SameSite: http.SameSiteStrictMode,
		Expires: time.Unix(0, 0), MaxAge: -1,
	})
	writeJSON(w, http.StatusOK, map[string]string{"message": "Logged out."})
}

// me reports who is signed in. The page calls this when it loads so a user who
// refreshes the browser is not forced to log in again.
func (a *App) me(w http.ResponseWriter, r *http.Request) {
	user, ok := a.currentUser(r)
	if !ok {
		writeError(w, http.StatusUnauthorized, "unauthorized", "Please sign in.")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"user": user})
}

// currentUser turns the cookie on a request back into a User.
//
// It returns (User, false) when there is no cookie, the token is unknown, or
// the session has expired. The second return value is the "ok" flag that Go
// programs conventionally use instead of returning an error for a simple miss.
func (a *App) currentUser(r *http.Request) (User, bool) {
	cookie, err := r.Cookie(sessionCookie)
	if err != nil || cookie.Value == "" {
		return User{}, false
	}
	// One query answers everything: which session this is, who it belongs to,
	// and whether that person is linked to a student record.
	//
	// Because sessions are rows, deleting a user also deletes their sessions
	// (ON DELETE CASCADE in the schema), so a removed account stops working at
	// once instead of lasting until its cookie expires.
	var user User
	var studentID sql.NullInt64
	var expiresText string
	err = a.db.QueryRow(`
		SELECT u.id, u.username, u.full_name, u.role, s.id, sess.expires_at
		FROM sessions sess
		JOIN users u ON u.id = sess.user_id
		LEFT JOIN students s ON s.user_id = u.id
		WHERE sess.token = ?
	`, cookie.Value).Scan(&user.ID, &user.Username, &user.FullName, &user.Role, &studentID, &expiresText)
	if err != nil {
		// No row means the token is unknown, which is simply "not signed in".
		return User{}, false
	}
	expiresAt, err := time.Parse(time.RFC3339, expiresText)
	if err != nil || time.Now().After(expiresAt) {
		// Tidy the expired row away as soon as it is noticed.
		if _, delErr := a.db.Exec(`DELETE FROM sessions WHERE token = ?`, cookie.Value); delErr != nil {
			log.Printf("delete expired session: %v", delErr)
		}
		return User{}, false
	}
	if studentID.Valid {
		user.StudentID = &studentID.Int64
	}
	return user, true
}

// requireUser is the permission gate used at the top of nearly every handler.
//
// Called with no roles it only asks "is anyone signed in?". Called as
// requireUser(w, r, "admin") it also demands that role, and
// requireUser(w, r, "admin", "teacher") accepts either of them.
//
// It writes the error response itself, so a handler only has to check the ok
// flag and return. Two different status codes are used deliberately:
// 401 Unauthorized means "we do not know who you are" and 403 Forbidden means
// "we know who you are, and you are not allowed".
//
// This runs on the SERVER. Hiding a button in the browser is only a
// convenience; this check is the real protection, and it cannot be bypassed by
// editing the page or calling the API directly.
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

// decodeJSON reads the request body into target, with two safety limits.
func decodeJSON(w http.ResponseWriter, r *http.Request, target any) error {
	// Refuse bodies larger than 1 MB (1<<20 bytes) so a huge upload cannot
	// exhaust the server's memory.
	r.Body = http.MaxBytesReader(w, r.Body, 1<<20)
	decoder := json.NewDecoder(r.Body)
	// Reject JSON containing fields we did not ask for. This turns a silent
	// typo such as "usernam" into a clear error instead of an empty value.
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(target); err != nil {
		// %w wraps the original error so the cause is not lost.
		return fmt.Errorf("invalid request body: %w", err)
	}
	return nil
}

// writeJSON sends any Go value to the browser as JSON with the given status.
// Every successful handler ends by calling this.
func writeJSON(w http.ResponseWriter, status int, value any) {
	// The header and status must be set BEFORE the body is written.
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	if err := json.NewEncoder(w).Encode(value); err != nil {
		// The status is already sent, so the only thing left is to log it.
		log.Printf("write JSON response: %v", err)
	}
}

// writeError sends a consistent error shape: a short machine-readable code and
// a sentence written for the person using the site. The JavaScript shows the
// message directly, which is why none of them mention Go or SQL.
func writeError(w http.ResponseWriter, status int, code, message string) {
	writeJSON(w, status, map[string]string{"error": code, "message": message})
}

// parseID converts a piece of text from a URL or query string into a database
// id, rejecting anything that is not a positive whole number.
func parseID(raw string) (int64, error) {
	id, err := strconv.ParseInt(raw, 10, 64)
	if err != nil || id <= 0 {
		return 0, errors.New("ID must be a positive integer")
	}
	return id, nil
}

// parseDate checks that a date looks like 2026-10-19 and returns it in that
// same tidy form, so every date stored in the database has one format.
//
// "2006-01-02" is Go's reference date, not an example value: Go describes date
// layouts by writing out that one specific moment rather than using symbols
// like YYYY-MM-DD.
func parseDate(value string) (string, error) {
	parsed, err := time.Parse("2006-01-02", value)
	if err != nil {
		return "", errors.New("date must use YYYY-MM-DD format")
	}
	return parsed.Format("2006-01-02"), nil
}

// isUniqueError reports whether a database error was caused by breaking a
// UNIQUE rule, for example adding a second student with the same roll number.
// Handlers use it to turn that into a friendly 409 Conflict message rather than
// a generic "server error".
func isUniqueError(err error) bool {
	if err == nil {
		return false
	}
	message := strings.ToLower(err.Error())
	return strings.Contains(message, "unique constraint") || strings.Contains(message, "constraint failed")
}

// ---- Sign-in attempt limiting -------------------------------------------
//
// These three short methods implement the lockout described by the constants
// at the top of this file. The counters are held in memory on purpose: a
// restart clears them, which is acceptable because restarting the server takes
// far longer than the attacker would save.

// loginLocked reports whether a username is currently locked out and, if so,
// roughly how many minutes remain.
func (a *App) loginLocked(username string) (int, bool) {
	key := strings.ToLower(username)
	a.mu.Lock()
	defer a.mu.Unlock()
	record, ok := a.attempts[key]
	if !ok || time.Now().After(record.lockedUntil) {
		return 0, false
	}
	// Round up so the message never says "0 minutes".
	return int(time.Until(record.lockedUntil).Minutes()) + 1, true
}

// recordLoginFailure counts one wrong password, and locks the username once
// maxLoginFailures is reached inside loginFailureWindow.
func (a *App) recordLoginFailure(username string) {
	key := strings.ToLower(username)
	now := time.Now()
	a.mu.Lock()
	defer a.mu.Unlock()
	record, ok := a.attempts[key]
	// Start counting again if this is the first failure, or if the previous
	// window has already passed.
	if !ok || now.Sub(record.firstFailed) > loginFailureWindow {
		a.attempts[key] = &loginAttempts{failures: 1, firstFailed: now}
		return
	}
	record.failures++
	if record.failures >= maxLoginFailures {
		record.lockedUntil = now.Add(loginLockout)
		record.failures = 0
		record.firstFailed = now
	}
}

// clearLoginFailures forgets the failures for a username after a correct
// password, so an ordinary typo never counts against anyone.
func (a *App) clearLoginFailures(username string) {
	a.mu.Lock()
	delete(a.attempts, strings.ToLower(username))
	a.mu.Unlock()
}

// DeleteExpiredSessions removes session rows that have passed their expiry
// time. cmd/server calls it at startup and then once an hour, so the sessions
// table cannot grow forever.
func (a *App) DeleteExpiredSessions() error {
	_, err := a.db.Exec(`DELETE FROM sessions WHERE expires_at < ?`, time.Now().UTC().Format(time.RFC3339))
	return err
}
