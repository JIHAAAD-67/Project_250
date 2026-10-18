# Testing Plan

## 1. Test approach

The project includes unit tests for the progress calculation and HTTP integration tests for health checks, authentication, role restrictions, the student data boundary, and basic class creation. All tests use a temporary database file so normal development data is not modified.

Run from the project root:

```powershell
go test ./...
```

To see each test name:

```powershell
go test -v ./...
```

## 2. Automated test coverage

| Test | Expected result |
|---|---|
| `TestCalculateFlagsLowAttendanceAndMarks` | 17/25 attendance produces 68%; average marks of 35, 38, and 32 produces 35%; both reasons are returned. |
| `TestCalculateDoesNotFlagMissingData` | No recorded days or marks produces `Insufficient data`, not a warning. |
| `TestCalculateOnTrack` | 90% attendance and an 75% average produces `On track`. |
| `TestHealthEndpoint` | Health endpoint returns HTTP 200. |
| `TestPrivateRouteRequiresLogin` | An unauthenticated student-list request returns HTTP 401. |
| `TestStudentCannotCreateAnotherStudent` | A student posting to student creation receives HTTP 403. |
| `TestStudentOnlySeesOwnProfileAndResults` | The demo student receives only STU-001's profile and results. |
| `TestAdminCanCreateClass` | An administrator can create a valid class and receives HTTP 201. |
| `TestLoginRejectsWrongPassword` | Invalid credentials receive HTTP 401. |
| `TestDashboardAndProgressReportLoad` | Dashboard and progress endpoints respond and the seeded student's 68% attendance / 35% average are calculated correctly. |
| `TestTeacherCanSaveAndUpdateAttendance` | A teacher can record attendance and change the same student's status for the same date without creating a duplicate. |
| `TestMarksValidationAndSave` | Marks greater than full marks are rejected; valid marks can be saved. |
| `TestAdminCreatesStudentAndLinkedLogin` | An admin-created student receives a linked login and can sign in to see their own profile. |
| `TestOpenCreatesAndPreservesDemoData` | The schema and fictional demo data are created once and remain stable on a second database open. |

## 3. Manual system tests

Run the app and use the browser to complete these checks. Record the actual result/date as part of the final report after you perform them on your machine.

| ID | Action | Expected result | Actual result |
|---|---|---|---|
| MT-01 | Open `/api/health` | JSON says status is `ok`. | To be recorded |
| MT-02 | Sign in with wrong password | Login is rejected and no dashboard appears. | To be recorded |
| MT-03 | Sign in as admin and create a student | Profile appears in the student table and remains after restart. | To be recorded |
| MT-04 | Create a duplicate student code | The request is rejected with a useful error. | To be recorded |
| MT-05 | Create a duplicate roll in the same class | The request is rejected. | To be recorded |
| MT-06 | Mark attendance for a class/date | Saved states appear when the register reloads. | To be recorded |
| MT-07 | Save attendance a second time for the same date | Existing records update; duplicates are not created. | To be recorded |
| MT-08 | Enter marks greater than full marks | API rejects them. | To be recorded |
| MT-09 | View STU-001 support report | Example shows 68% attendance and 35% average, with both reasons. | To be recorded |
| MT-10 | Sign in as a student | Only own profile, attendance, results, progress, and notices are available. | To be recorded |
| MT-11 | As a student, try `POST /api/classes` manually | Backend returns HTTP 403. | To be recorded |
| MT-12 | Publish a notice as teacher | Notice appears in the notice board for all signed-in roles. | To be recorded |
| MT-13 | Stop and restart Go | Existing database data remains. | To be recorded |
| MT-14 | Open app on a narrow browser width | Menu and forms remain usable without losing essential controls. | To be recorded |

## 4. Input validation and edge cases

- Empty required student fields.
- Duplicate username, student code, class combination, and class roll.
- Invalid date format.
- Negative attendance student ID.
- Invalid attendance status.
- Negative marks, marks over full marks, and zero full marks.
- Marks for a student in a different class from the exam.
- Student account with no linked student profile (unexpected setup case).
- Student with no attendance or marks (should show insufficient data).

## 5. Test data and privacy

Seeded names and results are fictional. Integration tests create an isolated temporary database. Do not use real student data as test input.

## 6. Validation status

The calculation unit tests can run without the database driver. The complete integration suite requires Go to download the modules in `go.mod` (or have them in the module cache). Before submission, run `go test -v ./...` on the project machine and record the actual results in the report. Do not mark tests as passed until you have run them.
