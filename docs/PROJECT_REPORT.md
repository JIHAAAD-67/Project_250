# ShikkhaSetu: School Management and Student Progress Monitoring System

**Course:** Project Work II  
**Submitted to:** [Instructor name]  
**Submitted by:** [Group member names and student IDs]  
**Department / Institution:** [Fill in]  
**Submission date:** [Fill in]

> This is a report draft that matches the current source tree. Fill in the cover-page details, attach screenshots from your own run, and record test results from your own machine before submission.

## Abstract

ShikkhaSetu is a browser-based school management application built with a Go backend, an HTML/CSS/JavaScript frontend, and an SQLite database. It provides a central interface for student profiles, classes, subjects, attendance, examinations, marks, and school notices. The application has three roles—Admin, Teacher, and Student—with backend authorization checks. Students see their daily attendance, their Half Yearly and Annual results with the highest mark in the class and their position, homework from their teacher, and their monthly fee status. The project demonstrates HTTP request handling, relational database design, input validation, password hashing, database transactions, and automated testing. It is a local coursework implementation and is not presented as a production-ready system for real student records.

## 1. Introduction

A school needs to maintain student details, class membership, attendance, examination marks, and announcements. Reviewing these items separately can require repeated manual lookup. ShikkhaSetu is designed to combine selected school-management tasks in one small web application and make the current recorded information easier to review.

The project is also an exercise in practical software development. It uses Go for backend logic, browser technologies for the user interface, and a relational database for persistence. The code is organized so that a handler, database operation, and calculation can be examined independently during a demonstration.

## 2. Problem statement

When student profiles, attendance records, results, and notices are stored in different places, teachers or administrators may have to check several files or registers to understand a student's recorded progress. The project provides a unified record system for those core tasks and a clear rule-based summary of attendance and academic marks.

## 3. Objectives

1. Build a working school-management web application using Go on the backend.
2. Maintain student, class, subject, attendance, exam, marks, and notice data in a relational database.
3. Separate Admin, Teacher, and Student permissions.
4. Validate user input and preserve data integrity through SQL constraints and transactions.
5. Demonstrate a simple, transparent progress calculation that can be explained and tested.
6. Provide setup instructions, API documentation, a user guide, and automated tests.

## 4. Scope

### Included

- Login/logout and three user roles.
- Student profile and linked login creation, editing, and deletion.
- Class and subject creation.
- Daily attendance entry and attendance history.
- Exam creation and marks entry/update.
- Notice publication and viewing.
- Dashboards, a student Result page with class highest and position, homework, and monthly fee status.
- SQLite persistence and demo seed data.

### Excluded from the first version

Fees and payment processing, payroll, transport, library inventory, parent accounts, SMS/email messaging, password reset, teacher-to-class assignment management, and public hosting are not included. The first version is intentionally limited so its core features can be completed and explained.

## 5. Users and use cases

| User | Main use cases |
|---|---|
| Admin | Create classes and subjects, register/edit/delete students, inspect overview and reports. |
| Teacher | Record attendance, enter Half Yearly and Annual marks, send homework, change fee status. |
| Student | View their own profile, attendance, results, progress status, and notices. |

The first version gives teacher accounts access to all classes in the demo database. Student-specific data is restricted by the Go backend using the ID linked to the authenticated account.

## 6. Technology choices

| Technology | Purpose |
|---|---|
| Go and `net/http` | HTTP server, route handlers, authorization, and validation. |
| HTML | Page structure and forms. |
| CSS | Layout, color system, and responsive presentation. |
| Vanilla JavaScript | UI events and JSON API requests. |
| SQLite | Persistent relational records. |
| bcrypt | Adaptive hashing for stored passwords. |
| Go `testing` package | Unit and HTTP integration tests. |

SQLite was selected because it is a relational database that runs from a local file and does not require a separate server process. Plain JavaScript avoids an additional frontend build system, keeping the setup approachable for a small course project.

## 7. System architecture

The browser makes requests to the Go server from the same origin. Go checks the session and role, validates request data, runs the relevant business logic, reads or writes SQLite, and returns JSON. The browser uses the response to update the relevant page.

```mermaid
flowchart TD
    U[Admin / Teacher / Student] --> F[HTML, CSS, JavaScript]
    F -->|HTTP + JSON| G[Go HTTP API]
    G --> S[Session and role checks]
    S --> V[Validation and business rules]
    V --> Q[SQL queries and transactions]
    Q --> D[(SQLite)]
    D --> Q
    Q --> G
    G --> F
```

The entry point is `cmd/server/main.go`. `internal/app` contains route handlers, `internal/database` creates the schema and seeds demo data, and `internal/progress` calculates the attendance percentage.

## 8. Database design

