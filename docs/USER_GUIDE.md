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

## 3. How the pages behave

Every page that needs a class or an exam opens with **Choose the class** or **Choose the exam** selected, and shows no class data until you make a choice. As soon as you choose, the data loads; there is no separate "Load" button and no "All classes" option. Opening a page again always starts from the placeholders.

The school has **Class 1 to Class 5**, and four subjects: Bangla, English, Mathematics and Science.

## 4. Admin workflow

1. Open **Students** and register a student: full name, class, roll number, date of birth, father's name, mother's name, guardian phone, and an initial password. You do not type a student ID or a login ID. Both are generated automatically, and after you press **Register student** a green panel shows the **Student ID** (for example `STD-00007`) and the **Student login ID** (for example `std00007`). Give the student the login ID and the password you chose.
2. In the **Student directory** below the form, choose a class to see its students. Use the search box to narrow the list, **Edit** to change details, or **Delete** to remove a student and their login.
3. Open **Attendance**, **Exams & marks** and **Monthly fees** exactly as a teacher does (see below).
4. Open **Notice board** to publish an announcement. Only the admin can publish notices.

## 5. Teacher workflow

1. **Attendance**: choose the class (and change the date if needed). The register appears. Choose present, absent, or late for each student and select **Save attendance**. Unmarked students are skipped.
2. **Exams & marks**: choose the class, then choose **1. Half Yearly** or **2. Annual**. A grid appears with one row per student and one box per subject, each out of 100. Type the marks and select **Save marks**. Saving again corrects marks instead of duplicating them. You never create an exam: the class's exam is created automatically the first time its marks are saved.
3. **H.W / Assignment**: choose the class, write a title and the details, and select **Send to class**. Only a teacher can send homework. The class's previous assignments are listed underneath.
4. **Monthly fees**: choose the class, then the student. Click any month to switch it between Paid and Unpaid.
5. **Notice board**: read the school's notices. Teachers cannot publish notices.

In this project version, a teacher can access all classes. Assigned-class restrictions are a documented future improvement.

## 6. Student workflow

Sign in with the demo student account (`student` / `Student123!`) or with a generated login ID. The student has six read-only pages:

- **Dashboard**: name, student ID, login ID, roll, parents' names, date of birth, guardian phone, and attendance percentage.
- **Attendance**: every recorded day with its weekday and status, plus totals.
- **Result**: choose **1. Half Yearly** or **2. Annual**, then see each subject's mark, the highest mark in the class for that subject, the total, and the position in class.
- **H.W / Assignment**: assignments from the teacher, for this student's class only.
- **Monthly fee**: twelve months, each Paid or Unpaid.
- **Notice**: announcements from the administration.

The student menu has no data-management screens, and the backend refuses staff actions even if a student calls the API directly.

## 7. Safe demo practices

- Do not enter real student passwords or sensitive personal data.
- Use fictional names and results for the viva demonstration.
- Keep a backup before deleting or replacing `data/school.db`.
- Do not expose this local demo server to the public internet.

## 8. Stop the application

Return to the terminal and press `Ctrl+C`. The SQLite file remains on disk. On the next start, the app reconnects to the same database and should retain saved records.
