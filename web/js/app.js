const state = {
    user: null,
    page: "overview",
    editingStudent: null,
    // Every page starts with "Choose the class" or "Choose the exam" selected
    // and shows no data until a choice is made, so all of these start empty
    // and are cleared again whenever a page is opened (see resetSelections).
    attendanceClassID: "",
    attendanceDate: todayISO(),
    examClassID: "",
    examType: "",
    resultExamType: "",
    feesClassID: "",
    feesStudentID: "",
    homeworkClassID: "",
    studentsClassID: "",
    reportClassID: "",
    reportStudentID: "",
    reportExamType: "",
    // The two generated IDs from the latest registration, shown in a panel.
    lastRegistration: null,
    // The login given to the latest teacher, shown in a panel on Teachers.
    lastTeacher: null
};

const pageDetails = {
    overview: ["SCHOOL WORKSPACE", "Overview", "A clear view of what's happening at school."],
    students: ["STUDENT DIRECTORY", "Students", "Manage student profiles and student login accounts."],
    teachers: ["STAFF DIRECTORY", "Teachers", "Register teachers and manage their login accounts."],
    classes: ["ACADEMIC SETUP", "Classes & subjects", "Organize the classes and subjects used across the school."],
    attendance: ["DAILY REGISTER", "Attendance", "Record attendance and review previous records."],
    exams: ["ACADEMIC RECORDS", "Exams & marks", "Choose a class and an exam, then enter every student's marks."],
    results: ["MY ACADEMICS", "My results", "Review your own examination results."],
    reportcard: ["ACADEMIC RECORDS", "Report cards", "Choose a student and an exam, then print the report card."],
    notices: ["SCHOOL UPDATES", "Notice board", "Read the latest announcements from the school."],
    homework: ["CLASS WORK", "H.W / Assignment", "Assignments written by a class teacher."],
    fees: ["ACCOUNTS", "Monthly fee status", "Track which months have been paid."]
};

// A student sees read-only versions of these pages, so the headings are
// reworded for them rather than saying "record" or "manage".
const studentPageDetails = {
    overview: ["MY DASHBOARD", "Dashboard", "Your profile and attendance at a glance."],
    attendance: ["MY ATTENDANCE", "Attendance", "Your attendance status for every recorded day."],
    results: ["MY ACADEMICS", "Result", "Pick an exam to see your marks and class position."],
    reportcard: ["MY ACADEMICS", "Report card", "Your printable report card with grades and GPA."],
    homework: ["CLASS WORK", "H.W / Assignment", "Assignments from your class teacher."],
    fees: ["ACCOUNTS", "Monthly fee", "Your fee status for each month of the year."],
    notices: ["SCHOOL UPDATES", "Notice", "Announcements from the school administration."]
};

const navByRole = {
    admin: [
        ["overview", "◫", "Overview"], ["students", "♙", "Students"],
        ["teachers", "♗", "Teachers"],
        ["classes", "▦", "Classes & subjects"], ["attendance", "✓", "Attendance"],
        ["exams", "▤", "Exams & marks"], ["reportcard", "▣", "Report cards"],
        ["fees", "◧", "Monthly fees"],
        ["notices", "◉", "Notice board"]
    ],
    teacher: [
        ["overview", "◫", "Overview"], ["attendance", "✓", "Attendance"],
        ["exams", "▤", "Exams & marks"], ["reportcard", "▣", "Report cards"],
        ["homework", "✎", "H.W / Assignment"],
        ["fees", "◧", "Monthly fees"],
        ["notices", "◉", "Notice board"]
    ],
    student: [
        ["overview", "◫", "Dashboard"], ["attendance", "✓", "Attendance"],
        ["results", "▤", "Result"], ["reportcard", "▣", "Report card"],
        ["homework", "✎", "H.W / Assignment"], ["fees", "◧", "Monthly fee"],
        ["notices", "◉", "Notice"]
    ]
};

const demoAccounts = {
    admin: { username: "admin", password: "Admin123!" },
    teacher: { username: "teacher", password: "Teacher123!" },
    student: { username: "student", password: "Student123!" }
};

const byId = (id) => document.getElementById(id);
const view = byId("view");

function escapeHTML(value) {
    return String(value ?? "").replace(/[&<>"']/g, (character) => ({
        "&": "&amp;", "<": "&lt;", ">": "&gt;", '"': "&quot;", "'": "&#39;"
    })[character]);
}

function safeNumber(value, digits = 1) {
    return Number.isFinite(Number(value)) ? Number(value).toFixed(digits) : "—";
}

async function api(path, options = {}) {
    const config = { ...options, credentials: "same-origin", headers: { ...(options.headers || {}) } };
    if (options.body !== undefined) {
        config.headers["Content-Type"] = "application/json";
    }
    const response = await fetch(path, config);
    let payload = {};
    try {
        payload = await response.json();
    } catch (_) {
        payload = {};
    }
    if (!response.ok) {
        const error = new Error(payload.message || `Request failed (${response.status})`);
        error.status = response.status;
        throw error;
    }
    return payload;
}

function showFlash(message, type = "success") {
    const element = byId("flash-message");
    element.textContent = message;
    element.className = `flash-message ${type}`;
    element.hidden = false;
    window.clearTimeout(showFlash.timer);
    showFlash.timer = window.setTimeout(() => { element.hidden = true; }, 5000);
}

function initials(name) {
    return String(name || "S").trim().split(/\s+/).slice(0, 2).map((part) => part.charAt(0).toUpperCase()).join("") || "S";
}

function todayISO() {
    const date = new Date();
    const offset = date.getTimezoneOffset();
    return new Date(date.getTime() - offset * 60000).toISOString().slice(0, 10);
}

function prettyDate(value) {
    if (!value) return "—";
    const date = new Date(`${value.slice(0, 10)}T00:00:00`);
    return Number.isNaN(date.getTime()) ? value : date.toLocaleDateString(undefined, { day: "numeric", month: "short", year: "numeric" });
}

function showLogin() {
    byId("login-screen").hidden = false;
    byId("app").hidden = true;
    byId("login-error").textContent = "";
}

function showApp(user) {
    state.user = user;
    byId("login-screen").hidden = true;
    byId("app").hidden = false;
    byId("profile-name").textContent = user.full_name;
    byId("profile-role").textContent = user.role;
    byId("profile-avatar").textContent = initials(user.full_name);
    byId("topbar-avatar").textContent = initials(user.full_name);
    renderNavigation();
    checkBackend();
    navigate("overview");
}

function renderNavigation() {
    const links = navByRole[state.user.role] || navByRole.student;
    byId("main-nav").innerHTML = links.map(([page, icon, label]) => `
        <button type="button" class="nav-link ${page === state.page ? "active" : ""}" data-page="${page}">
            <span class="nav-icon" aria-hidden="true">${icon}</span><span>${label}</span>
        </button>
    `).join("");
    byId("main-nav").querySelectorAll("[data-page]").forEach((button) => {
        button.addEventListener("click", () => navigate(button.dataset.page));
    });
}

function navigate(page) {
    const allowedPages = (navByRole[state.user?.role] || []).map((item) => item[0]);
    if (!allowedPages.includes(page)) page = "overview";
    // Opening a page always starts again from "Choose the class" / "Choose the exam".
    resetSelections();
    state.page = page;
    const detail = (state.user?.role === "student" && studentPageDetails[page]) || pageDetails[page] || pageDetails.overview;
    byId("page-eyebrow").textContent = detail[0];
    byId("page-title").textContent = detail[1];
    byId("page-subtitle").textContent = detail[2];
    renderNavigation();
    renderCurrentPage().catch(handlePageError);
}

async function renderCurrentPage() {
    if (state.page === "overview") return renderOverview();
    if (state.page === "students") return renderStudents();
    if (state.page === "teachers") return renderTeachers();
    if (state.page === "classes") return renderClasses();
    if (state.page === "attendance") return renderAttendance();
    if (state.page === "exams") return renderExams();
    if (state.page === "results") return renderResults();
    if (state.page === "reportcard") return renderReportCard();
    if (state.page === "notices") return renderNotices();
    if (state.page === "homework") return renderHomework();
    if (state.page === "fees") return renderFees();
}

