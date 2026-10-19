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
| `TestDashboardLoadsForStaffAndStudent` | The staff dashboard counts 6 students and 5 classes; the student dashboard shows STD-00001 in Class 4 with 68% attendance and an average of 38.5 over 8 subject marks. |
| `TestTeacherCanSaveAndUpdateAttendance` | A teacher can record attendance and change the same student's status for the same date without creating a duplicate. |
| `TestMarksValidationAndSave` | The mark sheet has 4 students by 4 subjects; a mark of 101 is rejected, 88 is saved into the right box, and a student cannot open the sheet. |
| `TestAdminCreatesStudentAndLinkedLogin` | Registration returns the generated STD-00007 and std00007, and the student can sign in with that login ID to see their own profile. |
| `TestOpenCreatesAndPreservesDemoData` | The schema and fictional demo data are created once and remain stable on a second database open. |
| `TestOpenRepairsStaleDemoPasswordHash` | A demo account whose stored hash no longer matches the documented password is repaired on startup. |
| `TestLoginLocksOutAfterRepeatedFailures` | Five wrong passwords for one username lock it, and even the correct password then returns HTTP 429. |
| `TestSuccessfulLoginClearsEarlierFailures` | A correct password resets the failure counter, so ordinary typos never build up to a lockout. |
| `TestSessionSurvivesServerRestart` | A cookie issued before the database is closed and reopened still works afterwards. |
| `TestDeletingStudentRevokesTheirSession` | Deleting an account immediately invalidates the cookie that account was using. |
| `TestExpiredSessionsAreRejectedAndCleanedUp` | An expired session is refused, and the clean-up routine deletes the row. |
| `TestLogoutRemovesTheSessionRow` | Logging out deletes the session row, so the old cookie cannot be reused. |
| `TestStudentIDIsGeneratedInSequence` | After six seeded students the next registrations receive STD-00007/std00007 and STD-00008/std00008, and each login works. |
| `TestRegistrationRequiresGuardianDetails` | Registering without the parents' names or guardian phone returns HTTP 400. |
| `TestMyResultShowsClassHighestAndPosition` | The demo student totals 141/400 in the half yearly exam, is 4th of 4, and the class highests are 95, 88, 91 and 93. |
| `TestMyResultRejectsAnUnknownExamType` | Any exam type other than half yearly or annual returns HTTP 400. |
| `TestAnnualResultDiffersFromHalfYearly` | Switching the selector really changes the data: 141 for half yearly against 167 for annual. |
| `TestClassesRunFromOneToFive` | The class list is exactly Class 1 to Class 5. |
| `TestTeachersCannotCreateExams` | A request to create an exam is refused and no exam is added. |
| `TestFirstSaveCreatesTheExam` | Saving the first Annual marks for Class 5 creates its Annual Examination automatically. |
| `TestOnlyAdminCanPublishNotices` | A teacher and a student receive HTTP 403 when posting a notice, the admin receives 201, and both other roles can still read the board. |
| `TestOnlyTeacherCanSendHomework` | An admin and a student receive HTTP 403 when sending homework; the teacher receives 201. |
| `TestStudentSeesOnlyTheirOwnClassHomework` | An assignment written for another class never appears in a student's list. |
| `TestFeeStatusVisibleToStudentAndChangeableByStaff` | A student receives twelve months and cannot change them; a teacher can, and the change is visible to the student. |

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
