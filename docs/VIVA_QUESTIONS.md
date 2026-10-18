# Viva Preparation: Questions and Short Answers

Use these answers as a starting point. Practise explaining them in your own words, and point to the actual code when the teacher asks a follow-up.

## Project overview

### 1. What problem does ShikkhaSetu solve?
It centralizes core school records—students, classes, attendance, examination marks, and notices—and shows an explainable summary of student progress.

### 2. Why did you choose Go for the backend?
Go is required by our project brief. Its standard `net/http` package provides a clear way to create an HTTP server and handlers, and its static types help organize data structures.

### 3. What does the frontend do?
HTML defines the structure, CSS styles it, and JavaScript responds to user actions and calls the Go API. Business rules and permissions are checked on the backend.

### 4. What is the backend?
The backend is the server-side program that receives HTTP requests, verifies the user, validates input, reads/writes SQLite records, calculates progress, and returns JSON.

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
It separates startup code, database setup, request handlers, progress logic, and browser assets. That makes the program easier to test, explain, and maintain.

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
After login, the browser stores an opaque cookie. The server matches it to a user session on later requests. This version keeps sessions in memory, so restarting the server ends active sessions.

## Algorithms and calculations

### 21. How do you calculate attendance percentage?
Count the days marked present or late, divide by all recorded attendance days, then multiply by 100.

### 22. How do you calculate a subject-mark percentage?
Divide the student's obtained marks by full marks and multiply by 100.

### 23. How do you calculate average marks?
Calculate the percentage for each recorded mark and take their arithmetic mean. Each recorded subject-mark percentage has equal weight in this version.

### 24. How does the Student Support Indicator work?
If attendance is below 75% or average marks are below 40%, it flags the student and lists the exact reason. If there are no records, it reports insufficient data instead of assuming failure.

### 25. Is this artificial intelligence?
No. It is a deterministic, rule-based algorithm. It is appropriate here because the rule is transparent and easy to verify; it is not trained on a dataset.

### 26. What is the algorithm's time complexity?
The calculation itself takes O(a + m) time for a student, where `a` is the number of attendance records and `m` is the number of mark records. A full report repeats the calculation for each student, so its total work grows with the total records inspected. A future optimized version could aggregate all students using grouped SQL queries.

## Testing and limitations

### 27. How did you test the project?
We included unit tests for the calculation and HTTP integration tests for health, login failure, role restrictions, student-data isolation, and class creation. Manual tests cover the full browser workflow.

### 28. What happens if invalid marks are submitted?
The Go handler validates the values, and the database has `CHECK` constraints as another integrity layer. Marks below zero or above full marks are rejected.

### 29. What are the main limitations?
There is no password reset, fee management, messaging, public deployment, or per-class teacher assignment. Sessions are held in memory and the app's cookie settings are designed for local HTTP use.

### 30. What would you improve next?
Add formal teacher/class assignments, password reset, durable sessions, HTTPS and secure cookies, rate limiting, audit logs, database backups, exports, and more extensive tests.

## A simple project demonstration sequence

1. Log in as admin and show the overview.
2. Open Classes & subjects, then register a fictional student.
3. Log in as teacher and mark attendance.
4. Create an exam and enter marks.
5. Show the progress report and explain each displayed reason.
6. Log in as the student and show that the student can see only their own academic records.
7. Explain the `students.class_id` foreign key and show the Go method that checks roles.