function handlePageError(error) {
    if (error.status === 401) {
        showLogin();
        return;
    }
    view.innerHTML = `<div class="panel empty-state"><strong>We couldn't load this section.</strong>${escapeHTML(error.message || "Please try again.")}<div style="margin-top:14px"><button class="button secondary" id="retry-page" type="button">Try again</button></div></div>`;
    byId("retry-page")?.addEventListener("click", () => renderCurrentPage().catch(handlePageError));
}

async function checkBackend() {
    const pill = byId("backend-status");
    try {
        const result = await api("/api/health");
        pill.textContent = result.status === "ok" ? "Backend connected" : "Backend issue";
        pill.className = `status-pill ${result.status === "ok" ? "connected" : "error"}`;
    } catch (_) {
        pill.textContent = "Backend offline";
        pill.className = "status-pill error";
    }
}

function emptyState(title, message) {
    return `<div class="empty-state"><strong>${escapeHTML(title)}</strong>${escapeHTML(message)}</div>`;
}

function tableShell(headers, rows, emptyTitle = "No records yet", emptyMessage = "Records will appear here when they are added.") {
    if (!rows.length) return emptyState(emptyTitle, emptyMessage);
    return `<div class="table-wrap"><table><thead><tr>${headers.map((head) => `<th>${head}</th>`).join("")}</tr></thead><tbody>${rows.join("")}</tbody></table></div>`;
}

function statCard(label, value, footnote, icon) {
    return `<article class="stat-card"><div class="stat-top"><p>${escapeHTML(label)}</p><span class="stat-icon" aria-hidden="true">${icon}</span></div><h2>${escapeHTML(value)}</h2><small>${escapeHTML(footnote)}</small></article>`;
}

// ---- Drop-down helpers -------------------------------------------------------
// Every page that needs a class or an exam starts with "Choose the class" or
// "Choose the exam" selected and shows no data until a real choice is made.
// The placeholder is disabled so it cannot be picked again, and there is never
// an "All classes" option.

function classSelect(id, classes, selectedID) {
    const options = classes.map((item) => `<option value="${item.id}" ${String(item.id) === String(selectedID) ? "selected" : ""}>${escapeHTML(item.name)} \u00b7 Section ${escapeHTML(item.section)}</option>`).join("");
    return `<select id="${id}" required><option value="" disabled ${selectedID ? "" : "selected"}>Choose the class</option>${options}</select>`;
}

function examSelect(id, selectedType) {
    const option = (value, label) => `<option value="${value}" ${selectedType === value ? "selected" : ""}>${label}</option>`;
    return `<select id="${id}" required><option value="" disabled ${selectedType ? "" : "selected"}>Choose the exam</option>${option("half_yearly", "1. Half Yearly")}${option("annual", "2. Annual")}</select>`;
}

// Opening any page starts again from the placeholders, so no class data is
// shown until the user chooses.
function resetSelections() {
    Object.assign(state, {
        editingStudent: null, attendanceClassID: "", attendanceDate: todayISO(),
        examClassID: "", examType: "", resultExamType: "",
        feesClassID: "", feesStudentID: "", homeworkClassID: "", studentsClassID: "",
        reportClassID: "", reportStudentID: "", reportExamType: "",
        lastRegistration: null, lastTeacher: null
    });
}

async function renderOverview() {
    const dashboard = await api("/api/dashboard");
    const noticesData = await api("/api/notices");
    const recentNotices = noticesData.notices.slice(0, 3);

    if (state.user.role === "student") {
        const item = dashboard.student_progress;
        const profile = dashboard.profile;
        const attendance = item?.attendance_percent == null ? "\u2014" : `${safeNumber(item.attendance_percent)}%`;
        // One row of the profile card. Everything is escaped, and a missing
        // value becomes a dash rather than an empty gap.
        const row = (label, value) => `<div class="profile-row"><span>${escapeHTML(label)}</span><strong>${escapeHTML(value || "\u2014")}</strong></div>`;
        view.innerHTML = `
            <div class="stats-grid">
                ${statCard("My attendance", attendance, `${item?.attendance_records ?? 0} recorded days`, "\u2713")}
                ${statCard("My class", profile ? `${profile.class_name} ${profile.section}` : "\u2014", profile ? `Roll number ${profile.roll_number}` : "Not linked yet", "\u25a6")}
                ${statCard("Student ID", profile?.student_code || "\u2014", profile?.username ? `Login ID ${profile.username}` : "", "\u25eb")}
            </div>
            <div class="content-grid">
                <section class="panel">
                    <div class="panel-heading"><h2>My profile</h2><span class="badge blue">${escapeHTML(profile?.student_code || "No ID")}</span></div>
                    <div class="profile-list">
                        ${row("Student name", profile?.full_name)}
                        ${row("Student ID", profile?.student_code)}
                        ${row("Class roll", profile ? String(profile.roll_number) : "")}
                        ${row("Father's name", profile?.father_name)}
                        ${row("Mother's name", profile?.mother_name)}
                        ${row("Date of birth", profile?.date_of_birth ? prettyDate(profile.date_of_birth) : "")}
                        ${row("Guardian phone", profile?.guardian_phone)}
                        ${row("Attendance", attendance)}
                    </div>
                </section>
                <section class="panel"><div class="panel-heading"><h2>Latest notices</h2></div>${renderNoticeRows(recentNotices)}</section>
            </div>`;
        return;
    }

    const isAdmin = state.user.role === "admin";
    view.innerHTML = `
        <div class="stats-grid">
            ${statCard("Total students", dashboard.total_students, "Student profiles in the system", "\u2659")}
            ${statCard("Teachers", dashboard.total_teachers, "Teacher login accounts", "\u2667")}
            ${statCard("Classes", dashboard.total_classes, "Class 1 to Class 5", "\u25a6")}
            ${statCard("Today's attendance", `${safeNumber(dashboard.attendance_today_percent)}%`, "Present or late among recorded students", "\u2713")}
        </div>
        <div class="content-grid">
            <section class="panel"><div class="panel-heading"><h2>Latest notices</h2><button class="button ghost small" data-go="notices">View all</button></div>${renderNoticeRows(recentNotices)}</section>
            <section class="panel"><div class="panel-heading"><h2>Quick actions</h2></div><div class="toolbar-actions">
                ${isAdmin ? `<button class="button primary" data-go="students">Register a student</button><button class="button secondary" data-go="notices">Publish a notice</button>` : `<button class="button primary" data-go="homework">Send homework</button>`}
                <button class="button secondary" data-go="attendance">Record attendance</button>
                <button class="button secondary" data-go="exams">Enter marks</button>
                <button class="button secondary" data-go="fees">Monthly fees</button>
            </div></section>
        </div>`;
    view.querySelectorAll("[data-go]").forEach((button) => button.addEventListener("click", () => navigate(button.dataset.go)));
}

function renderNoticeRows(notices) {
    if (!notices.length) return emptyState("No notices yet", "Published school announcements will appear here.");
    return `<div class="notice-list">${notices.map((notice) => `
        <div class="notice-row"><span class="notice-mark"></span><div><strong>${escapeHTML(notice.title)}</strong>
            <p>${escapeHTML(notice.body)}</p><small class="notice-meta">${escapeHTML(notice.created_by)} · ${escapeHTML(notice.created_at)}</small>
        </div></div>`).join("")}</div>`;
}