The database includes `users`, `students`, `classes`, `subjects`, `attendance`, `exams`, `marks`, and `notices` tables. Integer primary keys identify records. Foreign keys connect student profiles to classes, attendance to students, marks to students/subjects/exams, and notices to the user who published them.

Examples of integrity rules include:

- Student codes are unique.
- A roll number is unique within a class group.
- One student has at most one attendance status per date.
- A student has at most one mark entry for a particular subject/exam combination.
- Obtained marks cannot be negative or exceed full marks.

Creating a student involves creating both a login and a profile, so the operation is wrapped in a transaction. Bulk attendance and marks operations are also transactional.

See `DATABASE.md` for the complete entity relationship diagram and table descriptions.

## 9. Attendance and result calculations

These are deterministic calculations, not an AI model.

- **Attendance percentage** = `(present days + late days) ÷ total recorded attendance days × 100`. Late counts as attended because the student was in class.
- **Subject mark**: every subject (Bangla, English, Mathematics, Science) is marked out of 100.
- **Total** = the sum of the student's subject marks for the chosen exam.
- **Class highest** = the best mark any student in the same class scored in that subject for that exam. Only the number is shown, never the other student's name.
- **Position in class** = the student's rank by total among the students of the class who have marks for that exam. Equal totals share a position (standard competition ranking).

Pseudocode for the position:

```text
totals = total marks of every student in the class for this exam
sort totals from highest to lowest
for each student in that order (counting from 1):
    if this total equals the previous student's total:
        position = previous student's position
    else:
        position = the student's place in the order
```

For example, totals of 367, 313, 313 and 235 give positions 1, 2, 2 and 4.

## 10. Implementation summary

### Authentication

The login handler looks up a username, compares the submitted password with its bcrypt hash, and creates an opaque session token when credentials are correct. A session cookie is HTTP-only and SameSite=Lax. Server-side route handlers verify the role before allowing protected actions.

### Student registration

The admin form submits student information and login credentials. Go validates required fields, checks that the class exists, hashes the password, and creates the user and profile in a transaction. SQL constraints catch duplicate codes and rolls. The password itself is not saved to the database.

### Attendance

The attendance page loads students in a selected class for a chosen date. A staff member chooses present, absent, or late. The bulk API saves all submitted records as one transaction. If the same student and date are submitted later, an upsert updates the existing row.

### Exams and marks

A staff member creates an exam for a class, chooses a subject, and submits one or more marks. Go checks full marks, obtained marks, and that every student belongs to the exam's class. The database stores an entry per student, subject, and exam.

### Notices and reports

Notices have a title, body, author, and creation time. Dashboard and progress handlers query recorded values and use the progress package to calculate the indicator.

## 11. Testing

The source contains:

- Unit tests for low attendance/low marks, missing-data behavior, and an on-track case.
- Database initialization tests for the seeded demo data and repeat-startup behavior.
- HTTP tests for the health endpoint, failed login, authentication requirements, role restrictions, student-data isolation, student creation, class creation, attendance updates, marks validation, and dashboard/progress reads.

Before submission, run `go test -v ./...` on the project computer after module dependencies are downloaded. Include the actual test output and complete the manual test table in `TESTING.md`. Add screenshots of your own app showing the successful workflows. The current local authoring environment could not download the declared Go modules, so the declared dependency set must be verified on the project computer before calling the suite fully passed.

## 12. Security and limitations

The implementation uses bcrypt, parameterized SQL, server-side role checks, HTTP-only SameSite=Strict session cookies, database-backed sessions, sign-in rate limiting, request-size limits, database constraints, and basic security headers. However, it is a local learning project, not a production school system. The cookie's Secure flag is off by default because the demo runs over plain HTTP on localhost; there is no password reset, audit history, assigned-class access control, or public deployment hardening. Demo credentials and data are fictional and must not be used with real school information.

## 13. Future improvements

Future work could include teacher/class assignments, password recovery, durable session storage, HTTPS, secure cookie configuration, CSRF protection, rate limiting, audit logs, backup/restore, exports, parent accounts, fee management, and a more comprehensive test suite. Each improvement should be added only after defining its requirements and testing its effect on existing features.

## 14. Conclusion

ShikkhaSetu demonstrates a small end-to-end application using Go, browser technologies, and SQLite. It covers persistent student records, attendance, marks, notices, role-based access, and a transparent rule-based indicator. Its value for this course lies not only in the interface but also in the explainable data model, request lifecycle, validation, and testing. The completed report should be updated with the group's details, screenshots, and actual test results from the submitted version.

## References to complete

Add the exact sources consulted by the group, using the citation style requested by the instructor. Suitable official starting points include documentation for Go's `net/http` and `database/sql` packages, SQLite constraints and transactions, and the `golang.org/x/crypto/bcrypt` package.
