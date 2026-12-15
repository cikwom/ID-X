const loginView = document.querySelector("#login-view");
const dashboardView = document.querySelector("#dashboard-view");
const loginForm = document.querySelector("#login-form");
const loginError = document.querySelector("#login-error");
const dashboardError = document.querySelector("#dashboard-error");
const identity = document.querySelector("#identity");
const logoutButton = document.querySelector("#logout");
const queueList = document.querySelector("#queue-list");
const queueStatus = document.querySelector("#queue-status");
const roles = {
  platform_admin: ["agencies", "commands", "officers"],
  directory_manager: [],
  verifier: ["agencies", "commands", "officers"],
  auditor: []
};
const queueConfig = {
  agencies: { endpoint: "/api/v1/admin/agencies/review-queue", singular: "agency", name: item => item.name, detail: item => [item.code, item.acronym].filter(Boolean).join(" · "), review: id => `/api/v1/admin/agencies/${id}/review` },
  commands: { endpoint: "/api/v1/admin/commands/review-queue", singular: "command", name: item => item.name, detail: item => [item.agency_name, item.command_type].filter(Boolean).join(" · "), review: id => `/api/v1/admin/commands/${id}/review` },
  officers: { endpoint: "/api/v1/admin/officers/review-queue", singular: "officer", name: item => item.full_name, detail: item => [item.agency_name, item.official_rank_or_title].filter(Boolean).join(" · "), review: id => `/api/v1/admin/officers/${id}/review` }
};
let currentRole = "";
let activeQueue = "agencies";
let queueData = {};