async function renderStudents() {
    if (state.user.role !== "admin") throw new Error("Only administrators can manage student profiles.");
    const classes = (await api("/api/classes")).classes;
    // The directory loads only after a class is chosen.
    const students = state.studentsClassID ? (await api(`/api/students?class_id=${encodeURIComponent(state.studentsClassID)}`)).students : [];
    const editing = state.editingStudent;
    const done = state.lastRegistration;

    // Shown straight after a registration, so the admin can pass both
    // generated values on to the student.
    const donePanel = done ? `
        <section class="panel registration-done">
            <div class="panel-heading"><h2>Student registered: ${escapeHTML(done.name)}</h2><span class="badge green">Saved</span></div>
            <div class="id-cards">
                <div class="id-card"><span>Student ID</span><strong>${escapeHTML(done.studentID)}</strong></div>
                <div class="id-card"><span>Student login ID</span><strong>${escapeHTML(done.loginID)}</strong></div>
            </div>
            <p class="tiny muted">The student signs in with the login ID and the password you chose. Both IDs were generated automatically.</p>
        </section>` : "";

    const studentRows = students.map((item) => `<tr>
        <td><strong>${escapeHTML(item.student_code)}</strong><span class="table-subtext">Login: ${escapeHTML(item.username || "none")}</span></td>
        <td>${escapeHTML(item.full_name)}</td><td>${item.roll_number}</td>
        <td>${escapeHTML(item.father_name || "\u2014")}<span class="table-subtext">${escapeHTML(item.mother_name || "")}</span></td>
        <td>${escapeHTML(item.guardian_phone || "\u2014")}<span class="table-subtext">${escapeHTML(item.date_of_birth || "")}</span></td>
        <td><div class="table-actions"><button class="button ghost small" data-edit-student="${item.id}">Edit</button>${item.username ? `<button class="button ghost small" data-reset-password="${item.id}">Reset password</button>` : ""}<button class="button danger small" data-delete-student="${item.id}">Delete</button></div></td>
    </tr>`);

    view.innerHTML = `${donePanel}
        <section class="panel form-panel"><div class="panel-heading"><h2>${editing ? "Edit student" : "Register a student"}</h2>${editing ? `<button type="button" class="button ghost small" id="cancel-edit">Cancel edit</button>` : ""}</div>
            <form id="student-form">
                <div class="form-grid">
                    <label>Student ID<input value="${escapeHTML(editing?.student_code || "Generated automatically")}" disabled></label>
                    <label>Student login ID<input value="${escapeHTML(editing?.username || "Generated automatically")}" disabled></label>
                    <label>Full name<input name="full_name" required maxlength="120" placeholder="Student full name" value="${escapeHTML(editing?.full_name || "")}"></label>
                    <label>Class${classSelect("student-class", classes, editing?.class_id || "")}</label>
                    <label>Roll number<input name="roll_number" type="number" min="1" required value="${editing?.roll_number ?? ""}" placeholder="1"></label>
                    <label>Date of birth<input name="date_of_birth" type="date" value="${escapeHTML(editing?.date_of_birth || "")}"></label>
                    <label>Father's name<input name="father_name" required maxlength="120" placeholder="Father's full name" value="${escapeHTML(editing?.father_name || "")}"></label>
                    <label>Mother's name<input name="mother_name" required maxlength="120" placeholder="Mother's full name" value="${escapeHTML(editing?.mother_name || "")}"></label>
                    <label>Guardian phone<input name="guardian_phone" required maxlength="30" placeholder="01XXXXXXXXX" value="${escapeHTML(editing?.guardian_phone || "")}"></label>
                    ${editing ? "" : `<label>Initial password<input name="password" type="password" required minlength="8" placeholder="At least 8 characters"></label>`}
                </div>
                <div class="form-actions"><button class="button primary" type="submit">${editing ? "Save changes" : "Register student"}</button></div>
                <p class="tiny muted">Deleting a student also removes the linked login, attendance records, and exam marks from this local demo database.</p>
            </form>
        </section>
        <section class="panel">
            <div class="panel-heading"><h2>Student directory</h2>${state.studentsClassID ? `<span class="badge blue" id="student-count">${students.length} students</span>` : ""}</div>
            <div class="filter-row">
                <label>Class${classSelect("directory-class", classes, state.studentsClassID)}</label>
                ${state.studentsClassID ? `<label>Search<input id="student-search" type="search" placeholder="Name, ID, parent or phone" aria-label="Search students"></label>` : ""}
            </div>
            ${state.studentsClassID
                ? tableShell(["Student ID / Login", "Student name", "Roll", "Parents", "Guardian phone", "Actions"], studentRows, "No students in this class", "Register a student in this class using the form above.")
                : emptyState("Choose the class", "The students of a class appear here once you choose it.")}
        </section>`;

    wireStudentPage(students);
}

// The event handlers for the Students page, kept apart from the markup above.
function wireStudentPage(students) {
    byId("directory-class").addEventListener("change", (event) => {
        state.studentsClassID = event.target.value;
        renderStudents().catch(handlePageError);
    });

    byId("student-search")?.addEventListener("input", (event) => {
        const term = event.target.value.trim().toLowerCase();
        const tableBody = view.querySelector("tbody");

        const rows = tableBody
            ? [...tableBody.querySelectorAll("tr:not(#no-search-results)")]
            : [];

        let shown = 0;

        rows.forEach((row) => {
            const matches = row.textContent.toLowerCase().includes(term);
            row.hidden = !matches;

            if (matches) shown++;
        });

        const counter = byId("student-count");

        if (counter) {
            counter.textContent = term
                ? `${shown} of ${students.length} shown`
                : `${students.length} students`;
        }

        if (!tableBody) return;

        let emptyRow = byId("no-search-results");

        if (shown === 0 && term) {
            if (!emptyRow) {
                emptyRow = document.createElement("tr");
                emptyRow.id = "no-search-results";

                const cell = document.createElement("td");
                cell.colSpan = 6;
                cell.textContent = "No matching students. Try another search.";
                cell.style.textAlign = "center";
                cell.style.padding = "24px";

                emptyRow.appendChild(cell);
                tableBody.appendChild(emptyRow);
            }
        } else if (emptyRow) {
            emptyRow.remove();
        }
    });

    

    byId("student-form").addEventListener("submit", async (event) => {
        event.preventDefault();
        const form = new FormData(event.currentTarget);
        const classID = byId("student-class").value;
        if (!classID) { showFlash("Choose the class for this student.", "error"); return; }
        // No student ID and no login ID are sent: the server generates both.
        const payload = {
            full_name: form.get("full_name"),
            roll_number: Number(form.get("roll_number")), class_id: Number(classID),
            date_of_birth: form.get("date_of_birth") || "",
            father_name: form.get("father_name"), mother_name: form.get("mother_name"),
            guardian_phone: form.get("guardian_phone")
        };
        try {
            if (state.editingStudent) {
                await api(`/api/students/${state.editingStudent.id}`, { method: "PUT", body: JSON.stringify(payload) });
                state.editingStudent = null;
                state.lastRegistration = null;
                showFlash("Student details updated.");
            } else {
                payload.password = form.get("password");
                const created = await api("/api/students", { method: "POST", body: JSON.stringify(payload) });
                // Keep both generated values on screen, and open the class the
                // student was added to so they appear in the directory below.
                state.lastRegistration = { name: payload.full_name, studentID: created.student_id, loginID: created.login_id };
                state.studentsClassID = classID;
                showFlash(created.message);
            }
            await renderStudents();
            window.scrollTo({ top: 0, behavior: "smooth" });
        } catch (error) { showFlash(error.message, "error"); }
    });

    byId("cancel-edit")?.addEventListener("click", () => { state.editingStudent = null; renderStudents().catch(handlePageError); });
    view.querySelectorAll("[data-edit-student]").forEach((button) => button.addEventListener("click", () => {
        state.editingStudent = students.find((item) => item.id === Number(button.dataset.editStudent)) || null;
        state.lastRegistration = null;
        renderStudents().catch(handlePageError);
        window.scrollTo({ top: 0, behavior: "smooth" });
    }));
    view.querySelectorAll("[data-reset-password]").forEach((button) => button.addEventListener("click", async () => {
        const student = students.find((item) => item.id === Number(button.dataset.resetPassword));
        if (!student) return;
        // A prompt keeps this in step with the delete confirmation below. The
        // admin has to read the new password out to the pupil anyway, so there
        // is nothing to gain by masking it here.
        const password = window.prompt(`New password for ${student.full_name} (login ${student.username || "none"}) - at least 8 characters.`);
        // Cancel returns null; an empty string is a real answer the server rejects.
        if (password === null) return;
        try {
            await api(`/api/students/${student.id}/password`, { method: "PUT", body: JSON.stringify({ password }) });
            showFlash(`Password reset. ${student.full_name} is signed out everywhere and can sign in with the new password.`);
        } catch (error) { showFlash(error.message, "error"); }
    }));
    view.querySelectorAll("[data-delete-student]").forEach((button) => button.addEventListener("click", async () => {
        const student = students.find((item) => item.id === Number(button.dataset.deleteStudent));
        if (!student || !window.confirm(`Delete ${student.full_name} and their linked records? This cannot be undone.`)) return;
        try {
            await api(`/api/students/${student.id}`, { method: "DELETE" });
            showFlash("Student and linked login deleted.");
            await renderStudents();
        } catch (error) { showFlash(error.message, "error"); }
    }));
};


