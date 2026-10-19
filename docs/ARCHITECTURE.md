# Architecture and Design

## 1. High-level architecture

```mermaid
flowchart TD
    U[Admin / Teacher / Student] --> B[Browser: HTML, CSS, JavaScript]
    B -->|HTTP + JSON| H[Go HTTP handlers]
    H --> A[Session and role checks]
    A --> V[Input validation and business rules]
    V --> R[Parameterized SQL operations]
    R --> D[(SQLite database)]
    D --> R
    R --> H
    H --> B
```

The browser renders pages and collects user input. The Go server receives API requests, authenticates the session, checks permissions, validates data, performs SQL operations, and returns JSON. SQLite keeps records when the server restarts.

## 2. Why these technologies?

- **Go:** the course requires Go for the backend. Go's `net/http` package provides an HTTP server and route handlers without a large framework.
- **HTML/CSS/JavaScript:** these are widely understood browser technologies. Avoiding a frontend framework keeps the initial codebase small.
- **SQLite:** a relational database with no separate server process is suitable for a local student project. Foreign keys and constraints help protect data integrity.
- **bcrypt:** passwords are stored as adaptive hashes rather than readable text.

## 3. Request lifecycle

Example: marking attendance.

1. A teacher chooses a class and date in the browser.
2. `web/js/app.js` sends a JSON request to `POST /api/attendance/bulk`.
3. The Go handler checks that the request is authenticated and the role is `admin` or `teacher`.
4. Go validates the date, student IDs, and allowed statuses.
5. A transaction inserts or updates each record. The unique key `(student_id, attendance_date)` ensures one status per student per date.
6. Go commits the transaction and returns JSON. The browser displays a confirmation and reloads the table.

## 4. Package responsibilities

| File or folder | Responsibility |
|---|---|
| `cmd/server/main.go` | Parses optional flags, opens SQLite, builds the app, starts HTTP server. |
| `internal/database/database.go` | Creates schema and indexes; inserts idempotent sample data. |
| `internal/app/app.go` | Registers routes, stores sessions, checks roles, handles JSON helpers and login/logout. |
| `internal/app/masterdata.go` | Classes, subjects, and student profile handlers. |
| `internal/app/academics.go` | Attendance, exams, marks, and results handlers. |
| `internal/app/reports.go` | Dashboard metrics and notices. |
| `internal/app/studentportal.go` | The student Result page (class highest and position), homework, and monthly fees. |
| `internal/progress/progress.go` | Pure calculation logic for the attendance percentage and average marks. |
| `web/index.html` | Login screen and basic application shell. |
| `web/css/style.css` | Presentation, layouts, and responsive behavior. |
| `web/js/app.js` | Calls the API and draws the pages. |

## 5. Object-oriented design in Go

Go is not class-based in the same way as Java. This project uses Go's idioms: `App` is a struct that holds dependencies (`*sql.DB` and session state), and handler methods such as `(*App).createStudent` operate on that application state. The progress summary is a data structure with a separate calculation function. This keeps data, state, and behavior organized without simulating Java-style inheritance.

## 6. Authentication and authorization

- Passwords are checked using bcrypt.
- Successful login creates a random 256-bit opaque token. The token is stored server-side as a row in the `sessions` table and sent as an HTTP-only, SameSite=Strict cookie.
- API handlers obtain the current user from that session and check the allowed roles.
- A student lookup is restricted to the student ID linked to the logged-in account.
- The frontend hides navigation items that are not relevant to a role, but that is only a usability feature; backend role checks remain the security boundary.

Sessions are stored in the database, sign-in attempts are rate limited, and the cookie is HttpOnly with SameSite=Strict, which is what defends the API against cross-site request forgery. The cookie's Secure flag is off by default because the demo runs over plain HTTP on localhost; the `-secure` flag turns it on. A public deployment still requires HTTPS itself, password reset and account administration, assigned-class access control, auditability, and backups.

## 7. Important design decisions

- **One API and one origin:** Go serves the frontend from `web/` and exposes `/api/...`, avoiding local CORS setup.
- **SQL constraints plus handler validation:** the handler provides understandable error messages; database constraints protect integrity if a request path fails to check a rule.
- **Transactions for related writes:** student profile/account creation and multi-record attendance/marks are all-or-nothing operations.
- **Computed progress instead of saved warnings:** the indicator is recalculated from current attendance and marks so it does not become stale.
- **No AI model:** the support rule is deterministic, explainable, and easy to defend in a viva.
