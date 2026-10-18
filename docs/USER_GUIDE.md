# User Guide

## 1. Start the system

1. Open the project root in VS Code (the folder that contains `go.mod`).
2. Run `go mod tidy` if dependencies have not been downloaded.
3. Run `go run ./cmd/server`.
4. Open `http://localhost:8080`.
5. Leave the terminal open while using the app.

## 2. Sign in

Choose a demo role through one of the “Use account” shortcuts on the login page, or enter a demo username and password manually.

- Admin: `admin` / `Admin123!`
- Teacher: `teacher` / `Teacher123!`
- Student: `student` / `Student123!`

The demo account panel is visible for convenience during coursework evaluation. It is not suitable for production.

## 3. Admin workflow

Recommended setup sequence:

1. Open **Classes & subjects** and create any classes or subjects needed for the demonstration.
2. Open **Students** and create a student. A new student requires a unique student code, unique username, initial password, roll number, and class. The system creates the student profile and login together.
3. Open **Attendance** to review or test attendance with the seeded students.
4. Open **Exams & marks** to create an exam and save subject marks.
5. Open **Student progress** to see attendance percentage, average marks, status, and the reason for any warning.
6. Open **Notice board** to publish an announcement.

## 4. Teacher workflow

1. Open **Attendance**.
2. Select a class and date, then choose present, absent, or late for students.
3. Select **Save attendance**. Only marked students are submitted; unmarked rows are skipped.
4. Open **Exams & marks**, create an exam if required, choose an exam and subject, enter the full marks and obtained marks, and save.
5. Publish a notice if needed.
6. Review **Student progress** to see which rule triggered a student's status.

In this project version, a teacher can access all classes. Assigned-class restrictions are a documented future improvement.

## 5. Student workflow

Sign in with the demo student account. The student can view their own attendance history, results, progress summary, and notices. The student menu does not include data-management screens. The backend also enforces the restriction if a student tries to call a staff API directly.

## 6. Understanding the progress indicator

The indicator is rules-based:

- Attendance = `(present + late) / total recorded days × 100`.
- Average marks = the mean of all recorded subject-mark percentages.
- Below 75% attendance triggers an attendance reason.
- Below 40% average marks triggers a marks reason.
- If a measure has no data, the system does not use the absence of data as a failing score.

The seeded Nusrat Jahan demo student has a 68% attendance history and 35% average mark, so the dashboard should show both reasons. The sample figures are synthetic.

## 7. Safe demo practices

- Do not enter real student passwords or sensitive personal data.
- Use fictional names and results for the viva demonstration.
- Keep a backup before deleting or replacing `data/school.db`.
- Do not expose this local demo server to the public internet.

## 8. Stop the application

Return to the terminal and press `Ctrl+C`. The SQLite file remains on disk. On the next start, the app reconnects to the same database and should retain saved records.