// The teacher directory. Admin only: register a teacher and give them login
// credentials, reset a forgotten password, or remove a teacher who has left.
async function renderTeachers() {
    if (state.user.role !== "admin") throw new Error("Only administrators can manage teachers.");
    const { teachers } = await api("/api/teachers");
    const done = state.lastTeacher;
    const donePanel = done ? `
        <section class="panel registration-done">
            <div class="panel-heading"><h2>Teacher registered: ${escapeHTML(done.full_name)}</h2><span class="badge green">Saved</span></div>
            <div class="id-cards">
                <div class="id-card"><span>Teacher username</span><strong>${escapeHTML(done.username)}</strong></div>
            </div>
            <p class="tiny muted">Give the teacher this username and the password you chose. They sign in on the usual sign-in page.</p>
        </section>` : "";
    const rows = teachers.map((item) => `<tr>
        <td><strong>${escapeHTML(item.full_name)}</strong></td>
        <td>${escapeHTML(item.username)}</td>
        <td>${escapeHTML((item.created_at || "").slice(0, 10))}</td>
        <td><div class="table-actions"><button class="button ghost small" data-reset-teacher="${item.id}">Reset password</button><button class="button danger small" data-delete-teacher="${item.id}">Delete</button></div></td>
    </tr>`);

    view.innerHTML = `${donePanel}
        <section class="panel form-panel"><div class="panel-heading"><h2>Register a teacher</h2></div>
            <form id="teacher-form">
                <div class="form-grid">
                    <label>Full name<input name="full_name" required maxlength="120" placeholder="Teacher full name"></label>
                    <label>Username<input name="username" required minlength="3" maxlength="30" placeholder="e.g. karim" autocomplete="off"></label>
                    <label>Initial password<input name="password" type="password" required minlength="8" placeholder="At least 8 characters" autocomplete="new-password"></label>
                </div>
                <div class="form-actions"><button class="button primary" type="submit">Register teacher</button></div>
                <p class="tiny muted">Usernames use lowercase letters, numbers, dots or underscores, and must not already be in use. Deleting a teacher keeps the attendance, marks and homework they entered.</p>
            </form>
        </section>
        <section class="panel">
            <div class="panel-heading"><h2>Teacher directory</h2><span class="badge blue">${teachers.length} ${teachers.length === 1 ? "teacher" : "teachers"}</span></div>
            ${tableShell(["Name", "Username", "Added", "Actions"], rows, "No teachers yet", "Register a teacher using the form above.")}
        </section>`;

    byId("teacher-form").addEventListener("submit", async (event) => {
        event.preventDefault();
        const form = new FormData(event.currentTarget);
        try {
            const created = await api("/api/teachers", { method: "POST", body: JSON.stringify({ full_name: form.get("full_name"), username: form.get("username"), password: form.get("password") }) });
            state.lastTeacher = created.teacher;
            showFlash(created.message);
            await renderTeachers();
            window.scrollTo({ top: 0, behavior: "smooth" });
        } catch (error) { showFlash(error.message, "error"); }
    });
    view.querySelectorAll("[data-reset-teacher]").forEach((button) => button.addEventListener("click", async () => {
        const teacher = teachers.find((item) => item.id === Number(button.dataset.resetTeacher));
        if (!teacher) return;
        const password = window.prompt(`New password for ${teacher.full_name} (username ${teacher.username}) - at least 8 characters.`);
        if (password === null) return;
        try {
            await api(`/api/teachers/${teacher.id}/password`, { method: "PUT", body: JSON.stringify({ password }) });
            showFlash(`Password reset. ${teacher.full_name} is signed out everywhere and can sign in with the new password.`);
        } catch (error) { showFlash(error.message, "error"); }
    }));
    view.querySelectorAll("[data-delete-teacher]").forEach((button) => button.addEventListener("click", async () => {
        const teacher = teachers.find((item) => item.id === Number(button.dataset.deleteTeacher));
        if (!teacher || !window.confirm(`Delete the account of ${teacher.full_name}? They will no longer be able to sign in. Attendance, marks and homework they entered are kept.`)) return;
        try {
            await api(`/api/teachers/${teacher.id}`, { method: "DELETE" });
            state.lastTeacher = null;
            showFlash("Teacher account deleted.");
            await renderTeachers();
        } catch (error) { showFlash(error.message, "error"); }
    }));
}

async function renderClasses() {
    if (state.user.role !== "admin") throw new Error("Only administrators can change academic setup.");
    const [classData, subjectData] = await Promise.all([api("/api/classes"), api("/api/subjects")]);
    const classRows = classData.classes.map((item) => `<tr><td><strong>${escapeHTML(item.name)}</strong></td><td>${escapeHTML(item.section)}</td><td>${item.academic_year}</td></tr>`);
    const subjectRows = subjectData.subjects.map((item) => `<tr><td><strong>${escapeHTML(item.code)}</strong></td><td>${escapeHTML(item.name)}</td></tr>`);
    view.innerHTML = `
        <div class="content-grid">
            <section class="panel"><div class="panel-heading"><h2>Add a class</h2><span class="badge blue">Academic setup</span></div>
                <form id="class-form" class="form-stack">
                    <label>Class name<select name="name" required>
                        <option value="" disabled selected>Choose the class</option>
                        ${["Class 1", "Class 2", "Class 3", "Class 4", "Class 5"].map((name) => `<option value="${name}">${name}</option>`).join("")}
                    </select></label>
                    <label>Section<select name="section" required>
                        <option value="" disabled selected>Choose the section</option>
                        ${["A", "B"].map((section) => `<option value="${section}">${section}</option>`).join("")}
                    </select></label>
                    <label>Academic year<select name="academic_year" required>
                        <option value="" disabled selected>Choose the year</option>
                        ${[-1, 0, 1].map((offset) => new Date().getFullYear() + offset).map((year) => `<option value="${year}">${year}</option>`).join("")}
                    </select></label>
                    <button class="button primary" type="submit">Create class</button>
                </form>
                <p class="tiny muted">Class name, section, and year together must be unique.</p>
            </section>
            <section class="panel"><div class="panel-heading"><h2>Add a subject</h2><span class="badge blue">Academic setup</span></div>
                <form id="subject-form" class="form-stack">
                    <label>Subject code<input name="code" required maxlength="20" placeholder="ICT"></label>
                    <label>Subject name<input name="name" required maxlength="100" placeholder="Information and Communication Technology"></label>
                    <button class="button primary" type="submit">Create subject</button>
                </form>
                <p class="tiny muted">The same subject can be used for marks in different classes.</p>
            </section>
        </div>
        <div class="content-grid">
            <section><div class="section-toolbar"><h2>Classes</h2><span class="badge blue">${classRows.length}</span></div>${tableShell(["Class", "Section", "Year"], classRows, "No classes", "Create a class above.")}</section>
            <section><div class="section-toolbar"><h2>Subjects</h2><span class="badge blue">${subjectRows.length}</span></div>${tableShell(["Code", "Subject"], subjectRows, "No subjects", "Create a subject above.")}</section>
        </div>`;
    byId("class-form").addEventListener("submit", async (event) => {
        event.preventDefault();
        const form = new FormData(event.currentTarget);
        try {
            await api("/api/classes", { method: "POST", body: JSON.stringify({ name: form.get("name"), section: form.get("section"), academic_year: Number(form.get("academic_year")) }) });
            showFlash("Class created."); await renderClasses();
        } catch (error) { showFlash(error.message, "error"); }
    });
    byId("subject-form").addEventListener("submit", async (event) => {
        event.preventDefault();
        const form = new FormData(event.currentTarget);
        try {
            await api("/api/subjects", { method: "POST", body: JSON.stringify({ code: form.get("code"), name: form.get("name") }) });
            showFlash("Subject created."); await renderClasses();
        } catch (error) { showFlash(error.message, "error"); }
    });
}