function csrfToken() {
  const entry = document.cookie.split("; ").find(value => value.startsWith("id_x_admin_csrf="));
  return entry ? decodeURIComponent(entry.slice("id_x_admin_csrf=".length)) : "";
}
async function api(path, options = {}) {
  const headers = new Headers(options.headers || {});
  if (options.body) headers.set("Content-Type", "application/json");
  if (options.method && options.method !== "GET" && path !== "/api/v1/admin/login") {
    const token = csrfToken();
    if (!token) throw new Error("Your security token is missing. Sign in again.");
    headers.set("X-ID-X-CSRF-Token", token);
  }
  const response = await fetch(path, { ...options, headers, credentials: "same-origin", cache: "no-store" });
  if (response.status === 204) return null;
  const body = await response.json().catch(() => ({}));
  if (!response.ok) {
    const message = body.error === "authentication_required" ? "Your session has expired. Please sign in again." :
      body.error === "insufficient_permissions" ? "Your administrator role does not allow this action." :
      body.error || `Request failed (${response.status}).`;
    if (response.status === 401) showLogin();
    throw new Error(message);
  }
  return body.data ?? body;
}
function showLogin() {
  loginView.hidden = false;
  dashboardView.hidden = true;
  identity.hidden = true;
  logoutButton.hidden = true;
}
function showDashboard(user) {
  currentRole = user.role;
  queueList.replaceChildren();
  loginView.hidden = true;
  dashboardView.hidden = false;
  identity.textContent = user.email;
  identity.hidden = false;
  logoutButton.hidden = false;
  document.querySelector("#role-chip").textContent = user.role.replaceAll("_", " ");
  document.querySelectorAll(".tab").forEach(tab => {
    const allowed = roles[currentRole]?.includes(tab.dataset.queue) ?? false;
    tab.hidden = !allowed;
  });
  const first = document.querySelector(".tab:not([hidden])");
  if (first) activateQueue(first.dataset.queue);
  else {
    queueStatus.textContent = currentRole === "directory_manager"
      ? "Directory submission forms are the next dashboard module. You can view summary counts here."
      : "This role has read-only access to dashboard summary. Review queues are not enabled for this role.";
  }
}
function setText(id, value) { document.getElementById(id).textContent = String(value ?? 0); }
async function loadSummary() {
  const data = await api("/api/v1/admin/dashboard/summary");
  setText("pending-agencies", data.pending_agencies);
  setText("pending-commands", data.pending_commands);
  setText("pending-officers", data.pending_officers);
  const total = Number(data.published_agencies || 0) + Number(data.published_commands || 0) + Number(data.published_officers || 0);
  setText("published-total", total);
  setText("published-detail", `${data.published_agencies || 0} agencies · ${data.published_commands || 0} commands · ${data.published_officers || 0} officers`);
}
function activateQueue(name) {
  activeQueue = name;
  document.querySelectorAll(".tab").forEach(tab => {
    const active = tab.dataset.queue === name;
    tab.classList.toggle("active", active);
    tab.setAttribute("aria-selected", String(active));
  });
  loadQueue(name);
}
function appendText(parent, tag, text, className) {
  const node = document.createElement(tag);
  node.textContent = text || "";
  if (className) node.className = className;
  parent.append(node);
  return node;
}
function renderQueue(name, items) {
  queueList.replaceChildren();
  setText({agencies:"agency-count",commands:"command-count",officers:"officer-count"}[name], items.length);
  queueStatus.textContent = items.length ? `${items.length} submission${items.length === 1 ? "" : "s"} awaiting review` : "No submissions are waiting in this queue.";
  for (const item of items) {
    const config = queueConfig[name];
    const card = document.createElement("article");
    card.className = "queue-card";
    const info = document.createElement("div");
    appendText(info, "h3", config.name(item) || "Unnamed submission");
    appendText(info, "p", config.detail(item));
    appendText(info, "p", `Source: ${item.source_title || "Not provided"}`);
    if (item.source_url) {
      const link = document.createElement("a");
      link.href = item.source_url;
      link.target = "_blank";
      link.rel = "noopener noreferrer";
      link.textContent = "Open supporting source ↗";
      info.append(link);
    }
    const note = document.createElement("input");
    note.className = "note-input";
    note.maxLength = 2000;
    note.placeholder = "Optional internal review note";
    note.setAttribute("aria-label", "Optional internal review note");
    info.append(note);
    const actions = document.createElement("div");
    actions.className = "queue-actions";
    const approve = document.createElement("button");
    approve.className = "button approve";
    approve.textContent = "Approve";
    approve.addEventListener("click", () => reviewItem(name, item.id, "approved", note.value, approve, reject));
    const reject = document.createElement("button");
    reject.className = "button reject";
    reject.textContent = "Reject";
    reject.addEventListener("click", () => reviewItem(name, item.id, "rejected", note.value, approve, reject));
    actions.append(approve, reject);
    card.append(info, actions);
    queueList.append(card);
  }
}
async function loadQueue(name) {
  queueList.replaceChildren();
  queueStatus.textContent = "Loading review queue…";
  if (!roles[currentRole]?.includes(name)) {
    queueStatus.textContent = "Your role does not have access to this review queue.";
    return;
  }
  try {
    const data = await api(queueConfig[name].endpoint);
    queueData[name] = Array.isArray(data) ? data : [];
    renderQueue(name, queueData[name]);
  } catch (error) {
    queueStatus.textContent = error.message;
  }
}
async function reviewItem(name, id, decision, note, approve, reject) {
  if (!window.confirm(`${decision === "approved" ? "Approve" : "Reject"} this ${queueConfig[name].singular}? This decision will be recorded in the audit log.`)) return;
  approve.disabled = reject.disabled = true;
  try {
    await api(queueConfig[name].review(id), { method: "POST", body: JSON.stringify({ decision, note }) });
    await Promise.all([loadSummary(), loadQueue(name)]);
  } catch (error) {
    dashboardError.textContent = error.message;
    dashboardError.hidden = false;
    approve.disabled = reject.disabled = false;
  }
}
loginForm.addEventListener("submit", async event => {
  event.preventDefault();
  loginError.hidden = true;
  const submit = loginForm.querySelector("button[type=submit]");
  submit.disabled = true;
  try {
    const data = await api("/api/v1/admin/login", {
      method: "POST",
      body: JSON.stringify({ email: loginForm.elements.email.value.trim(), password: loginForm.elements.password.value })
    });
    loginForm.reset();
    showDashboard(data);
    await loadSummary();
  } catch (error) {
    loginError.textContent = error.message === "invalid_credentials" ? "Email or password is incorrect." : error.message;
    loginError.hidden = false;
  } finally {
    submit.disabled = false;
  }
});
logoutButton.addEventListener("click", async () => {
  try { await api("/api/v1/admin/logout", { method: "POST" }); } catch (error) {
    dashboardError.textContent = error.message;
    dashboardError.hidden = false;
  }
  showLogin();
});
document.querySelectorAll(".tab").forEach(tab => tab.addEventListener("click", () => activateQueue(tab.dataset.queue)));
document.querySelector("#refresh").addEventListener("click", async () => {
  dashboardError.hidden = true;
  try { await loadSummary(); await loadQueue(activeQueue); }
  catch (error) { dashboardError.textContent = error.message; dashboardError.hidden = false; }
});
(async function init() {
  try {
    const user = await api("/api/v1/admin/me");
    showDashboard(user);
    await loadSummary();
  } catch {
    showLogin();
  }
})();
