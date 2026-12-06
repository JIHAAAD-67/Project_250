# Code Walkthrough

This guide follows one request through the source. Read it alongside the files in VS Code.

## 1. Where does the program start?

Open `cmd/server/main.go`.

1. `flag` reads optional settings for the HTTP address and SQLite file.
2. `database.Open` opens SQLite, creates tables, and makes sure demo data exists.
3. `app.New(db)` creates the application object and its session store.
4. `application.Handler()` registers API routes and serves the frontend files.
5. `http.Server.ListenAndServe` starts listening for requests.

## 2. How does a page call Go?

Open `web/js/app.js` and find the `api()` function. It uses `fetch()` to send a request and parse the JSON response. Open `internal/app/app.go` and find `Handler()`, which maps URL paths and HTTP methods to Go handlers.

Example: opening the Student directory calls `GET /api/students`. The Go handler queries SQLite and returns a JSON object containing a `students` array. The browser uses that array to create the table.

## 3. How does login work?

1. The browser submits username and password to `POST /api/login`.
2. `login()` looks up the username in the `users` table.
3. bcrypt compares the submitted password with the stored hash.
4. If it matches, Go generates a random token, stores the user's session on the server, and sets an HTTP-only cookie.
5. Later requests include that cookie. `currentUser()` finds the associated user and checks the session expiration time.
6. `requireUser()` checks if the user is signed in and, where specified, whether their role is allowed.

The password is not used as the session token. The token is random and maps to a user session on the server.

## 4. Why are handlers grouped?

- `masterdata.go`: students, classes, and subjects.
- `academics.go`: attendance and marks.
- `reports.go`: dashboard values, attendance summary, and notices.
- `app.go`: route setup, login/session handling, and shared JSON/validation helpers.

A handler generally follows this order: check identity and role, decode JSON or query parameters, validate values, perform database operations, and return JSON with an appropriate HTTP status.

## 5. How is a student saved?

Open `internal/app/masterdata.go`, method `createStudent()`.

- The handler checks that only an admin can call it.
- It reads the form data as JSON and validates the fields.
- It checks the selected class.
- bcrypt hashes the initial password.
- A transaction creates a `users` account with role `student`, then creates the linked `students` row.
- The transaction commits only after both inserts succeed. If an insert fails, deferred rollback prevents a partially created account.

## 6. What is an upsert in attendance?

Open `saveAttendance()` in `academics.go`. The SQL statement uses `INSERT ... ON CONFLICT(student_id, attendance_date) DO UPDATE`. This means a first submission creates the daily status, and a correction updates that same record rather than adding a duplicate.

## 7. How do marks get validated?

`saveMarks()` checks that full marks are positive and within the configured limit, that obtained marks are between zero and full marks, and that each student is in the class attached to the exam. The `marks` table also has a database `CHECK` constraint as a second safeguard.

## 8. How does the grade calculation stay easy to test?

Open `internal/progress/grade.go`. `Grade()` receives a percentage and returns the letter grade and grade point, and `GPA()` averages the grade points. They do not read SQLite or HTTP requests; they are plain calculations. That makes it possible to check examples like 72% = A (4.00) without starting the web server.

## 9. The request flow

Every request follows this path:

```text
Browser form
    ↓ HTTP + JSON
Go route handler
    ↓ role and input checks
SQL query / transaction
    ↓
SQLite tables
    ↓ result rows
Go returns JSON
    ↓
Browser updates the page
```

Then work through the attendance formula with the demo student's figures: 17 attended days out of 25 recorded days is 68%. Late counts as attended.
