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

Create request:

```json
{
  "student_code":"STU-007",
  "full_name":"Example Student",
  "roll_number":7,
  "class_id":1,
  "date_of_birth":"2012-04-10",
  "username":"student007",
  "password":"ChangeThis123"
}
```

`date_of_birth` can be an empty string. The initial password must be at least eight characters. A duplicate username, student code, or roll number in the same class returns a conflict response.

Update body contains `student_code`, `full_name`, `roll_number`, `class_id`, and `date_of_birth`.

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

| Method and route | Allowed role | Purpose |
|---|---|---|
| `GET /api/exams` | Any | List exams; students receive exams for their class. |
| `POST /api/exams` | Admin / Teacher | Create an exam for a class. |
| `GET /api/marks?exam_id=1&subject_id=1` | Admin / Teacher | Load a mark sheet for the exam's class. |
| `POST /api/marks/bulk` | Admin / Teacher | Save/update marks for one exam and subject. |
| `GET /api/results` | Any | Staff can review results (optional `class_id` filter); a student receives only their own marks. |

Create exam body:

```json
{"name":"First Term Assessment","class_id":1,"exam_date":"2026-10-16"}
```

Bulk marks body:

```json
{
  "exam_id":1,
  "subject_id":1,
  "full_marks":100,
  "entries":[
    {"student_id":1,"obtained_marks":75},
    {"student_id":2,"obtained_marks":84.5}
  ]
}
```

The full-marks value applies to all entries in that request and must be from 1 to 1000. Each student must belong to the class selected for the exam. Blank frontend inputs are skipped; at least one entered mark must be submitted.

## Progress and notices

| Method and route | Allowed role | Purpose |
|---|---|---|
| `GET /api/student-progress` | Any | Staff get the progress list (optional `?class_id=1`); student gets only their own status. |
| `GET /api/notices` | Any | Read the latest notices. |
| `POST /api/notices` | Admin / Teacher | Publish a title and body. |

The support response includes `attendance_records`, `attendance_percent`, `assessments`, `average_mark`, `needs_attention`, `status`, and `reasons`. An attendance percentage or average mark is `null` until there is data for that measure.

## HTTP status codes used

- `200 OK`: successful read/update/action.
- `201 Created`: a new student, class, subject, or exam was created.
- `400 Bad Request`: invalid JSON, date, IDs, or field values.
- `401 Unauthorized`: not signed in or invalid credentials.
- `403 Forbidden`: the role is not permitted to perform the action.
- `404 Not Found`: requested record does not exist.
- `409 Conflict`: a uniqueness rule would be violated.
- `500 Internal Server Error`: unexpected server/database failure.

## Notes for future extensions

There is no public cross-origin API, no API-token system, no pagination, no teacher-to-class assignment route, and no password-reset endpoint in this version. The frontend and API are designed to run from the same local server.
