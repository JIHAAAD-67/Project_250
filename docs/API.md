# API Reference

The frontend calls the Go API from the same origin as the website. API requests and responses use JSON unless stated otherwise. Except for `GET /api/health` and `POST /api/login`, routes require a valid session cookie. Errors use a consistent shape:

```json
{
  "error": "invalid_student",
  "message": "A human-readable explanation."
}
```

## Authentication

### `GET /api/health` — public

Checks whether the Go service can reach its database.

Example response:

```json
{"status":"ok","message":"ShikkhaSetu Go backend and SQLite are running"}
```

### `POST /api/login` — public

Request:

```json
{"username":"admin","password":"Admin123!"}
```

A successful response returns `200`, sets the HTTP-only session cookie, and includes a small user object. Invalid credentials return `401` without identifying which field was wrong.

After five failed attempts for the same username inside fifteen minutes, that username is locked for fifteen minutes and further attempts return `429` until the lock expires. A correct password clears the counter, so an ordinary typo never builds up towards a lockout.

The session itself is a row in the `sessions` table, so it keeps working after the server restarts. Logging out deletes that row, which makes a copied cookie useless straight away.

### `GET /api/me` — any signed-in user

Returns the signed-in user's ID, username, name, role, and linked student ID where applicable.

### `POST /api/logout` — any signed-in user

Deletes the server-side session and expires the cookie.

## Dashboard and academic setup

| Method and route | Allowed role | Purpose |
|---|---|---|
| `GET /api/dashboard` | Any | Summary metrics for staff; personal progress for a student. |
| `GET /api/classes` | Any | List classes; a student receives only their own class. |
| `POST /api/classes` | Admin | Create a class. |
| `GET /api/subjects` | Any | List subjects. |
| `POST /api/subjects` | Admin | Create a subject. |

`POST /api/classes` body:

```json
{"name":"Class 10","section":"B","academic_year":2026}
```

`POST /api/subjects` body:

```json
{"code":"ICT","name":"Information and Communication Technology"}
```

## Students

| Method and route | Allowed role | Purpose |
|---|---|---|
| `GET /api/students` | Any | Staff can list students; a student receives only their own profile. Optional staff filter: `?class_id=1`. |
| `POST /api/students` | Admin | Create student profile and linked login. |
| `PUT /api/students/{id}` | Admin | Update student profile (username/password are not changed here). |
| `DELETE /api/students/{id}` | Admin | Delete student, linked login, attendance, and marks. |
| `PUT /api/students/{id}/password` | Admin | Set a new password for the student's login, revoke their sessions, and clear any sign-in lockout. |
| `GET /api/teachers` | Admin | List teacher accounts: `id`, `username`, `full_name`, `created_at`. |
| `POST /api/teachers` | Admin | Register a teacher with a username and initial password. |
| `PUT /api/teachers/{id}/password` | Admin | Set a new password for a teacher, revoke their sessions, and clear any sign-in lockout. |
| `DELETE /api/teachers/{id}` | Admin | Delete a teacher's account. Records they entered are kept. |

Create request:

```json
{
  "full_name":"Example Student",
  "roll_number":7,
  "class_id":1,
  "date_of_birth":"2019-04-10",
  "father_name":"Example Father",
  "mother_name":"Example Mother",
  "guardian_phone":"01700000000",
  "password":"ChangeThis123"
}
```

There is no `student_code` and no `username` in the request. The server generates both inside the same transaction that creates the records, so two administrators registering at the same moment can never be given the same ones, and returns them:

```json
{"student_id":"STD-00007","login_id":"std00007","message":"Student registered. Student ID STD-00007, login ID std00007.","student":{...}}
```

The student signs in with the `login_id` and the password the admin chose. `father_name`, `mother_name` and `guardian_phone` are required; `date_of_birth` may be an empty string. The password must be at least eight characters. A roll number already used in the same class returns `409 Conflict`.

The update body (`PUT /api/students/{id}`) contains `full_name`, `roll_number`, `class_id`, `date_of_birth`, `father_name`, `mother_name` and `guardian_phone`. The student ID and login ID never change.

The password-reset body (`PUT /api/students/{id}/password`) contains only `password`, which must be at least 8 characters. The reply repeats the student's `username`, so the admin can read the login ID back to them at the same time. Resetting deletes every session row for that login, so a device left signed in is turned out, and it clears the failed-sign-in counter, so a pupil who locked the account by guessing does not have to wait out the lockout as well. A student record whose login has been removed answers `409 no_login`.

`POST /api/teachers` body:

```json
{"full_name":"Abdul Karim","username":"karim","password":"FirstPass123"}
```

The username is trimmed and lower-cased, and must be 3 to 30 characters of lowercase letters, digits, dots or underscores (`400 invalid_username`). It must not already belong to any account, whatever the role (`409 duplicate_username`). The password needs at least 8 characters (`400 weak_password`). The teacher routes only ever act on accounts whose role is `teacher`: sending the admin's or a student's id answers `404 teacher_not_found`. Deleting a teacher keeps their attendance, marks, exams, homework and fee updates, because every column that records who entered something is `ON DELETE SET NULL`; homework they set then shows "Class teacher" as its author.