async function renderAttendance() {
    // ---- Student: every recorded day, newest first, read only ----
    if (state.user.role === "student") {
        const [attendanceData, dashboard] = await Promise.all([api("/api/attendance"), api("/api/dashboard")]);
        const records = attendanceData.records;
        const count = (status) => records.filter((record) => record.status === status).length;
        const percent = dashboard.student_progress?.attendance_percent;
        const badgeColour = { present: "green", late: "amber", absent: "red" };
        const rows = records.map((record) => {
            const weekday = new Date(`${record.date}T00:00:00`).toLocaleDateString(undefined, { weekday: "long" });
            return `<tr><td><strong>${prettyDate(record.date)}</strong></td><td>${escapeHTML(weekday)}</td>
                <td><span class="badge ${badgeColour[record.status] || "blue"}">${escapeHTML(record.status.charAt(0).toUpperCase() + record.status.slice(1))}</span></td></tr>`;
        });
        view.innerHTML = `
            <div class="stats-grid">
                ${statCard("Attendance", percent == null ? "\u2014" : `${safeNumber(percent)}%`, "Present and late count as attended", "\u2713")}
                ${statCard("Present", String(count("present")), "days", "\u25eb")}
                ${count("late") ? statCard("Late", String(count("late")), "days", "\u25f7") : ""}
                ${statCard("Absent", String(count("absent")), "days", "\u25a6")}
            </div>
            <section class="panel"><div class="panel-heading"><h2>My daily attendance</h2><span class="badge blue">${records.length} days</span></div>
                ${tableShell(["Date", "Day", "Status"], rows, "No attendance recorded yet", "Your daily attendance will appear here once your teacher records it.")}
            </section>`;
        return;
    }

    // ---- Teacher or admin: the register for one class on one day ----
    const classes = (await api("/api/classes")).classes;
    const filters = `
        <div class="filter-row">
            <label>Class${classSelect("attendance-class", classes, state.attendanceClassID)}</label>
            <label>Attendance date<input id="attendance-date" type="date" value="${escapeHTML(state.attendanceDate)}" required></label>
        </div>`;

    let register = emptyState("Choose the class", "The class register appears here once you choose a class.");
    let records = [];
    if (state.attendanceClassID) {
        records = (await api(`/api/attendance?date=${encodeURIComponent(state.attendanceDate)}&class_id=${encodeURIComponent(state.attendanceClassID)}`)).records;
        const rows = records.map((record) => `<tr><td><strong>${escapeHTML(record.full_name)}</strong><span class="table-subtext">${escapeHTML(record.student_code)}</span></td><td>${record.roll_number}</td>
            <td>${attendanceToggle(record)}</td></tr>`);
        register = `
            <p class="panel-description">Click a student's status to switch it between Present and Absent. Each click is saved straight away. A student who is not marked yet becomes Present on the first click.</p>
            <div class="attendance-summary" id="attendance-summary"></div>
            ${tableShell(["Student", "Roll", "Attendance status"], rows, "No students in this class", "Register students in this class first.")}
            <div class="form-actions"><button class="button primary" id="mark-all-present" type="button" ${rows.length ? "" : "disabled"}>Mark everyone not yet marked as Present</button></div>`;
    }

    view.innerHTML = `
        <section class="panel"><div class="panel-heading"><h2>Daily attendance register</h2>${state.attendanceClassID ? `<span class="badge blue">${records.length} students</span>` : ""}</div>
            ${filters}
            ${register}
        </section>`;

    // Choosing a class or a date loads the register straight away.
    byId("attendance-class").addEventListener("change", (event) => {
        state.attendanceClassID = event.target.value;
        renderAttendance().catch(handlePageError);
    });
    byId("attendance-date").addEventListener("change", (event) => {
        state.attendanceDate = event.target.value || todayISO();
        if (state.attendanceClassID) renderAttendance().catch(handlePageError);
    });
    if (!state.attendanceClassID) return;
    const toggles = [...view.querySelectorAll(".attendance-toggle")];
    const saveStatuses = (entries) => api("/api/attendance/bulk", {
        method: "POST",
        body: JSON.stringify({ date: state.attendanceDate, records: entries })
    });
    const updateSummary = () => {
        const count = (status) => toggles.filter((button) => button.dataset.status === status).length;
        const late = count("late");
        byId("attendance-summary").innerHTML = `
            <span class="badge green">Present ${count("present")}</span>
            <span class="badge red">Absent ${count("absent")}</span>
            ${late ? `<span class="badge amber">Late ${late}</span>` : ""}
            <span class="badge blue">Not marked ${count("unmarked")}</span>`;
    };
    updateSummary();

    // Clicking flips the student to the opposite state, like the fee page:
    // Present becomes Absent, anything else (Absent, Not marked, or an old
    // Late record) becomes Present. The change is saved at once and the badge
    // is updated in place, so the page does not jump while a teacher works
    // down the list.
    toggles.forEach((button) => button.addEventListener("click", async () => {
        const next = button.dataset.status === "present" ? "absent" : "present";
        button.disabled = true;
        try {
            await saveStatuses([{ student_id: Number(button.dataset.studentId), status: next }]);
            setAttendanceToggle(button, next);
            updateSummary();
        } catch (error) {
            showFlash(error.message, "error");
        } finally {
            button.disabled = false;
        }
    }));

    // A quick start for a new day: everyone not yet marked becomes Present,
    // and the teacher then clicks only the students who are absent.
    byId("mark-all-present")?.addEventListener("click", async (event) => {
        const unmarked = toggles.filter((button) => button.dataset.status === "unmarked");
        if (!unmarked.length) { showFlash("Every student is already marked for this day."); return; }
        event.currentTarget.disabled = true;
        try {
            const result = await saveStatuses(unmarked.map((button) => ({ student_id: Number(button.dataset.studentId), status: "present" })));
            unmarked.forEach((button) => setAttendanceToggle(button, "present"));
            updateSummary();
            showFlash(`${result.records_saved} student(s) marked Present.`);
        } catch (error) {
            showFlash(error.message, "error");
        } finally {
            byId("mark-all-present").disabled = false;
        }
    });
}

// The attendance status button for one student in the register. Present and
// Absent are the two states a teacher sets; "Not marked" means nothing is saved
// for that day yet, and "Late" only appears on records saved before attendance
// became a two-way switch.
const attendanceStatus = {
    present: { label: "Present", colour: "green" },
    absent: { label: "Absent", colour: "red" },
    late: { label: "Late", colour: "amber" },
    unmarked: { label: "Not marked", colour: "blue" }
};

function attendanceToggle(record) {
    const status = attendanceStatus[record.status] ? record.status : "unmarked";
    return `<button type="button" class="badge ${attendanceStatus[status].colour} attendance-toggle"
        data-student-id="${record.student_id}" data-student-name="${escapeHTML(record.full_name)}" data-status="${status}"
        aria-label="Attendance for ${escapeHTML(record.full_name)}: ${attendanceStatus[status].label}. Click to change.">${attendanceStatus[status].label}</button>`;
}

function setAttendanceToggle(button, status) {
    button.dataset.status = status;
    button.className = `badge ${attendanceStatus[status].colour} attendance-toggle`;
    button.textContent = attendanceStatus[status].label;
    button.setAttribute("aria-label", `Attendance for ${button.dataset.studentName}: ${attendanceStatus[status].label}. Click to change.`);
}

