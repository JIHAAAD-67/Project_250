# Viva Preparation: Questions and Short Answers

Use these answers as a starting point. Practise explaining them in your own words, and point to the actual code when the teacher asks a follow-up.

## Project overview

### 1. What problem does ShikkhaSetu solve?
It centralizes core school records—students, classes, attendance, examination marks, and notices—and gives each student a clear view of their own attendance, results, homework and fees.

### 2. Why did you choose Go for the backend?
Go is required by our project brief. Its standard `net/http` package provides a clear way to create an HTTP server and handlers, and its static types help organize data structures.

### 3. What does the frontend do?
HTML defines the structure, CSS styles it, and JavaScript responds to user actions and calls the Go API. Business rules and permissions are checked on the backend.

### 4. What is the backend?
The backend is the server-side program that receives HTTP requests, verifies the user, validates input, reads/writes SQLite records, calculates grades and attendance, and returns JSON.

### 5. What is an API?
An API is a defined way for one part of a system to communicate with another. In this project, JavaScript calls routes such as `GET /api/students` and `POST /api/attendance/bulk`.

## Go and program design

### 6. What is `net/http`?
It is a package in Go's standard library for HTTP clients and servers. We use its `ServeMux`, `HandlerFunc`, request, and response-writer types.

### 7. What is a struct in Go?
A struct groups related fields into one data type. `Student`, `Class`, and `User` structs represent data the app reads and returns.

### 8. Is Go object-oriented?
Go does not have class inheritance in the same style as Java, but it supports methods on types, interfaces, and composition. Our `App` struct has methods that handle requests using its database and session dependencies.

### 9. Why separate files into folders?
It separates startup code, database setup, request handlers, grade calculations, and browser assets. That makes the program easier to test, explain, and maintain.

### 10. What is JSON?
JSON is a text format for sending structured data. The frontend sends JSON in POST/PUT requests, and Go encodes response structs or maps into JSON.

## Database concepts

### 11. Why use SQLite?
SQLite is relational and persistent but doesn't need a separate database server. It keeps this local project easy to install and demonstrate.

### 12. What is a primary key?
A primary key uniquely identifies each row. Every main table has an integer `id` primary key.

### 13. What is a foreign key?
A foreign key connects a row to a valid row in another table. For example, `students.class_id` references `classes.id`.

### 14. Why are unique constraints useful?
They prevent duplicate or conflicting records at the database level. For example, `(student_id, attendance_date)` is unique so one student cannot have multiple attendance rows for one date.

### 15. Why use parameterized SQL?
Placeholders pass user values separately from the SQL statement. That prevents user input from being interpreted as SQL code and helps avoid SQL injection.

### 16. What is a transaction?
A transaction groups database operations so they can commit together or roll back together. Student registration creates a login and profile; a transaction prevents a half-created student if one insert fails.

## Security

### 17. Are passwords stored as plain text?
No. We use bcrypt to store password hashes and compare a submitted password during login.

### 18. What is role-based authorization?
The server checks a user's role before allowing an action. A student cannot create a class or register another student, even if they manually call the API.

### 19. Why is hiding a menu item not enough security?
Browser code runs on the user's device and can be changed or bypassed. The server must enforce the actual permission check.

### 20. What is a session cookie?
After login, the browser stores an opaque cookie. The server matches it to a row in the `sessions` table on later requests, so restarting the server does not sign anyone out. Logging out deletes that row, and deleting an account deletes its sessions automatically through `ON DELETE CASCADE`.

## Algorithms and calculations

### 21. How do you calculate attendance percentage?
Count the days marked present or late, divide by all recorded attendance days, then multiply by 100.

### 22. How do you calculate a subject-mark percentage?
Divide the student's obtained marks by full marks and multiply by 100.

### 23. How do you calculate average marks?
Calculate the percentage for each recorded mark and take their arithmetic mean. Each recorded subject-mark percentage has equal weight in this version.

### 24. How is a student's position in class worked out?
`classPosition` in `internal/app/studentportal.go` adds up each student's marks for the chosen exam with `SUM(...) GROUP BY student_id`, sorts the totals from highest to lowest, and walks down the list. Students with equal totals share a position, so totals of 367, 313, 313 and 235 give positions 1, 2, 2 and 4.

### 25. How is the "class highest" found without showing other students' marks?
One query, `MAX(obtained_marks) ... GROUP BY subject_id`, returns only the best number for each subject. No name or student id is sent to the browser, so a student learns the target to aim for without learning who scored it.

### 26. Why can't a teacher create an exam?
Every class sits exactly two exams, Half Yearly and Annual, so creating them by hand only invites duplicates and typing mistakes. The exam is created automatically the first time its marks are saved (`saveMarkSheet` calls `chooseExam`, and inserts the exam only when none exists). If an older database does hold two exams of the same type for a class, `chooseExam` picks the one with the most marks, so an empty leftover can never hide real results.

## Testing and limitations

### 27. How did you test the project?
We included unit tests for the calculation and HTTP integration tests for health, login failure, role restrictions, student-data isolation, and class creation. Manual tests cover the full browser workflow.

### 28. What happens if invalid marks are submitted?
The Go handler validates the values, and the database has `CHECK` constraints as another integrity layer. Marks below zero or above full marks are rejected.

### 29. What are the main limitations?
There is no password reset, public deployment, or per-class teacher assignment. The cookie's Secure flag is off by default because the demo runs over plain HTTP on localhost, and the `-secure` flag turns it on.

### 30. What would you improve next?
Add formal teacher/class assignments, password reset, durable sessions, HTTPS and secure cookies, rate limiting, audit logs, database backups, exports, and more extensive tests.

## A simple project demonstration sequence

1. Log in as admin and show the overview.
2. Open Students and register a fictional student. Point out that the student ID and the login ID are generated and shown on the page.
3. Log in as teacher, choose a class, and mark attendance.
4. Open Exams & marks, choose a class and Half Yearly, and enter marks in the grid. Explain why there is no "create exam" button.
5. Log in as the student. Show the Attendance page, then the Result page: choose Half Yearly, then Annual, and explain the class highest and the position.
6. Show that the student can see only their own records, and that a teacher cannot publish a notice while the admin cannot send homework.
7. Explain the `students.class_id` foreign key and show the Go method that checks roles.