## Attendance

| Method and route | Allowed role | Purpose |
|---|---|---|
| `GET /api/attendance?date=YYYY-MM-DD&class_id=1` | Admin / Teacher | Load a class register for one date, including `unmarked` students. Date defaults to today if omitted. |
| `GET /api/attendance` | Student | Return the signed-in student's latest attendance history. |
| `POST /api/attendance/bulk` | Admin / Teacher | Insert or update attendance records in one transaction. |

Example request:

```json
{
  "date":"2026-10-18",
  "records":[
    {"student_id":1,"status":"present"},
    {"student_id":2,"status":"absent"},
    {"student_id":3,"status":"late"}
  ]
}
```

Allowed statuses are `present`, `absent`, and `late`. Saving the same student and date again updates that attendance record.

## Exams and marks

Exams are **not created by hand**. Every class has one Half Yearly exam and one Annual exam, which is created automatically the first time marks of that type are saved for the class. There is no `POST /api/exams`.

| Method and route | Allowed role | Purpose |
|---|---|---|
| `GET /api/exams` | Any | List exams; students receive exams for their class. |
| `GET /api/marks/sheet?class_id=1&exam_type=half_yearly` | Admin / Teacher | The mark sheet: every student in the class, with one mark per subject. |
| `POST /api/marks/sheet` | Admin / Teacher | Save the boxes that were filled in. |
| `GET /api/my-result?exam_type=half_yearly` | Student | The student's marks, the class highest per subject, totals and position. |
| `GET /api/results` | Any | Staff can review results (optional `class_id` filter); a student receives only their own marks. |
| `GET /api/report-card?exam_type=half_yearly&student_id=7` | Any | One student's report card: profile, marks with `grade` and `grade_point` per subject, `gpa` and overall `grade`, position and the year's attendance. A student always receives their own card (`student_id` is ignored); staff must give `student_id` (`400 invalid_student_id`, `404 student_not_found`). `result` is `null` when the student has no marks for that exam. |

The mark sheet reply lists `subjects` once, and each student's `marks` array lines up with it: `marks[0]` is the first subject, and `null` means no mark has been entered yet.

Save body:

```json
{"class_id":4,"exam_type":"annual","entries":[{"student_id":1,"subject_id":4,"obtained_marks":78}]}
```

Every subject is marked out of 100. A mark outside 0 to 100, a student who is not in the class, or an unknown subject returns `400` and nothing is saved. Empty boxes are not sent, so they keep whatever they held.

## Notices

| Method and route | Allowed role | Purpose |
|---|---|---|
| `GET /api/notices` | Any | Read the latest notices. |
| `POST /api/notices` | **Admin only** | Publish a title and body. |

## HTTP status codes used

- `200 OK`: successful read/update/action.
- `201 Created`: a new student, class, subject, or exam was created.
- `400 Bad Request`: invalid JSON, date, IDs, or field values.
- `401 Unauthorized`: not signed in or invalid credentials.
- `403 Forbidden`: the role is not permitted to perform the action.
- `429 Too Many Requests`: too many failed sign-in attempts for this username. The message says how many minutes remain.

## Student portal endpoints

| Method and path | Who may call it | What it does |
|---|---|---|
| `GET /api/my-result?exam_type=half_yearly\|annual` | student | Returns that student's marks for the latest exam of the chosen type, the highest mark in the class for each subject, the totals, and the position in class. `result` is `null` when no such exam has been recorded yet. |
| `GET /api/homework` | all roles | Assignments. A student receives only their own class's. Staff may narrow with `?class_id=`. Each item carries `subject_id`, `subject_code` and `subject_name`; these are `0`/empty for assignments sent before subjects were recorded. |
| `POST /api/homework` | **teacher only** | Sends an assignment to one class. Body: `class_id`, `subject_id`, `title`, `body`. The subject is required and must exist (`400 invalid_subject`). An admin receives `403`. |
| `GET /api/fees` | all roles | Twelve months of paid/unpaid. A student always gets their own; staff must pass `?student_id=`. `?year=` defaults to the current year. |
| `POST /api/fees` | admin, teacher | Marks one month paid or unpaid. A student receives `403`. |

Two permission rules are worth stating plainly, because they are deliberate opposites:

- **Only an admin publishes notices.** Teachers and students read the notice board.
- **Only a teacher sends homework.** Not even an admin writes assignments.

- `404 Not Found`: requested record does not exist.
- `409 Conflict`: a uniqueness rule would be violated.
- `500 Internal Server Error`: unexpected server/database failure.

## Notes for future extensions

There is no public cross-origin API, no API-token system, no pagination, no teacher-to-class assignment route, and no password-reset endpoint in this version. The frontend and API are designed to run from the same local server.