async function renderExams() {
    if (state.user.role === "student") return renderResults();

    // Teachers do not create exams. Every class has a Half Yearly and an Annual
    // exam, so the teacher simply chooses the class and the exam, and the mark
    // sheet appears: one row per student, one box per subject.
    const classes = (await api("/api/classes")).classes;
    const chooser = `
        <section class="panel form-panel">
            <div class="panel-heading"><h2>Choose the class and exam</h2><span class="badge blue">Teacher / Admin</span></div>
            <div class="form-grid">
                <label>Class${classSelect("marks-class", classes, state.examClassID)}</label>
                <label>Exam${examSelect("marks-exam", state.examType)}</label>
            </div>
        </section>`;

    if (!state.examClassID || !state.examType) {
        view.innerHTML = chooser + `<section class="panel">${emptyState("Choose the class and the exam", "The mark sheet appears here once both are chosen.")}</section>`;
        wireMarkChoosers();
        return;
    }

    const sheet = await api(`/api/marks/sheet?class_id=${encodeURIComponent(state.examClassID)}&exam_type=${encodeURIComponent(state.examType)}`);
    const examLabel = state.examType === "half_yearly" ? "Half Yearly" : "Annual";
    const headers = ["Student", "Roll", ...sheet.subjects.map((subject) => escapeHTML(subject.name))];
    const rows = sheet.students.map((student) => `<tr>
        <td><strong>${escapeHTML(student.full_name)}</strong><span class="table-subtext">${escapeHTML(student.student_code)}</span></td>
        <td>${student.roll_number}</td>
        ${sheet.subjects.map((subject, column) => {
            const mark = student.marks[column];
            return `<td><input class="mark-input sheet-mark" type="number" min="0" max="${sheet.full_marks}" step="0.5"
                data-student-id="${student.student_id}" data-subject-id="${subject.id}"
                value="${mark == null ? "" : mark}" placeholder="\u2014" aria-label="${escapeHTML(subject.name)} for ${escapeHTML(student.full_name)}"></td>`;
        }).join("")}
    </tr>`);

    view.innerHTML = chooser + `
        <section class="panel">
            <div class="panel-heading"><h2>${escapeHTML(examLabel)} marks</h2><span class="badge blue">${sheet.students.length} students \u00b7 ${sheet.subjects.length} subjects</span></div>
            <p class="panel-description">Each subject is marked out of ${sheet.full_marks}. Leave a box empty to skip it. ${sheet.exam ? "" : "This is the first time marks are entered for this exam, so it will be created when you save."}</p>
            ${tableShell(headers, rows, "No students in this class", "Register students in this class before entering marks.")}
            <div class="form-actions"><button class="button primary" id="save-sheet" type="button" ${rows.length ? "" : "disabled"}>Save marks</button></div>
        </section>`;
    wireMarkChoosers();

    byId("save-sheet")?.addEventListener("click", async () => {
        const entries = [...view.querySelectorAll(".sheet-mark")]
            .filter((input) => input.value.trim() !== "")
            .map((input) => ({ student_id: Number(input.dataset.studentId), subject_id: Number(input.dataset.subjectId), obtained_marks: Number(input.value) }));
        if (!entries.length) { showFlash("Enter at least one mark before saving.", "error"); return; }
        try {
            const result = await api("/api/marks/sheet", {
                method: "POST",
                body: JSON.stringify({ class_id: Number(state.examClassID), exam_type: state.examType, entries })
            });
            showFlash(result.message);
            await renderExams();
        } catch (error) { showFlash(error.message, "error"); }
    });
}

// Changing either drop-down reloads the page section straight away.
function wireMarkChoosers() {
    byId("marks-class").addEventListener("change", (event) => {
        state.examClassID = event.target.value;
        renderExams().catch(handlePageError);
    });
    byId("marks-exam").addEventListener("change", (event) => {
        state.examType = event.target.value;
        renderExams().catch(handlePageError);
    });
}

async function renderResults() {
    // The student picks the examination first. Until then nothing is loaded.
    const chooser = `
        <section class="panel form-panel">
            <div class="panel-heading"><h2>Choose the exam</h2></div>
            <div class="form-grid"><label>Examination${examSelect("result-exam-type", state.resultExamType)}</label></div>
            <p class="tiny muted">Your marks, the highest mark in your class for each subject, and your position in class are shown below.</p>
        </section>`;

    let body = `<section class="panel">${emptyState("Choose the exam", "Your marks appear here once you choose Half Yearly or Annual.")}</section>`;
    if (state.resultExamType) {
        const data = await api(`/api/my-result?exam_type=${encodeURIComponent(state.resultExamType)}`);
        const sheet = data.result;
        if (!sheet) {
            body = `<section class="panel">${emptyState("No result published yet", data.message || "Your teacher has not recorded this examination yet.")}</section>`;
        } else {
            const rows = sheet.lines.map((line) => `<tr>
                <td><strong>${escapeHTML(line.subject_name)}</strong></td>
                <td>${safeNumber(line.obtained_marks)} / ${safeNumber(line.full_marks)}</td>
                <td>${safeNumber(line.percentage)}%</td>
                <td><strong>${safeNumber(line.class_highest)}</strong><span class="table-subtext">highest in class</span></td>
            </tr>`);
            const position = sheet.position > 0 ? String(sheet.position) : "\u2014";
            body = `
                <div class="stats-grid">
                    ${statCard("Total marks", `${safeNumber(sheet.total_obtained)} / ${safeNumber(sheet.total_full)}`, `${safeNumber(sheet.percentage)}% overall`, "\u25a4")}
                    ${statCard("Position in class", position, `out of ${sheet.class_size} students with marks`, "\u2605")}
                    ${statCard("Examination", sheet.exam.name, prettyDate(sheet.exam.exam_date), "\u25eb")}
                </div>
                <section class="panel">
                    <div class="panel-heading"><h2>${escapeHTML(sheet.exam.name)}</h2><span class="badge blue">${escapeHTML(sheet.exam.class_name)} ${escapeHTML(sheet.exam.section)}</span></div>
                    ${tableShell(["Subject", "My marks", "Percentage", "Class highest"], rows, "No marks yet", "Marks will appear once your teacher enters them.")}
                    <p class="tiny muted">The class highest is the best mark any student in your class scored in that subject. Names are not shown.</p>
                </section>`;
        }
    }

    view.innerHTML = chooser + body;
    byId("result-exam-type").addEventListener("change", (event) => {
        state.resultExamType = event.target.value;
        renderResults().catch(handlePageError);
    });
}

// ---- Report card -----------------------------------------------------------
// One printable page per student per exam: marks with Bangladesh grades, GPA,
// class position, the year's attendance and signature lines. Staff choose the
// class, the student and the exam; a student chooses only the exam and always
// sees their own card.
async function renderReportCard() {
    const isStaff = state.user.role !== "student";
    let picker;
    if (isStaff) {
        const classes = (await api("/api/classes")).classes;
        const students = state.reportClassID ? (await api(`/api/students?class_id=${encodeURIComponent(state.reportClassID)}`)).students : [];
        const studentOptions = students.map((item) => `<option value="${item.id}" ${String(item.id) === String(state.reportStudentID) ? "selected" : ""}>${escapeHTML(item.full_name)} \u00b7 Roll ${item.roll_number}</option>`).join("");
        picker = `
            <section class="panel form-panel no-print">
                <div class="panel-heading"><h2>Choose the student and exam</h2><span class="badge blue">Admin / Teacher</span></div>
                <div class="form-grid">
                    <label>Class${classSelect("report-class", classes, state.reportClassID)}</label>
                    <label>Student<select id="report-student" ${state.reportClassID ? "" : "disabled"}><option value="" disabled ${state.reportStudentID ? "" : "selected"}>Choose the student</option>${studentOptions}</select></label>
                    <label>Examination${examSelect("report-exam", state.reportExamType)}</label>
                </div>
            </section>`;
    } else {
        picker = `
            <section class="panel form-panel no-print">
                <div class="panel-heading"><h2>Choose the exam</h2></div>
                <div class="form-grid"><label>Examination${examSelect("report-exam", state.reportExamType)}</label></div>
            </section>`;
    }

    let body;
    if (isStaff && !state.reportStudentID) {
        body = `<section class="panel no-print">${emptyState(state.reportClassID ? "Choose the student" : "Choose the class", "The report card appears here once you choose a student and an exam.")}</section>`;
    } else if (!state.reportExamType) {
        body = `<section class="panel no-print">${emptyState("Choose the exam", "The report card appears here once you choose Half Yearly or Annual.")}</section>`;
    } else {
        const query = new URLSearchParams({ exam_type: state.reportExamType });
        if (isStaff) query.set("student_id", state.reportStudentID);
        const card = (await api(`/api/report-card?${query}`)).report_card;
        body = `
            <div class="form-actions no-print report-actions"><button class="button primary" id="print-report" type="button">Print report card</button></div>
            ${reportCardHTML(card)}`;
    }

    view.innerHTML = picker + body;
    byId("report-class")?.addEventListener("change", (event) => {
        // A new class means the student must be chosen again.
        state.reportClassID = event.target.value;
        state.reportStudentID = "";
        renderReportCard().catch(handlePageError);
    });
    byId("report-student")?.addEventListener("change", (event) => {
        state.reportStudentID = event.target.value;
        renderReportCard().catch(handlePageError);
    });
    byId("report-exam").addEventListener("change", (event) => {
        state.reportExamType = event.target.value;
        renderReportCard().catch(handlePageError);
    });
    // The browser's own print dialog; the print styles in style.css hide
    // everything except the card, and "Save as PDF" works from there too.
    byId("print-report")?.addEventListener("click", () => window.print());
}

