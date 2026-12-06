# Code Walkthrough: How to Explain ShikkhaSetu

This guide follows one request through the source. Read it alongside the files in VS Code and practise pointing to the relevant code.

## 1. Where does the program start?

Open `cmd/server/main.go`.

1. `flag` reads optional settings for the HTTP address and SQLite file.
2. `database.Open` opens SQLite, creates tables, and makes sure demo data exists.
3. `app.New(db)` creates the application object and its session store.
4. `application.Handler()` registers API routes and serves the frontend files.
5. `http.Server.ListenAndServe` starts listening for requests.

If the teacher asks why startup has its own file, explain that startup wiring is separate from the functions that implement school features.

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
- `academics.go`: attendance, exams, marks, and results.
- `reports.go`: dashboard values, notices, and progress summaries.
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

## 9. What should you be able to draw on the board?

Draw this short flow:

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

## 10. Practical viva rehearsal

Try to explain these without reading the answer aloud:

1. Why is `class_id` a foreign key?
2. Why do we hash passwords?
3. Why must the backend check roles even if a menu item is hidden?
4. What happens if attendance is saved twice for the same date?
5. Why is student creation a transaction?
6. Why is attendance shown as a dash, not 0%, when no days are recorded?
7. What parts would need improving before a real school could safely use the app?
