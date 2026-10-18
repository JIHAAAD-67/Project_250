const state = {
    user: null,
    page: "overview",
    editingStudent: null,
    attendanceClassID: "",
    attendanceDate: todayISO(),
    examID: "",
    subjectID: "",
    progressClassID: ""
};

const pageDetails = {
    overview: ["SCHOOL WORKSPACE", "Overview", "A clear view of what's happening at school."],
    students: ["STUDENT DIRECTORY", "Students", "Manage student profiles and student login accounts."],
    classes: ["ACADEMIC SETUP", "Classes & subjects", "Organize the classes and subjects used across the school."],
    attendance: ["DAILY REGISTER", "Attendance", "Record attendance and review previous records."],
    exams: ["ACADEMIC RECORDS", "Exams & marks", "Create exams, enter marks, and review results."],
    progress: ["STUDENT WELLBEING", "Student progress", "Understand attendance and marks with transparent rules."],
    results: ["MY ACADEMICS", "My results", "Review your own examination results."],
    notices: ["SCHOOL UPDATES", "Notice board", "Read the latest announcements from the school."]
};

const navByRole = {
    admin: [
        ["overview", "◫", "Overview"], ["students", "♙", "Students"],
        ["classes", "▦", "Classes & subjects"], ["attendance", "✓", "Attendance"],
        ["exams", "▤", "Exams & marks"], ["progress", "⌁", "Student progress"],
        ["notices", "◉", "Notice board"]
    ],
    teacher: [
        ["overview", "◫", "Overview"], ["attendance", "✓", "Attendance"],
        ["exams", "▤", "Exams & marks"], ["progress", "⌁", "Student progress"],
        ["notices", "◉", "Notice board"]
    ],
    student: [
        ["overview", "◫", "Overview"], ["attendance", "✓", "My attendance"],
        ["results", "▤", "My results"], ["notices", "◉", "Notice board"]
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
    state.page = page;
    const detail = pageDetails[page] || pageDetails.overview;
    byId("page-eyebrow").textContent = detail[0];
    byId("page-title").textContent = detail[1];
    byId("page-subtitle").textContent = detail[2];
    renderNavigation();
    renderCurrentPage().catch(handlePageError);
}

async function renderCurrentPage() {
    if (state.page === "overview") return renderOverview();
    if (state.page === "students") return renderStudents();
    if (state.page === "classes") return renderClasses();
    if (state.page === "attendance") return renderAttendance();
    if (state.page === "exams") return renderExams();
    if (state.page === "progress") return renderProgress();
    if (state.page === "results") return renderResults();
    if (state.page === "notices") return renderNotices();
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

function progressStatusBadge(item) {
    if (item.status === "Needs attention") return `<span class="badge amber">Needs attention</span>`;
    if (item.status === "On track") return `<span class="badge green">On track</span>`;
    return `<span class="badge blue">Insufficient data</span>`;
}

async function renderOverview() {
    const dashboard = await api("/api/dashboard");
    const noticesData = await api("/api/notices");
    const recentNotices = noticesData.notices.slice(0, 3);

    if (state.user.role === "student") {
        const item = dashboard.student_progress;
        const attendance = item?.attendance_percent == null ? "—" : `${safeNumber(item.attendance_percent)}%`;
        const average = item?.average_mark == null ? "—" : `${safeNumber(item.average_mark)}%`;
        const support = item ? progressStatusBadge(item) : `<span class="badge blue">No linked record</span>`;
        view.innerHTML = `
            <div class="stats-grid">
                ${statCard("My attendance", attendance, `${item?.attendance_records ?? 0} recorded days`, "✓")}
                ${statCard("Average marks", average, `${item?.assessments ?? 0} subject results`, "▤")}
                <article class="stat-card"><div class="stat-top"><p>Progress status</p><span class="stat-icon">⌁</span></div><div style="margin-top:17px">${support}</div><small style="display:block;margin-top:12px">Based on recorded information</small></article>
            </div>
            <div class="content-grid">
                <section class="panel"><div class="panel-heading"><h2>My progress</h2>${support}</div>
                    ${item?.reasons?.length ? `<div class="support-reasons">${item.reasons.map(escapeHTML).join(" ")}</div>` : `<p class="panel-description">${item?.status === "Insufficient data" ? "More attendance or examination records are needed before a useful indicator can be calculated." : "Your recorded attendance and marks currently meet the project thresholds."}</p>`}
                    <p class="panel-description">Attendance threshold: 75%. Average-mark threshold: 40%. These are example school rules, not an official grading policy.</p>
                </section>
                <section class="panel"><div class="panel-heading"><h2>Latest notices</h2></div>${renderNoticeRows(recentNotices)}</section>
            </div>`;
        return;
    }

    const progress = await api("/api/student-progress");
    const flagged = progress.students.filter((item) => item.needs_attention).slice(0, 4);
    const issueRows = flagged.map((item) => `
        <div class="student-row"><div class="student-avatar">${escapeHTML(initials(item.full_name))}</div>
            <div class="student-row-main"><strong>${escapeHTML(item.full_name)}</strong><small>${escapeHTML(item.student_code)} · ${escapeHTML(item.class_name)} ${escapeHTML(item.section)}</small>
                <div class="support-reasons">${item.reasons.map(escapeHTML).join(" ")}</div>
            </div>${progressStatusBadge(item)}
        </div>`).join("");
    view.innerHTML = `
        <div class="stats-grid">
            ${statCard("Total students", dashboard.total_students, "Student profiles in the system", "♙")}
            ${statCard("Teachers", dashboard.total_teachers, "Teacher login accounts", "♧")}
            ${statCard("Classes", dashboard.total_classes, "Class and section groups", "▦")}
            ${statCard("Today's attendance", `${safeNumber(dashboard.attendance_today_percent)}%`, "Present or late among recorded students", "✓")}
        </div>
        <div class="content-grid">
            <section class="panel"><div class="panel-heading"><h2>Student support indicator</h2><span class="badge amber">${dashboard.students_needing_attention} flagged</span></div>
                <p class="panel-description">Students are flagged only when recorded attendance is below 75% or the average of recorded marks is below 40%. Missing data is not automatically treated as failure.</p>
                ${issueRows || emptyState("No students flagged", "No current records meet the support-warning rules.")}
            </section>
            <section class="panel"><div class="panel-heading"><h2>Latest notices</h2><button class="button ghost small" data-go="notices">View all</button></div>${renderNoticeRows(recentNotices)}</section>
        </div>
        <section class="panel"><div class="panel-heading"><h2>Quick actions</h2></div><div class="toolbar-actions">
            ${state.user.role === "admin" ? `<button class="button primary" data-go="students">Add a student</button><button class="button secondary" data-go="classes">Manage classes and subjects</button>` : ""}
            <button class="button secondary" data-go="attendance">Record attendance</button><button class="button secondary" data-go="exams">Open exams and marks</button><button class="button ghost" data-go="progress">View progress report</button>
        </div></section>`;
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
    const [classData, studentData] = await Promise.all([api("/api/classes"), api("/api/students")]);
    const classes = classData.classes;
    const students = studentData.students;
    const editing = state.editingStudent;
    const options = classes.map((item) => `<option value="${item.id}" ${String(item.id) === String(editing?.class_id) ? "selected" : ""}>${escapeHTML(item.name)} · Section ${escapeHTML(item.section)} (${item.academic_year})</option>`).join("");
    const studentRows = students.map((item) => `<tr>
        <td><strong>${escapeHTML(item.student_code)}</strong><span class="table-subtext">${escapeHTML(item.username || "No login")}</span></td>
        <td>${escapeHTML(item.full_name)}</td><td>${item.roll_number}</td>
        <td>${escapeHTML(item.class_name)} · ${escapeHTML(item.section)}<span class="table-subtext">${item.academic_year}</span></td>
        <td>${escapeHTML(item.date_of_birth || "—")}</td>
        <td><div class="table-actions"><button class="button ghost small" data-edit-student="${item.id}">Edit</button><button class="button danger small" data-delete-student="${item.id}">Delete</button></div></td>
    </tr>`);
    view.innerHTML = `
        <div class="section-toolbar"><div><h2>Student directory</h2><p class="panel-description">Create a student profile and its login account together.</p></div><span class="badge blue">${students.length} students</span></div>
        <section class="panel form-panel"><div class="panel-heading"><h2>${editing ? "Edit student" : "Register a student"}</h2>${editing ? `<button type="button" class="button ghost small" id="cancel-edit">Cancel edit</button>` : ""}</div>
            ${classes.length ? `<form id="student-form">
                <div class="form-grid">
                    <label>Student code<input name="student_code" required maxlength="30" placeholder="STU-007" value="${escapeHTML(editing?.student_code || "")}"></label>
                    <label>Full name<input name="full_name" required maxlength="120" placeholder="Student full name" value="${escapeHTML(editing?.full_name || "")}"></label>
                    <label>Roll number<input name="roll_number" type="number" min="1" required value="${editing?.roll_number ?? ""}" placeholder="1"></label>
                    <label>Class and section<select name="class_id" required><option value="">Choose a class</option>${options}</select></label>
                    <label>Date of birth (optional)<input name="date_of_birth" type="date" value="${escapeHTML(editing?.date_of_birth || "")}"></label>
                    ${editing ? "" : `<label>Login username<input name="username" required maxlength="60" placeholder="e.g. student007"></label><label class="span-two">Initial password<input name="password" type="password" required minlength="8" placeholder="At least 8 characters"></label>`}
                </div>
                <div class="form-actions"><button class="button primary" type="submit">${editing ? "Save changes" : "Create student"}</button></div>
                <p class="tiny muted">Deleting a student also removes the linked login, attendance records, and exam marks from this local demo database.</p>
            </form>` : emptyState("Create a class first", "Go to Classes & subjects to set up a class before registering students.")}
        </section>
        <div class="section-toolbar"><h2>Registered students</h2><span class="muted tiny">Search is available through your browser's page find for this first version.</span></div>
        ${tableShell(["Code / Username", "Student name", "Roll", "Class", "Date of birth", "Actions"], studentRows, "No students found", "Create your first student using the form above.")}`;

    byId("student-form")?.addEventListener("submit", async (event) => {
        event.preventDefault();
        const form = new FormData(event.currentTarget);
        const payload = {
            student_code: form.get("student_code"), full_name: form.get("full_name"),
            roll_number: Number(form.get("roll_number")), class_id: Number(form.get("class_id")),
            date_of_birth: form.get("date_of_birth") || ""
        };
        try {
            if (state.editingStudent) {
                await api(`/api/students/${state.editingStudent.id}`, { method: "PUT", body: JSON.stringify(payload) });
                state.editingStudent = null;
                showFlash("Student details updated.");
            } else {
                payload.username = form.get("username");
                payload.password = form.get("password");
                await api("/api/students", { method: "POST", body: JSON.stringify(payload) });
                showFlash("Student profile and login created.");
            }
            await renderStudents();
        } catch (error) { showFlash(error.message, "error"); }
    });
    byId("cancel-edit")?.addEventListener("click", () => { state.editingStudent = null; renderStudents().catch(handlePageError); });
    view.querySelectorAll("[data-edit-student]").forEach((button) => button.addEventListener("click", () => {
        state.editingStudent = students.find((item) => item.id === Number(button.dataset.editStudent)) || null;
        renderStudents().catch(handlePageError);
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
                    <label>Class name<input name="name" required maxlength="50" placeholder="Class 10"></label>
                    <label>Section<input name="section" required maxlength="20" placeholder="A"></label>
                    <label>Academic year<input name="academic_year" type="number" min="2000" max="2100" required value="${new Date().getFullYear()}"></label>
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
    if (state.user.role === "student") {
        const [attendanceData, progressData] = await Promise.all([api("/api/attendance"), api("/api/student-progress")]);
        const item = progressData.students[0];
        const rows = attendanceData.records.map((record) => `<tr><td>${prettyDate(record.date)}</td><td><span class="badge ${record.status === "present" || record.status === "late" ? "green" : "red"}">${escapeHTML(record.status)}</span></td></tr>`);
        view.innerHTML = `<div class="stats-grid">${statCard("Attendance percentage", item?.attendance_percent == null ? "—" : `${safeNumber(item.attendance_percent)}%`, `${item?.attendance_records || 0} recorded days`, "✓")}${statCard("Days recorded", item?.attendance_records ?? 0, "Latest 120 records are shown below", "▦")}</div>
            <section class="panel"><div class="panel-heading"><h2>My attendance history</h2></div>${tableShell(["Date", "Status"], rows, "No attendance recorded", "Your teacher's attendance records will appear here.")}</section>`;
        return;
    }
    const classData = await api("/api/classes");
    const classes = classData.classes;
    if (!classes.length) {
        view.innerHTML = emptyState("No classes available", "Ask the administrator to create a class first.");
        return;
    }
    if (!classes.some((item) => String(item.id) === String(state.attendanceClassID))) state.attendanceClassID = String(classes[0].id);
    if (!state.attendanceDate) state.attendanceDate = todayISO();
    const attendanceData = await api(`/api/attendance?date=${encodeURIComponent(state.attendanceDate)}&class_id=${encodeURIComponent(state.attendanceClassID)}`);
    const classOptions = classes.map((item) => `<option value="${item.id}" ${String(item.id) === state.attendanceClassID ? "selected" : ""}>${escapeHTML(item.name)} · ${escapeHTML(item.section)} (${item.academic_year})</option>`).join("");
    const rows = attendanceData.records.map((record) => `<tr><td><strong>${escapeHTML(record.full_name)}</strong><span class="table-subtext">${escapeHTML(record.student_code)}</span></td><td>${record.roll_number}</td><td><select class="status-select attendance-status" data-student-id="${record.student_id}" aria-label="Attendance for ${escapeHTML(record.full_name)}">
        <option value="unmarked" ${record.status === "unmarked" ? "selected" : ""}>Not marked</option>
        <option value="present" ${record.status === "present" ? "selected" : ""}>Present</option>
        <option value="absent" ${record.status === "absent" ? "selected" : ""}>Absent</option>
        <option value="late" ${record.status === "late" ? "selected" : ""}>Late</option>
    </select></td></tr>`);
    view.innerHTML = `
        <section class="panel"><div class="panel-heading"><h2>Daily attendance register</h2><span class="badge blue">${attendanceData.records.length} students</span></div>
            <form id="attendance-filter" class="filter-row">
                <label>Class and section<select name="class_id" required>${classOptions}</select></label>
                <label>Attendance date<input name="date" type="date" value="${escapeHTML(state.attendanceDate)}" required></label>
                <button class="button secondary" type="submit">Load register</button>
            </form>
            <p class="panel-description">Choose present, absent, or late for each student, then save. Unmarked students are skipped rather than accidentally recorded.</p>
            ${tableShell(["Student", "Roll", "Attendance status"], rows, "No students in this class", "Register students first.")}
            <div class="form-actions"><button class="button primary" id="save-attendance" type="button" ${rows.length ? "" : "disabled"}>Save attendance</button></div>
        </section>`;
    byId("attendance-filter").addEventListener("submit", async (event) => {
        event.preventDefault();
        const form = new FormData(event.currentTarget);
        state.attendanceClassID = String(form.get("class_id"));
        state.attendanceDate = String(form.get("date"));
        await renderAttendance();
    });
    byId("save-attendance")?.addEventListener("click", async () => {
        const records = [...view.querySelectorAll(".attendance-status")].map((select) => ({ student_id: Number(select.dataset.studentId), status: select.value })).filter((item) => item.status !== "unmarked");
        if (!records.length) { showFlash("Choose an attendance status before saving.", "error"); return; }
        try {
            const result = await api("/api/attendance/bulk", { method: "POST", body: JSON.stringify({ date: state.attendanceDate, records }) });
            showFlash(`${result.records_saved} attendance record(s) saved.`);
            await renderAttendance();
        } catch (error) { showFlash(error.message, "error"); }
    });
}

async function renderExams() {
    if (state.user.role === "student") return renderResults();
    const [classData, subjectData, examData] = await Promise.all([api("/api/classes"), api("/api/subjects"), api("/api/exams")]);
    const classes = classData.classes;
    const subjects = subjectData.subjects;
    const exams = examData.exams;
    if (!subjects.length) {
        view.innerHTML = emptyState("No subjects available", "An administrator must add subjects under Classes & subjects before marks can be entered.");
        return;
    }
    if (!exams.some((item) => String(item.id) === String(state.examID))) state.examID = exams.length ? String(exams[0].id) : "";
    if (!subjects.some((item) => String(item.id) === String(state.subjectID))) state.subjectID = String(subjects[0].id);
    const examOptions = exams.map((item) => `<option value="${item.id}" ${String(item.id) === state.examID ? "selected" : ""}>${escapeHTML(item.name)} — ${escapeHTML(item.class_name)} ${escapeHTML(item.section)}</option>`).join("");
    const classOptions = classes.map((item) => `<option value="${item.id}">${escapeHTML(item.name)} · ${escapeHTML(item.section)} (${item.academic_year})</option>`).join("");
    const subjectOptions = subjects.map((item) => `<option value="${item.id}" ${String(item.id) === state.subjectID ? "selected" : ""}>${escapeHTML(item.name)}</option>`).join("");
    let markSheet = emptyState("Choose an exam and subject", "Load a mark sheet to enter or update marks.");
    if (state.examID && state.subjectID) {
        const marksData = await api(`/api/marks?exam_id=${encodeURIComponent(state.examID)}&subject_id=${encodeURIComponent(state.subjectID)}`);
        const savedFullMarks = marksData.marks.find((item) => item.has_mark)?.full_marks || 100;
        const markRows = marksData.marks.map((item) => `<tr><td><strong>${escapeHTML(item.full_name)}</strong><span class="table-subtext">${escapeHTML(item.student_code)}</span></td><td>${item.roll_number}</td><td><input class="mark-input obtained-mark" data-student-id="${item.student_id}" type="number" min="0" step="0.5" max="1000" value="${item.has_mark ? item.obtained_marks : ""}" placeholder="Not entered" aria-label="Marks for ${escapeHTML(item.full_name)}"></td></tr>`);
        markSheet = `<form id="marks-form"><div class="filter-row"><label>Full marks<input name="full_marks" type="number" min="1" max="1000" step="0.5" value="${savedFullMarks}" required></label><div class="muted tiny">Leave blank to skip a student. Values above full marks will be rejected.</div><button class="button primary" type="submit">Save marks</button></div>${tableShell(["Student", "Roll", "Obtained marks"], markRows, "No students", "There are no students in the exam's class.")}</form>`;
    }
    view.innerHTML = `
        <div class="content-grid">
            <section class="panel"><div class="panel-heading"><h2>Create an exam</h2><span class="badge blue">Teacher / Admin</span></div>
                <form id="exam-form" class="form-stack">
                    <label>Exam name<input name="name" required maxlength="100" placeholder="Half-yearly examination"></label>
                    <label>Class<select name="class_id" required>${classOptions}</select></label>
                    <label>Exam date<input name="exam_date" type="date" required value="${todayISO()}"></label>
                    <button class="button primary" type="submit">Create exam</button>
                </form>
            </section>
            <section class="panel"><div class="panel-heading"><h2>Mark sheet setup</h2></div>
                ${exams.length ? `<form id="marks-filter" class="form-stack"><label>Exam<select name="exam_id" required>${examOptions}</select></label><label>Subject<select name="subject_id" required>${subjectOptions}</select></label><button class="button secondary" type="submit">Load mark sheet</button></form>` : emptyState("No exams created", "Create an exam first. Then choose a subject to enter marks.")}
            </section>
        </div>
        ${exams.length ? `<section class="panel"><div class="panel-heading"><h2>Enter marks</h2><span class="badge blue">${escapeHTML(exams.find((item) => String(item.id) === state.examID)?.name || "Selected exam")}</span></div>${markSheet}</section>` : ""}`;

    byId("exam-form")?.addEventListener("submit", async (event) => {
        event.preventDefault();
        const form = new FormData(event.currentTarget);
        try {
            const result = await api("/api/exams", { method: "POST", body: JSON.stringify({ name: form.get("name"), class_id: Number(form.get("class_id")), exam_date: form.get("exam_date") }) });
            state.examID = String(result.exam.id);
            showFlash("Exam created."); await renderExams();
        } catch (error) { showFlash(error.message, "error"); }
    });
    byId("marks-filter")?.addEventListener("submit", async (event) => {
        event.preventDefault();
        const form = new FormData(event.currentTarget);
        state.examID = String(form.get("exam_id"));
        state.subjectID = String(form.get("subject_id"));
        await renderExams();
    });
    byId("marks-form")?.addEventListener("submit", async (event) => {
        event.preventDefault();
        const fullMarks = Number(new FormData(event.currentTarget).get("full_marks"));
        const entries = [...view.querySelectorAll(".obtained-mark")].filter((input) => input.value.trim() !== "").map((input) => ({ student_id: Number(input.dataset.studentId), obtained_marks: Number(input.value) }));
        if (!entries.length) { showFlash("Enter at least one student's marks.", "error"); return; }
        try {
            const result = await api("/api/marks/bulk", { method: "POST", body: JSON.stringify({ exam_id: Number(state.examID), subject_id: Number(state.subjectID), full_marks: fullMarks, entries }) });
            showFlash(`${result.records_saved} mark record(s) saved.`); await renderExams();
        } catch (error) { showFlash(error.message, "error"); }
    });
}

async function renderResults() {
    const [resultData, progressData] = await Promise.all([api("/api/results"), api("/api/student-progress")]);
    const rows = resultData.results.map((item) => `<tr><td><strong>${escapeHTML(item.exam_name)}</strong><span class="table-subtext">${prettyDate(item.exam_date)}</span></td><td>${escapeHTML(item.subject_name)}</td><td>${safeNumber(item.obtained_marks)}/${safeNumber(item.full_marks)}</td><td><strong>${safeNumber(item.percentage)}%</strong></td></tr>`);
    const item = progressData.students[0];
    const summary = item ? `<div class="stats-grid">${statCard("Attendance", item.attendance_percent == null ? "—" : `${safeNumber(item.attendance_percent)}%`, `${item.attendance_records} recorded days`, "✓")}${statCard("Average marks", item.average_mark == null ? "—" : `${safeNumber(item.average_mark)}%`, `${item.assessments} recorded assessments`, "▤")}</div>` : "";
    view.innerHTML = `${summary}<section class="panel"><div class="panel-heading"><h2>My examination results</h2></div>${tableShell(["Exam", "Subject", "Marks", "Percentage"], rows, "No results available", "Your teacher's examination marks will appear here when they are published.")}</section>`;
}

async function renderProgress() {
    const [classData, progressData] = await Promise.all([api("/api/classes"), api(`/api/student-progress${state.progressClassID ? `?class_id=${encodeURIComponent(state.progressClassID)}` : ""}`)]);
    const classOptions = `<option value="">All classes</option>${classData.classes.map((item) => `<option value="${item.id}" ${String(item.id) === state.progressClassID ? "selected" : ""}>${escapeHTML(item.name)} · ${escapeHTML(item.section)}</option>`).join("")}`;
    const rows = progressData.students.map((item) => `<tr>
        <td><strong>${escapeHTML(item.full_name)}</strong><span class="table-subtext">${escapeHTML(item.student_code)} · Roll ${item.roll_number}</span></td>
        <td>${escapeHTML(item.class_name)} ${escapeHTML(item.section)}</td>
        <td>${item.attendance_percent == null ? "—" : `${safeNumber(item.attendance_percent)}%`}<span class="table-subtext">${item.attendance_records} days</span></td>
        <td>${item.average_mark == null ? "—" : `${safeNumber(item.average_mark)}%`}<span class="table-subtext">${item.assessments} marks</span></td>
        <td>${progressStatusBadge(item)}${item.reasons.length ? `<span class="table-subtext">${item.reasons.map(escapeHTML).join(" ")}</span>` : ""}</td>
    </tr>`);
    view.innerHTML = `<section class="panel"><div class="panel-heading"><h2>Student progress report</h2><span class="badge blue">Rule-based indicator</span></div>
        <p class="panel-description">Attendance = (present + late) ÷ recorded days × 100. Average marks = arithmetic mean of recorded subject-mark percentages. A student is flagged below 75% attendance or below 40% average marks. Missing data is labelled insufficient.</p>
        <form id="progress-filter" class="filter-row"><label>Filter by class<select name="class_id">${classOptions}</select></label><button type="submit" class="button secondary">Apply filter</button></form>
        ${tableShell(["Student", "Class", "Attendance", "Average marks", "Indicator / reasons"], rows, "No progress data", "Student records will appear here once the system has students.")}
    </section>`;
    byId("progress-filter").addEventListener("submit", async (event) => {
        event.preventDefault(); state.progressClassID = String(new FormData(event.currentTarget).get("class_id") || ""); await renderProgress();
    });
}

async function renderNotices() {
    const data = await api("/api/notices");
    const canPublish = state.user.role === "admin" || state.user.role === "teacher";
    const cards = data.notices.map((item) => `<article class="notice-card"><h3>${escapeHTML(item.title)}</h3><p>${escapeHTML(item.body)}</p><small>Posted by ${escapeHTML(item.created_by)} · ${escapeHTML(item.created_at)}</small></article>`).join("");
    view.innerHTML = `${canPublish ? `<section class="panel form-panel"><div class="panel-heading"><h2>Publish a notice</h2><span class="badge blue">Admin / Teacher</span></div><form id="notice-form" class="form-stack"><label>Title<input name="title" maxlength="120" required placeholder="Notice title"></label><label>Notice text<textarea name="body" maxlength="3000" required placeholder="Write the announcement clearly..."></textarea></label><div class="form-actions"><button type="submit" class="button primary">Publish notice</button></div></form></section>` : ""}
        <div class="section-toolbar"><h2>School announcements</h2><span class="badge blue">${data.notices.length} notices</span></div>
        <div class="notice-cards">${cards || emptyState("No notices yet", "There are no announcements to display.")}</div>`;
    byId("notice-form")?.addEventListener("submit", async (event) => {
        event.preventDefault(); const form = new FormData(event.currentTarget);
        try { await api("/api/notices", { method: "POST", body: JSON.stringify({ title: form.get("title"), body: form.get("body") }) }); showFlash("Notice published."); await renderNotices(); }
        catch (error) { showFlash(error.message, "error"); }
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
