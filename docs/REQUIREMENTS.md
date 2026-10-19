# Requirements and Project Scope

## 1. Project title

**ShikkhaSetu: School Management and Student Progress Monitoring System**

## 2. Problem statement

Student profile details, daily attendance, examination marks, and school announcements are common administrative records. When the information is maintained separately, staff may have to check several registers or files to understand a student's situation. ShikkhaSetu provides a single place to maintain the core records and makes recorded progress easier to review.

This is the problem the project is designed to demonstrate. It does not claim to be a survey of a particular real school or a replacement for a school's official student information system.

## 3. Objectives

1. Provide one web interface for student profiles, classes, subjects, attendance, examinations, and notices.
2. Use Go to process HTTP requests, validate input, check roles, and implement school rules.
3. Store related records persistently in a relational SQLite database.
4. Apply a simple, understandable algorithm to calculate attendance/marks summaries and produce explainable support warnings.
5. Provide a small project that can be installed and demonstrated locally without a separate database server.
6. Test important validation and access-control rules.

## 4. Users and permissions

| Role | Main capabilities |
|---|---|
| Admin | Manage students, classes, and subjects; review school data; access reports. |
| Teacher | Record attendance, enter Half Yearly and Annual marks, send homework, change fee status, read notices. |
| Student | Read their own profile, attendance, results, progress, and school notices. |

In this first version, a teacher account has access to all classes and records available to teachers. Per-class and per-subject teacher assignments are not implemented yet. Students' access to their own records is enforced by Go, not only by the browser.

## 5. Functional requirements

- **FR-01 Login:** a user can sign in with a username and password; invalid credentials are rejected.
- **FR-02 Session:** a successful login receives an HTTP-only session cookie; logout invalidates the session.
- **FR-03 Student management:** an admin can create, read, update, and delete student records.
- **FR-04 Student account:** creating a student also creates a linked student login whose password is hashed.
- **FR-05 Class management:** an admin can add a class/section for an academic year.
- **FR-06 Subject management:** an admin can add a subject code and name.
- **FR-07 Attendance:** an admin or teacher can mark present, absent, or late for each student and date; an existing record can be updated.
- **FR-08 Examinations:** every class has one Half Yearly and one Annual exam. Nobody creates exams by hand; a class's exam is created automatically the first time its marks are saved. Staff enter marks by choosing a class and an exam, then filling one box per subject for each student.
- **FR-09 Marks:** an admin or teacher can enter/update student marks by exam and subject.
- **FR-10 Notices:** an admin or teacher can publish notices; authenticated users can read them.
- **FR-11 Progress:** staff can review the calculation and reasons for a student's support status; students can review their own status.
- **FR-12 Data integrity:** foreign keys and uniqueness/check constraints prevent inconsistent or duplicate records.

## 6. Non-functional requirements

- **Usability:** plain-language labels and role-specific navigation.
- **Maintainability:** Go code is divided by responsibility; user interface and backend are in separate folders.
- **Portability:** the application runs locally on operating systems supported by Go; the database is a local SQLite file.
- **Security for coursework:** bcrypt password hashing, server-side role checks, HTTP-only cookies, request-size limits, input validation, parameterized SQL, and basic security response headers.
- **Reliability:** multi-record attendance and marks writes use a database transaction.
- **Accessibility:** semantic forms, labels, table headings, and status messages are included; the interface should still be keyboard-tested by the project team.

## 7. Scope exclusions

The first version does not include fee/payment processing, payroll, bus/transport tracking, a library inventory, a parent portal, SMS/email alerts, password recovery, teacher assignment management, deployment to a public server, or a mobile app. These may be future improvements, not required completed features.

## 8. Assumptions

- One school is represented in one local database file.
- Class name, section, and academic year identify a class group.
- Each student has one current class in this version.
- A student has at most one attendance status per date.
- Each mark record belongs to one student, subject, and exam.
- The progress indicator is informational and uses sample thresholds (75% attendance and 40% average marks).
- Seeded names, records, and account details are fictional demo data.

## 9. Acceptance criteria

The first version is ready for demonstration when a student can be created and persisted, attendance and marks can be entered and retrieved, the student can log in and see only their own academic records, invalid inputs are rejected, support explanations correspond to the implemented rules, and a clean setup works by following the README.
