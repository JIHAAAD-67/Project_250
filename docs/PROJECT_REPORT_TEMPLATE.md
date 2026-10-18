# Project Report: ShikkhaSetu

> Complete the group, course, semester, teacher, and submission details. Replace the test-result placeholders with the results you actually observe on your project machine. Do not submit this template unchanged.

## Cover page

**Project title:** ShikkhaSetu — School Management and Student Progress Monitoring System  
**Course:** Project Work II  
**Submitted to:** [Instructor name]  
**Submitted by:** [Group members, student IDs]  
**Department:** [Department and institution]  
**Submission date:** [Date]

## Abstract

ShikkhaSetu is a browser-based school management application developed with a Go backend, HTML/CSS/JavaScript frontend, and SQLite database. It manages student profiles, classes, subjects, daily attendance, examination marks, and school notices. A transparent Student Support Indicator calculates attendance and average marks from recorded data and reports why a student's values fall below the project's sample thresholds. The project demonstrates HTTP request handling, relational database design, data validation, role-based authorization, and basic software testing. Its scope is limited to a local coursework demonstration and does not claim to be production-ready for a real school.

## 1. Introduction

Describe the need to keep core student records organized. Explain that the application combines selected records and makes simple academic summaries easier to review. Avoid claiming the system has been evaluated by a real school unless that evaluation actually occurred.

## 2. Problem statement

Student details, attendance, exam results, and notices can be maintained in separate places. A small unified application can reduce repeated manual lookup and provide one consistent view of the information entered into it.

## 3. Objectives

Use the objectives in `REQUIREMENTS.md`, and tailor them to what the submitted version actually implements.

## 4. Scope and users

Describe the Admin, Teacher, and Student roles. List the features in the completed version and the features intentionally excluded, such as fees, payroll, and teacher assignment management.

## 5. Tools and technologies

| Technology | Usage |
|---|---|
| Go | HTTP server, authorization, validation, calculations, and SQL access |
| HTML | Frontend structure and forms |
| CSS | Layout, visual design, and responsive styling |
| JavaScript | Frontend interaction and JSON API calls |
| SQLite | Persistent relational data |
| bcrypt | Password hashing |
| Go `testing` | Automated unit and integration tests |

## 6. System analysis and design

Include and explain the following diagrams from the documentation:

- System architecture (`ARCHITECTURE.md`).
- Entity-relationship diagram (`DATABASE.md`).
- Use-case diagram or a role-capability table (draw one using the final feature scope).
- Optional activity diagram for attendance or student registration.

## 7. Database design

Describe each table and the key relationships. Explain at least one primary key, one foreign key, one uniqueness constraint, and one check constraint using the actual schema.

## 8. Implementation

Describe how the app starts, how users sign in, how a Go handler processes a request, and how SQL writes are stored. Include selected screenshots of your own running system, not mockups. For each screenshot, add a short caption describing the action being demonstrated.

Suggested subsections:

1. Login and roles.
2. Student/class/subject setup.
3. Attendance entry.
4. Examination and marks entry.
5. Student progress report.
6. Notice board.

## 9. Algorithm and calculations

Explain the Student Support Indicator in pseudocode:

```text
If attendance records exist:
    attendance percentage = (present + late) / recorded days * 100
If marks exist:
    average mark = average of the recorded subject-mark percentages
If attendance percentage < 75 or average mark < 40:
    status = "Needs attention" and list each triggered reason
Else if neither measure has data:
    status = "Insufficient data"
Else:
    status = "On track"
```

Explain that the thresholds are example project rules. Missing measures do not automatically cause a failing status.

## 10. Testing and results

Add the date you ran `go test -v ./...`, quote the real pass/fail summary, and complete the manual test table in `TESTING.md`. Include at least one valid scenario and one invalid-input scenario. Do not state that a test passed until you have observed it pass.

## 11. Limitations

At minimum, disclose that this is a local, single-instance coursework system; teacher access is not restricted to assigned classes; sessions are in memory; there is no password-reset workflow; and the sample credentials are not for production. Add any limitations you discovered during testing.

## 12. Future work

Potential additions include per-class teacher assignments, durable sessions, HTTPS deployment, password recovery, audit history, exports, more detailed reporting, and carefully tested backup/restore workflows.

## 13. Conclusion

Summarize what was built and which course concepts it demonstrates. Keep the conclusion aligned with the verified implementation and actual tests.

## References

List the documentation pages you actually consulted (for example, the official Go `net/http` package documentation, official `database/sql` documentation, SQLite documentation, and bcrypt package documentation). Use the citation style required by the instructor.

## Appendix

Include selected API request examples, test cases, and the commands used to run the application. Do not include real students' personal information or actual passwords.
