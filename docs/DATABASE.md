# Database Design

The app uses one SQLite database file: `data/school.db`. `internal/database/database.go` creates the schema at startup. The `data/` directory and database file are generated locally and are not part of the source archive.

## 1. Entity relationship diagram

```mermaid
erDiagram
    USERS ||--o| STUDENTS : linked_login
    CLASSES ||--o{ STUDENTS : contains
    STUDENTS ||--o{ ATTENDANCE : has
    USERS o|--o{ ATTENDANCE : records
    CLASSES ||--o{ EXAMS : schedules
    EXAMS ||--o{ MARKS : contains
    STUDENTS ||--o{ MARKS : receives
    SUBJECTS ||--o{ MARKS : assesses
    USERS o|--o{ MARKS : enters
    USERS o|--o{ NOTICES : publishes

    USERS {
        int id PK
        string username UK
        string full_name
        string password_hash
        string role
    }
    CLASSES {
        int id PK
        string name
        string section
        int academic_year
    }
    STUDENTS {
        int id PK
        string student_code UK
        string full_name
        int roll_number
        int class_id FK
        int user_id FK
    }
    SUBJECTS {
        int id PK
        string code UK
        string name UK
    }
    ATTENDANCE {
        int id PK
        int student_id FK
        string attendance_date
        string status
        int recorded_by FK
    }
    EXAMS {
        int id PK
        string name
        int class_id FK
        string exam_date
    }
    MARKS {
        int id PK
        int student_id FK
        int subject_id FK
        int exam_id FK
        float obtained_marks
        float full_marks
    }
    NOTICES {
        int id PK
        string title
        string body
        int created_by FK
    }
```

## 2. Table descriptions

### `users`

Stores account identity and authentication fields. `role` is constrained to `admin`, `teacher`, or `student`. `password_hash` holds a bcrypt hash. A student account is linked to one student profile by `students.user_id`.

### `classes`

Stores class name, section, and academic year. The unique combination `(name, section, academic_year)` prevents accidental duplicate class groups.

### `students`

Stores the student code, full name, roll number, current class, optional date of birth, and optional linked login. `student_code` is unique and `(class_id, roll_number)` is unique. The class foreign key prevents a profile from referring to a nonexistent class.

### `subjects`

Stores a unique subject code and unique subject name. A subject is referenced by marks records.

### `attendance`

Stores one status per student and date. Allowed statuses are `present`, `absent`, and `late`. `(student_id, attendance_date)` is unique; a later correction updates the existing record instead of creating a duplicate.

### `exams`

Stores a name, class, exam date, and the user who created the exam. Exams are unique by `(name, class_id, exam_date)`.

### `marks`

Stores the obtained and full marks for one student's subject in one exam. `(student_id, subject_id, exam_id)` is unique. A database `CHECK` constraint requires full marks to be positive and obtained marks to be between zero and full marks.

### `homework`

One assignment written by a teacher for one class: `class_id`, `title`, `body`, and `created_by`. Students read only the rows for their own class. Deleting a class removes its assignments (`ON DELETE CASCADE`).

### `fee_status`

One row per student per month: `student_id`, `fee_year`, `fee_month` (1 to 12), and `status` (`paid` or `unpaid`). `UNIQUE(student_id, fee_year, fee_month)` allows the upsert that staff use to flip a month. A month with **no row counts as unpaid**, so a newly registered student needs no rows created up front.

### `sessions`

One row per signed-in browser. `token` is the random value held in the session cookie, `user_id` is the signed-in account, and `expires_at` is stored as UTC RFC3339 text so the stored strings sort correctly. The foreign key uses `ON DELETE CASCADE`, so deleting an account also deletes its sessions and that person is signed out at once. Because sessions are rows rather than memory, restarting the server does not sign everyone out.

### `notices`

Stores the title, body, author, and creation time for school announcements.

## 3. Primary keys and foreign keys

Each table has an integer primary key named `id`. Foreign keys connect a student to a class, attendance to a student, marks to a student/subject/exam, and notices to the creating user. Most dependent academic records cascade when a student is deleted. Class deletion is restricted while students or exams still use that class.

## 4. Indexes

The schema creates indexes for student class lookup, attendance date lookup, marks by exam/subject, recent notices, session expiry, homework by class, and fee records by student and year. They support common screens, reports, and the hourly clean-up of expired sessions.

## 5. Persistence and seed data

On the first run, the app creates the tables and inserts fictional demo accounts, **Class 1 to Class 5**, four subjects (Bangla, English, Mathematics, Science), six sample students in Class 4 and Class 5, attendance history, a Half Yearly and an Annual exam for Class 4 with marks, homework, fee records, and notices. Inserts use `INSERT OR IGNORE` or equivalent checks so restarting does not duplicate sample data. The sample student STD-00001 has 17 attended days out of 25 (68%).

An older database that still has "Class 8" and "Class 9" is upgraded on startup by **renaming** those rows to "Class 4" and "Class 5". Renaming the class row, rather than moving students, keeps every student, exam, mark and attendance record attached to it.

The database persists on disk. Stopping the server does not delete it. Delete `data/school.db` only if a clean demo reset is intended, and only after making a backup if any real work has been saved.
