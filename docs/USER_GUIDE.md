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
3. Open **Teachers** to register a teacher. Enter their full name, choose a username (lowercase letters, numbers, dots or underscores) and an initial password, then press **Register teacher**. A green panel shows the username; give the teacher that username and the password you chose. The **Teacher directory** below lists every teacher, with **Reset password** for a forgotten password and **Delete** for a teacher who has left. Deleting keeps the attendance, marks and homework they entered.
4. Open **Attendance**, **Exams & marks**, **Report cards** and **Monthly fees** exactly as a teacher does (see below).
5. Open **Notice board** to publish an announcement. Only the admin can publish notices.

## 5. Teacher workflow

1. **Attendance**: choose the class (and change the date if needed). The register appears with a status button for each student. Click a student's status to switch it between **Present** and **Absent**; each click is saved at once. A student who is **Not marked** becomes Present on the first click. On a new day, **Mark everyone not yet marked as Present** marks the whole class present, and you then click only the absent students.
2. **Exams & marks**: choose the class, then choose **1. Half Yearly** or **2. Annual**. A grid appears with one row per student and one box per subject, each out of 100. Type the marks and select **Save marks**. Saving again corrects marks instead of duplicating them. You never create an exam: the class's exam is created automatically the first time its marks are saved.
3. **Report cards**: choose the class, the student and **1. Half Yearly** or **2. Annual**. The report card shows the marks with letter grades (A+ to F), the GPA, the position in class and the year's attendance. Select **Print report card** to print it, or choose "Save as PDF" in the print dialog.
4. **H.W / Assignment**: choose the class, choose the subject, write a title and the details, and select **Send to class**. Only a teacher can send homework. The class's previous assignments are listed underneath.
5. **Monthly fees**: choose the class, then the student. Click any month to switch it between Paid and Unpaid.
6. **Notice board**: read the school's notices. Teachers cannot publish notices.

In this project version, a teacher can access all classes. Assigned-class restrictions are a documented future improvement.

## 6. Student workflow

Sign in with the demo student account (`student` / `Student123!`) or with a generated login ID. The student has six read-only pages:

- **Dashboard**: name, student ID, login ID, roll, parents' names, date of birth, guardian phone, and attendance percentage.
- **Attendance**: every recorded day with its weekday and status, plus totals.
- **Result**: choose **1. Half Yearly** or **2. Annual**, then see each subject's mark, the highest mark in the class for that subject, the total, and the position in class.
- **Report card**: choose the exam to see the student's own report card, with grades, GPA and attendance, and select **Print report card**.
- **H.W / Assignment**: assignments from the teacher, for this student's class only. Each shows its subject above the title.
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