function reportCardHTML(card) {
    const student = card.student;
    const result = card.result;
    const attendance = card.attendance;
    const examLabel = card.exam_type === "annual" ? "Annual Examination" : "Half Yearly Examination";
    // Marks are shown as typed: 41 rather than 41.0, 41.5 stays 41.5.
    const plain = (value) => (Number.isFinite(Number(value)) ? String(Math.round(Number(value) * 100) / 100) : "\u2014");
    const info = (label, value) => `<div><dt>${label}</dt><dd>${escapeHTML(value || "\u2014")}</dd></div>`;
    const gradeCell = (grade) => `<strong class="${grade === "F" ? "grade-fail" : ""}">${escapeHTML(grade)}</strong>`;

    let marks = `<p class="rc-empty">No marks have been entered for this examination yet.</p>`;
    let summary = "";
    if (result) {
        const rows = result.lines.map((line) => `<tr>
            <td>${escapeHTML(line.subject_name)}</td>
            <td>${plain(line.full_marks)}</td>
            <td>${plain(line.obtained_marks)}</td>
            <td>${plain(line.class_highest)}</td>
            <td>${gradeCell(line.grade)}</td>
            <td>${Number(line.grade_point).toFixed(2)}</td>
        </tr>`).join("");
        marks = `
            <table class="rc-table">
                <thead><tr><th>Subject</th><th>Full marks</th><th>Marks obtained</th><th>Highest in class</th><th>Letter grade</th><th>Grade point</th></tr></thead>
                <tbody>${rows}</tbody>
                <tfoot><tr><td>Total</td><td>${plain(result.total_full)}</td><td>${plain(result.total_obtained)}</td><td></td><td>${gradeCell(result.grade)}</td><td>GPA ${Number(result.gpa).toFixed(2)}</td></tr></tfoot>
            </table>`;
        summary = `
            <div class="rc-summary">
                <div><span>GPA</span><strong>${Number(result.gpa).toFixed(2)}</strong><small>Grade ${escapeHTML(result.grade)}</small></div>
                <div><span>Percentage</span><strong>${safeNumber(result.percentage)}%</strong><small>${plain(result.total_obtained)} of ${plain(result.total_full)} marks</small></div>
                <div><span>Position in class</span><strong>${result.position > 0 ? result.position : "\u2014"}</strong><small>out of ${result.class_size} students</small></div>
                <div><span>Attendance</span><strong>${attendance.percent == null ? "\u2014" : `${safeNumber(attendance.percent)}%`}</strong><small>${attendance.present_days} of ${attendance.recorded_days} days present</small></div>
            </div>`;
    } else {
        summary = `
            <div class="rc-summary">
                <div><span>Attendance</span><strong>${attendance.percent == null ? "\u2014" : `${safeNumber(attendance.percent)}%`}</strong><small>${attendance.present_days} of ${attendance.recorded_days} days present</small></div>
            </div>`;
    }

    return `
        <article class="report-card">
            <header class="rc-head">
                <div class="rc-logo">S</div>
                <div><h2>ShikkhaSetu</h2><p>School Management System</p></div>
                <div class="rc-title"><h3>Report Card</h3><p>${examLabel} ${escapeHTML(student.academic_year)}</p></div>
            </header>
            <dl class="rc-info">
                ${info("Student name", student.full_name)}
                ${info("Student ID", student.student_code)}
                ${info("Class", `${student.class_name} \u00b7 Section ${student.section}`)}
                ${info("Roll number", String(student.roll_number))}
                ${info("Father's name", student.father_name)}
                ${info("Mother's name", student.mother_name)}
                ${info("Date of birth", student.date_of_birth ? prettyDate(student.date_of_birth) : "")}
                ${info("Academic year", String(student.academic_year))}
            </dl>
            ${marks}
            ${summary}
            <p class="rc-scale">Grading scale: 80\u2013100 A+ (5.00) \u00b7 70\u201379 A (4.00) \u00b7 60\u201369 A- (3.50) \u00b7 50\u201359 B (3.00) \u00b7 40\u201349 C (2.00) \u00b7 33\u201339 D (1.00) \u00b7 below 33 F (0.00). Failing any subject makes the GPA 0.00. Attendance counts every recorded day of ${escapeHTML(student.academic_year)}.</p>
            <div class="rc-signatures"><div>Class teacher</div><div>Head teacher</div><div>Guardian</div></div>
            <p class="rc-issued">Issued on ${prettyDate(card.issued_on)}</p>
        </article>`;
}


async function renderNotices() {
    const data = await api("/api/notices");

    // Only admin can publish and delete notices.
    const canPublish = state.user.role === "admin";

    const cards = data.notices.map((item) => `
        <article class="notice-card">
            <h3>${escapeHTML(item.title)}</h3>
            <p>${escapeHTML(item.body)}</p>
            <small>Posted by ${escapeHTML(item.created_by)} · ${escapeHTML(item.created_at)}</small>

            ${canPublish ? `
                <div class="form-actions">
                    <button
                        type="button"
                        class="button danger"
                        data-delete-notice="${item.id}">
                        Delete
                    </button>
                </div>
            ` : ""}
        </article>
    `).join("");

    view.innerHTML = `
        ${canPublish ? `
            <section class="panel form-panel">
                <div class="panel-heading">
                    <h2>Publish a notice</h2>
                    <span class="badge blue">Admin only</span>
                </div>

                <form id="notice-form" class="form-stack">
                    <label>
                        Title
                        <input name="title" maxlength="120" required placeholder="Notice title">
                    </label>

                    <label>
                        Notice text
                        <textarea name="body" maxlength="3000" required placeholder="Write the announcement clearly..."></textarea>
                    </label>

                    <div class="form-actions">
                        <button type="submit" class="button primary">Publish notice</button>
                    </div>
                </form>
            </section>
        ` : ""}

        <div class="section-toolbar">
            <h2>School announcements</h2>
            <span class="badge blue">${data.notices.length} notices</span>
        </div>

        <div class="notice-cards">
            ${cards || emptyState("No notices yet", "There are no announcements to display.")}
        </div>
    `;

    // Publish notice
    byId("notice-form")?.addEventListener("submit", async (event) => {
        event.preventDefault();

        const form = new FormData(event.currentTarget);

        try {
            await api("/api/notices", {
                method: "POST",
                body: JSON.stringify({
                    title: form.get("title"),
                    body: form.get("body")
                })
            });

            showFlash("Notice published.");
            await renderNotices();
        } catch (error) {
            showFlash(error.message, "error");
        }
    });

    // Delete notice
    view.querySelectorAll("[data-delete-notice]").forEach((button) => {
        button.addEventListener("click", async () => {
            const id = button.dataset.deleteNotice;

            if (!confirm("Are you sure you want to delete this notice?")) {
                return;
            }

            try {
                await api(`/api/notices/${id}`, {
                    method: "DELETE"
                });

                showFlash("Notice deleted successfully.");
                await renderNotices();
            } catch (error) {
                showFlash(error.message, "error");
            }
        });
    });
}


