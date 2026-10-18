# ShikkhaSetu — School Management System

**Course:** Project Work II  
**Backend:** Go (Golang)  
**Frontend:** HTML, CSS, vanilla JavaScript  
**Database:** SQLite  
**Project type:** Educational web application

ShikkhaSetu is a small school-management web application for coursework. It brings student records, classes, subjects, attendance, exam marks, and school notices into one browser-based system. It also includes a transparent **Student Support Indicator** that shows its reasons when recorded attendance or marks fall below configured thresholds.

The implementation is intentionally readable: Go handlers receive HTTP requests, SQL stores persistent records, and browser JavaScript calls the Go API. The indicator is a rules-based calculation, not an AI model.

## Features

### Admin
- View a school overview and student-support report.
- Create, edit, and delete student profiles.
- Create a student login account at registration time.
- Create classes and subjects.
- Review attendance, exam results, progress summaries, and notices.

### Teacher
- Mark daily attendance as present, absent, or late.
- Create exams and enter/update subject marks.
- Publish school notices.
- Review the school progress report and its explicit warning reasons.

### Student
- View only their own student profile, attendance history, marks, and progress summary.
- Read school notices.

### Data and validation
- SQLite retains data when the server restarts.
- Passwords are stored as bcrypt hashes, never as plain text.
- Role checks are performed by the Go backend.
- Database constraints prevent duplicate student codes, duplicate rolls in one class/year group, duplicate attendance per student/date, and duplicate marks for the same student/subject/exam.
- Mark entry rejects negative marks and marks greater than full marks.
- Multi-record attendance/mark changes use database transactions.

## Requirements

- Go **1.23 or later**.
- Internet access the first time Go needs to download the declared modules (`modernc.org/sqlite` and `golang.org/x/crypto`).
- A modern browser such as Chrome, Edge, Firefox, or Safari.
- No separate SQLite server or frontend build tool is required.

## Run on Windows (VS Code / PowerShell)

1. Extract the project folder and open it in VS Code.
2. Open a terminal in the folder that contains `go.mod`.
3. Download the dependencies:

   ```powershell
   go mod tidy
   ```

4. Start the application:

   ```powershell
   go run ./cmd/server
   ```

5. Open **http://localhost:8080** in your browser.

Keep the terminal open while using the website. Press `Ctrl+C` to stop the server.

On first startup the application creates `data/school.db`, creates the tables, and inserts demo records. The database file is local and is intentionally excluded from Git.

### Optional commands

```powershell
# Run automated Go tests
 go test ./...

# Run on another port
 go run ./cmd/server -addr :8081

# Use a different SQLite database file
 go run ./cmd/server -db data/practice.db
```

Run all commands from the project root (the directory containing `go.mod`).

## Demo accounts

| Role | Username | Password |
|---|---|---|
| Administrator | `admin` | `Admin123!` |
| Teacher | `teacher` | `Teacher123!` |
| Student | `student` | `Student123!` |

The seeded student account is linked to **Nusrat Jahan (STU-001)**. These accounts and all student records are fictional demonstration data. They are for local coursework only; never use the sample credentials for a public or production deployment.

The login page includes “Use account” buttons to fill the demo credentials automatically.

## Student Support Indicator

The indicator uses two simple calculations:

- **Attendance percentage** = `(days present + days late) / total recorded attendance days × 100`.
- **Average marks** = arithmetic mean of the student's recorded subject-mark percentages. A subject-mark percentage is `obtained marks / full marks × 100`.

A student is marked **Needs attention** when recorded attendance is below **75%** or the average of recorded mark percentages is below **40%**. The page lists the exact reasons. If no attendance or marks have been recorded, the result is **Insufficient data** rather than assuming the student failed.

The 75% and 40% values are sample project rules, not official grading or attendance policy. They can be changed in `internal/progress/progress.go`.

## Project structure

```text
ShikkhaSetu/
├── cmd/server/main.go          # App entry point and HTTP server
├── internal/
│   ├── app/                    # Routes, handlers, sessions, validation
│   ├── database/database.go    # SQLite schema and demo data
│   └── progress/               # Student-support calculation + unit tests
├── web/
│   ├── index.html              # Login page and application shell
│   ├── css/style.css           # Layout and responsive styles
│   └── js/app.js               # UI events and API calls
├── docs/                       # Requirements, design, API, testing, viva
├── data/                       # Created at runtime; SQLite file is ignored by Git
├── go.mod
└── README.md
```

## Documentation

- [Requirements and project scope](docs/REQUIREMENTS.md)
- [Architecture and design](docs/ARCHITECTURE.md)
- [Database design](docs/DATABASE.md)
- [API reference](docs/API.md)
- [User guide](docs/USER_GUIDE.md)
- [Testing plan](docs/TESTING.md)
- [Viva questions and answers](docs/VIVA_QUESTIONS.md)
- [Code walkthrough](docs/LEARNING_WALKTHROUGH.md)
- [Project report draft](docs/PROJECT_REPORT.md)
- [Project report template](docs/PROJECT_REPORT_TEMPLATE.md)

## Troubleshooting

### `no required module provides package ...`

Run `go mod tidy` from the project root. If dependency download fails, check your internet connection and Go proxy settings, then retry. Go must download the modules listed in `go.mod` at least once unless they are already in the module cache.

### `package school-management/internal/... is not in std`

Make sure the terminal is in the project root and `go.mod` contains `module school-management`. Run `go env GOMOD` to check which module file Go is using.

### Port 8080 is already in use

Run `go run ./cmd/server -addr :8081` and open `http://localhost:8081` instead.

### Database or demo records look wrong

The application checks the three documented demo passwords during startup and repairs a stale hash for those demo accounts if needed. This makes the local demo logins predictable even if an older database is reused. Do not use the fixed demo accounts for real deployment.

If the database schema or sample records are otherwise damaged, stop the app first and back up `data/school.db`. To recreate a fresh demo database, delete `data/school.db` and restart the app; this permanently deletes records saved in that database.

### The page opens but does not connect

Keep the Go server running, check that the browser URL uses the same port shown in the terminal, and visit `/api/health` on that port. The expected response is JSON with `"status":"ok"`.

## Known limitations and next improvements

This is a coursework-scale, single-instance application—not a production school information system. Sessions are held in memory and all sessions expire when the Go process restarts. The demo uses shared sample accounts, a local HTTP connection, no password-reset workflow, no rate limiting, and broad teacher access to school records. Before real deployment, add HTTPS and secure cookies, durable session storage, CSRF protection appropriate to the chosen authentication model, login rate limiting, password reset and account administration, assigned-class/subject permissions, backups, audit history, and privacy review.

## Learning and academic ownership

Use the documentation as a guide, but read each handler and be ready to explain the database relationships, validation rules, permissions, and calculations. Adjust the UI and thresholds to choices agreed by your group and instructor. Your course's AI-assistance and attribution rules take priority; document assistance where required.