// ---- H.W / Assignment ----------------------------------------------------
// A teacher writes an assignment for one class. Students in that class read it.
// Admins can read everything but do not write assignments: the notice board is
// their channel.
async function renderHomework() {
    // Assignments sent before homework recorded a subject have none; they show
    // no subject badge rather than a made-up one.
    const homeworkCard = (item) => `
        <article class="notice-card">
            ${item.subject_name ? `<span class="badge blue">${escapeHTML(item.subject_name)}</span>` : ""}
            <h3>${escapeHTML(item.title)}</h3>
            <p>${escapeHTML(item.body)}</p>
            <small>${escapeHTML(item.created_by)} \u00b7 ${escapeHTML(item.class_name)} ${escapeHTML(item.section)} \u00b7 ${escapeHTML(item.created_at)}</small>
        </article>`;

    // ---- Student: assignments for their own class, read only ----
    if (state.user.role === "student") {
        const items = (await api("/api/homework")).homework;
        view.innerHTML = `
            <div class="section-toolbar"><h2>Assignments</h2><span class="badge blue">${items.length} total</span></div>
            ${items.map(homeworkCard).join("") || emptyState("No assignments yet", "Your class teacher has not sent any homework yet.")}`;
        return;
    }

    // ---- Teacher: choose the class, then write to it and see what it has ----
    const [classes, subjects] = await Promise.all([
        api("/api/classes").then((data) => data.classes),
        api("/api/subjects").then((data) => data.subjects)
    ]);
    const chooser = `
        <section class="panel form-panel">
            <div class="panel-heading"><h2>Choose the class</h2><span class="badge blue">Teacher only</span></div>
            <div class="form-grid"><label>Class${classSelect("homework-class", classes, state.homeworkClassID)}</label></div>
        </section>`;

    if (!state.homeworkClassID) {
        view.innerHTML = chooser + `<section class="panel">${emptyState("Choose the class", "The class's assignments appear here once you choose a class.")}</section>`;
    } else {
        const items = (await api(`/api/homework?class_id=${encodeURIComponent(state.homeworkClassID)}`)).homework;
        view.innerHTML = chooser + `
            <section class="panel form-panel">
                <div class="panel-heading"><h2>Send an assignment to this class</h2></div>
                <form id="homework-form">
                    <label>Subject<select name="subject_id" required>
                        <option value="" disabled selected>Choose the subject</option>
                        ${subjects.map((subject) => `<option value="${subject.id}">${escapeHTML(subject.name)}</option>`).join("")}
                    </select></label>
                    <label>Title<input name="title" required maxlength="120" placeholder="Exercise 4.2"></label>
                    <label>Assignment details<textarea name="body" required maxlength="3000" placeholder="Describe the homework clearly..."></textarea></label>
                    <div class="form-actions"><button class="button primary" type="submit">Send to class</button></div>
                </form>
            </section>
            <div class="section-toolbar"><h2>Assignments for this class</h2><span class="badge blue">${items.length} total</span></div>
            ${items.map(homeworkCard).join("") || emptyState("No assignments yet", "Nothing has been sent to this class yet.")}`;
    }

    byId("homework-class").addEventListener("change", (event) => {
        state.homeworkClassID = event.target.value;
        renderHomework().catch(handlePageError);
    });
    byId("homework-form")?.addEventListener("submit", async (event) => {
        event.preventDefault();
        const form = new FormData(event.currentTarget);
        try {
            await api("/api/homework", {
                method: "POST",
                body: JSON.stringify({
                    class_id: Number(state.homeworkClassID),
                    subject_id: Number(form.get("subject_id")),
                    title: form.get("title"),
                    body: form.get("body")
                })
            });
            showFlash("Assignment sent to the class.");
            await renderHomework();
        } catch (error) { showFlash(error.message, "error"); }
    });
}

// ---- Monthly fee status ---------------------------------------------------
// A student sees twelve months of their own year, read only. Admins and
// teachers pick a student and switch any month between paid and unpaid.
async function renderFees() {
    const isStaff = state.user.role !== "student";
    const year = new Date().getFullYear();
    let picker = "";

    // Staff choose the class first, then the student. Nothing loads before that.
    if (isStaff) {
        const classes = (await api("/api/classes")).classes;
        const students = state.feesClassID ? (await api(`/api/students?class_id=${encodeURIComponent(state.feesClassID)}`)).students : [];
        const studentOptions = students.map((item) => `<option value="${item.id}" ${String(item.id) === String(state.feesStudentID) ? "selected" : ""}>${escapeHTML(item.full_name)} \u00b7 ${escapeHTML(item.student_code)}</option>`).join("");
        picker = `
            <section class="panel form-panel">
                <div class="panel-heading"><h2>Choose the class and student</h2><span class="badge blue">Admin / Teacher</span></div>
                <div class="form-grid">
                    <label>Class${classSelect("fee-class", classes, state.feesClassID)}</label>
                    <label>Student<select id="fee-student" ${state.feesClassID ? "" : "disabled"}><option value="" disabled ${state.feesStudentID ? "" : "selected"}>Choose the student</option>${studentOptions}</select></label>
                </div>
                <p class="tiny muted">Click any month to switch it between paid and unpaid.</p>
            </section>`;
        if (!state.feesStudentID) {
            view.innerHTML = picker + `<section class="panel">${emptyState(state.feesClassID ? "Choose the student" : "Choose the class", "The student's twelve months appear here once you choose.")}</section>`;
            wireFeeChoosers();
            return;
        }
    }

    const query = isStaff ? `?student_id=${encodeURIComponent(state.feesStudentID)}&year=${year}` : `?year=${year}`;
    const feeData = await api(`/api/fees${query}`);
    const label = (status) => (status === "paid" ? "Paid" : "Unpaid");
    const colour = (status) => (status === "paid" ? "green" : "amber");
    const monthCards = feeData.months.map((month) => `
        <div class="fee-month ${month.status}">
            <span class="fee-month-name">${escapeHTML(month.month_name)}</span>
            ${isStaff
                ? `<button type="button" class="badge ${colour(month.status)}" data-fee-month="${month.month}" data-fee-status="${month.status}">${label(month.status)}</button>`
                : `<span class="badge ${colour(month.status)}">${label(month.status)}</span>`}
        </div>`).join("");

    view.innerHTML = `${picker}
        <div class="stats-grid">
            ${statCard("Months paid", String(feeData.paid_months), `for the year ${feeData.year}`, "\u2713")}
            ${statCard("Months unpaid", String(feeData.unpaid_months), `for the year ${feeData.year}`, "\u25e7")}
        </div>
        <section class="panel">
            <div class="panel-heading"><h2>Fee status for ${feeData.year}</h2></div>
            <div class="fee-grid">${monthCards}</div>
            <p class="tiny muted">A month with no record counts as unpaid. These are sample coursework records, not real accounts.</p>
        </section>`;
    if (isStaff) wireFeeChoosers();

    view.querySelectorAll("[data-fee-month]").forEach((button) => button.addEventListener("click", async () => {
        // Clicking flips the month to the opposite state.
        const next = button.dataset.feeStatus === "paid" ? "unpaid" : "paid";
        try {
            const result = await api("/api/fees", {
                method: "POST",
                body: JSON.stringify({ student_id: Number(state.feesStudentID), year: feeData.year, month: Number(button.dataset.feeMonth), status: next })
            });
            showFlash(result.message);
            await renderFees();
        } catch (error) { showFlash(error.message, "error"); }
    }));
}

function wireFeeChoosers() {
    byId("fee-class").addEventListener("change", (event) => {
        // A new class means the student must be chosen again.
        state.feesClassID = event.target.value;
        state.feesStudentID = "";
        renderFees().catch(handlePageError);
    });
    byId("fee-student").addEventListener("change", (event) => {
        state.feesStudentID = event.target.value;
        renderFees().catch(handlePageError);
    });
}

byId("login-form").addEventListener("submit", async (event) => {
    event.preventDefault();
    const formElement = event.currentTarget;
    const form = new FormData(formElement);
    byId("login-error").textContent = "";
    try {
        const data = await api("/api/login", { method: "POST", body: JSON.stringify({ username: form.get("username"), password: form.get("password") }) });
        formElement.reset();
        showApp(data.user);
    } catch (error) { byId("login-error").textContent = error.message; }
});

byId("logout-button").addEventListener("click", async () => {
    try { await api("/api/logout", { method: "POST", body: "{}" }); } catch (_) {}
    state.user = null;
    showLogin();
});

document.querySelectorAll("[data-fill-demo]").forEach((button) => button.addEventListener("click", () => {
    const account = demoAccounts[button.dataset.fillDemo];
    byId("login-form").elements.username.value = account.username;
    byId("login-form").elements.password.value = account.password;
}));

(async function startApp() {
    try {
        const data = await api("/api/me");
        showApp(data.user);
    } catch (_) {
        showLogin();
        checkBackend();
    }
})();
