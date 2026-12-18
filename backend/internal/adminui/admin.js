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
  platform_admin: ["agencies", "commands", "officers", "agencies-publish", "commands-publish", "officers-publish"],
  directory_manager: ["agencies-publish", "commands-publish", "officers-publish"],
  verifier: ["agencies", "commands", "officers"],
  auditor: []
};
const queueConfig = {
  agencies: { endpoint: "/api/v1/admin/agencies/review-queue", singular: "agency", label: "Agencies", name: item => item.name, detail: item => [item.code, item.acronym].filter(Boolean).join(" · "), action: id => `/api/v1/admin/agencies/${id}/review`, mode: "review", count: "agency-count" },
  commands: { endpoint: "/api/v1/admin/commands/review-queue", singular: "command", label: "Commands", name: item => item.name, detail: item => [item.agency_name, item.command_type].filter(Boolean).join(" · "), action: id => `/api/v1/admin/commands/${id}/review`, mode: "review", count: "command-count" },
  officers: { endpoint: "/api/v1/admin/officers/review-queue", singular: "officer", label: "Officers", name: item => item.full_name, detail: item => [item.agency_name, item.official_rank_or_title].filter(Boolean).join(" · "), action: id => `/api/v1/admin/officers/${id}/review`, mode: "review", count: "officer-count" },
  "agencies-publish": { endpoint: "/api/v1/admin/agencies/publication-queue", singular: "agency", label: "Agencies ready to publish", name: item => item.name, detail: item => [item.code, item.acronym].filter(Boolean).join(" · "), action: id => `/api/v1/admin/agencies/${id}/publish`, mode: "publish", count: "agency-publish-count" },
  "commands-publish": { endpoint: "/api/v1/admin/commands/publication-queue", singular: "command", label: "Commands ready to publish", name: item => item.name, detail: item => [item.agency_name, item.command_type].filter(Boolean).join(" · "), action: id => `/api/v1/admin/commands/${id}/publish`, mode: "publish", count: "command-publish-count" },
  "officers-publish": { endpoint: "/api/v1/admin/officers/publication-queue", singular: "officer", label: "Officers ready to publish", name: item => item.full_name, detail: item => [item.agency_name, item.official_rank_or_title].filter(Boolean).join(" · "), action: id => `/api/v1/admin/officers/${id}/publish`, mode: "publish", count: "officer-publish-count" }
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
  const canSubmit = ["platform_admin", "directory_manager"].includes(currentRole);
  document.querySelector("#submit-workspace").hidden = !canSubmit;
  if (canSubmit) {
    loadSubmissionAgencies();
    loadSubmissionJurisdictions();
  }
  loginView.hidden = true;
  dashboardView.hidden = false;
  identity.textContent = user.email;
  identity.hidden = false;
  logoutButton.hidden = false;
  document.querySelector("#role-chip").textContent = user.role.replaceAll("_", " ");
  document.querySelectorAll(".tab").forEach(tab => {
    tab.hidden = !(roles[currentRole]?.includes(tab.dataset.queue) ?? false);
  });
  const first = document.querySelector(".tab:not([hidden])");
  if (first) activateQueue(first.dataset.queue);
  else queueStatus.textContent = "This role has read-only access to dashboard summary.";
}
function setText(id, value) { document.getElementById(id).textContent = String(value ?? 0); }
async function loadSummary() {
  const data = await api("/api/v1/admin/dashboard/summary");
  setText("pending-agencies", data.pending_agencies);
  setText("pending-commands", data.pending_commands);
  setText("pending-officers", data.pending_officers);
  setText("unpublished-agencies", data.unpublished_agencies);
  setText("unpublished-commands", data.unpublished_commands);
  setText("unpublished-officers", data.unpublished_officers);
  const total = Number(data.published_agencies || 0) + Number(data.published_commands || 0) + Number(data.published_officers || 0);
  setText("published-total", total);
  setText("published-detail", `${data.published_agencies || 0} agencies · ${data.published_commands || 0} commands · ${data.published_officers || 0} officers`);
}
function activateQueue(name) {
  activeQueue = name;
  const config = queueConfig[name];
  document.querySelectorAll(".tab").forEach(tab => {
    const active = tab.dataset.queue === name;
    tab.classList.toggle("active", active);
    tab.setAttribute("aria-selected", String(active));
  });
  document.querySelector("#queue-heading").textContent = config.mode === "publish" ? "Ready for publication" : "Review submissions";
  document.querySelector("#queue-eyebrow").textContent = config.mode === "publish" ? "PUBLICATION WORKFLOW" : "VERIFICATION WORKFLOW";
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
  const config = queueConfig[name];
  queueList.replaceChildren();
  setText(config.count, items.length);
  queueStatus.textContent = items.length
    ? `${items.length} ${config.singular}${items.length === 1 ? "" : "s"} ${config.mode === "publish" ? "verified and awaiting publication" : "awaiting independent review"}`
    : config.mode === "publish" ? "No verified records are waiting for publication." : "No submissions are waiting in this review queue.";
  for (const item of items) {
    const card = document.createElement("article");
    card.className = "queue-card";
    const info = document.createElement("div");
    appendText(info, "h3", config.name(item) || "Unnamed record");
    appendText(info, "p", config.detail(item));
    appendText(info, "p", `Approved source: ${item.source_title || "Not provided"}`);
    if (item.source_url) {
      const link = document.createElement("a");
      link.href = item.source_url;
      link.target = "_blank";
      link.rel = "noopener noreferrer";
      link.textContent = "Open supporting source ↗";
      info.append(link);
    }
    const actions = document.createElement("div");
    actions.className = "queue-actions";
    if (config.mode === "review") {
      const note = document.createElement("input");
      note.className = "note-input";
      note.maxLength = 2000;
      note.placeholder = "Optional internal review note";
      note.setAttribute("aria-label", "Optional internal review note");
      info.append(note);
      const approve = document.createElement("button");
      approve.className = "button approve";
      approve.textContent = "Approve";
      const reject = document.createElement("button");
      reject.className = "button reject";
      reject.textContent = "Reject";
      approve.addEventListener("click", () => reviewItem(name, item.id, "approved", note.value, approve, reject));
      reject.addEventListener("click", () => reviewItem(name, item.id, "rejected", note.value, approve, reject));
      actions.append(approve, reject);
    } else {
      const publish = document.createElement("button");
      publish.className = "button approve";
      publish.textContent = "Publish record";
      publish.addEventListener("click", () => publishItem(name, item.id, publish));
      actions.append(publish);
    }
    card.append(info, actions);
    queueList.append(card);
  }
}
async function loadQueue(name) {
  const config = queueConfig[name];
  queueList.replaceChildren();
  queueStatus.textContent = "Loading records…";
  if (!roles[currentRole]?.includes(name)) {
    queueStatus.textContent = "Your role does not have access to this queue.";
    return;
  }
  try {
    const data = await api(config.endpoint);
    queueData[name] = Array.isArray(data) ? data : [];
    renderQueue(name, queueData[name]);
  } catch (error) {
    queueStatus.textContent = error.message;
  }
}
async function reviewItem(name, id, decision, note, approve, reject) {
  const config = queueConfig[name];
  if (!window.confirm(`${decision === "approved" ? "Approve" : "Reject"} this ${config.singular}? This decision will be recorded in the audit log.`)) return;
  approve.disabled = reject.disabled = true;
  try {
    await api(config.action(id), { method: "POST", body: JSON.stringify({ decision, note }) });
    await Promise.all([loadSummary(), loadQueue(name)]);
  } catch (error) {
    dashboardError.textContent = error.message;
    dashboardError.hidden = false;
    approve.disabled = reject.disabled = false;
  }
}
async function publishItem(name, id, button) {
  const config = queueConfig[name];
  if (!window.confirm(`Publish this verified ${config.singular}? It will become visible in the public directory. This action is audited.`)) return;
  button.disabled = true;
  try {
    await api(config.action(id), { method: "POST" });
    await Promise.all([loadSummary(), loadQueue(name)]);
  } catch (error) {
    dashboardError.textContent = error.message;
    dashboardError.hidden = false;
    button.disabled = false;
  }
}

async function loadSubmissionAgencies() {
  const selects = [document.querySelector("#command-agency-id"), document.querySelector("#officer-agency-id")];
  try {
    const agencies = await api("/api/v1/agencies");
    for (const select of selects) {
      select.replaceChildren();
      const placeholder = document.createElement("option");
      placeholder.value = "";
      placeholder.textContent = agencies.length ? "Choose a published agency" : "No published agencies available yet";
      select.append(placeholder);
      for (const agency of agencies) {
        const option = document.createElement("option");
        option.value = agency.id;
        option.textContent = agency.acronym ? `${agency.name} (${agency.acronym})` : agency.name;
        select.append(option);
      }
      select.disabled = agencies.length === 0;
    }
  } catch (error) {
    for (const select of selects) {
      select.replaceChildren();
      const option = document.createElement("option");
      option.value = "";
      option.textContent = error.message;
      select.append(option);
      select.disabled = true;
    }
  }
}

async function loadSubmissionJurisdictions() {
  const selectors = [
    {
      state: document.querySelector("#command-jurisdiction-state"),
      lga: document.querySelector("#command-jurisdiction-lga"),
      hidden: document.querySelector("#command-jurisdiction-id")
    },
    {
      state: document.querySelector("#officer-jurisdiction-state"),
      lga: document.querySelector("#officer-jurisdiction-lga"),
      hidden: document.querySelector("#officer-jurisdiction-id")
    }
  ];
  try {
    const states = await api("/api/v1/jurisdictions/states");
    for (const selector of selectors) {
      selector.state.replaceChildren();
      const placeholder = document.createElement("option");
      placeholder.value = "";
      placeholder.textContent = "Choose a state or FCT";
      selector.state.append(placeholder);
      for (const state of states) {
        const option = document.createElement("option");
        option.value = state.id;
        option.textContent = state.name;
        selector.state.append(option);
      }
      selector.state.disabled = states.length === 0;
      selector.lga.replaceChildren();
      const lgaPlaceholder = document.createElement("option");
      lgaPlaceholder.value = "";
      lgaPlaceholder.textContent = "Choose a state first";
      selector.lga.append(lgaPlaceholder);
      selector.lga.disabled = true;
      selector.hidden.value = "";
      selector.state.onchange = () => loadSubmissionLGAs(selector);
      selector.lga.onchange = () => {
        selector.hidden.value = selector.lga.value || selector.state.value;
      };
    }
  } catch (error) {
    for (const selector of selectors) {
      selector.state.replaceChildren();
      const option = document.createElement("option");
      option.value = "";
      option.textContent = "Jurisdictions unavailable: " + error.message;
      selector.state.append(option);
      selector.state.disabled = true;
      selector.lga.disabled = true;
      selector.hidden.value = "";
    }
  }
}

async function loadSubmissionLGAs(selector) {
  const stateID = selector.state.value;
  selector.hidden.value = stateID;
  selector.lga.replaceChildren();
  const placeholder = document.createElement("option");
  placeholder.value = "";
  placeholder.textContent = stateID ? "Use the whole state / FCT" : "Choose a state first";
  selector.lga.append(placeholder);
  selector.lga.disabled = !stateID;
  if (!stateID) return;
  try {
    const lgas = await api("/api/v1/jurisdictions/states/" + encodeURIComponent(stateID) + "/lgas");
    for (const lga of lgas) {
      const option = document.createElement("option");
      option.value = lga.id;
      option.textContent = lga.name;
      selector.lga.append(option);
    }
  } catch (error) {
    selector.lga.options[0].textContent = error.message;
    selector.lga.disabled = true;
  }
}

async function loadPublishedCommands(agencyId) {
  const select = document.querySelector("#officer-command-id");
  select.replaceChildren();
  const placeholder = document.createElement("option");
  placeholder.value = "";
  placeholder.textContent = "No command selected";
  select.append(placeholder);
  if (!agencyId) return;
  try {
    const commands = await api(`/api/v1/agencies/${encodeURIComponent(agencyId)}/commands`);
    for (const command of commands) {
      const option = document.createElement("option");
      option.value = command.id;
      option.textContent = command.name;
      select.append(option);
    }
  } catch (error) {
    select.options[0].textContent = error.message;
  }
}
function bindSubmissionForm(formId, endpoint, statusId, successMessage) {
  const form = document.getElementById(formId);
  const status = document.getElementById(statusId);
  form.addEventListener("submit", async event => {
    event.preventDefault();
    status.classList.remove("error");
    status.textContent = "Submitting for review…";
    const button = form.querySelector('button[type="submit"]');
    button.disabled = true;
    const sourceField = form.querySelector('[name="source_id"]');
    const sourceValue = sourceField?.value || "";
    try {
      const payload = Object.fromEntries(new FormData(form).entries());
      const result = await api(endpoint, { method: "POST", body: JSON.stringify(payload) });
      const id = result?.id || result?.agency_id || "";
      status.textContent = id ? `${successMessage} Record ID: ${id}` : successMessage;
      if (formId === "source-form" && id) {
        status.textContent = `${successMessage} Source ID: ${id}`;
        for (const selector of ["#agency-source-id", "#command-source-id", "#officer-source-id"]) document.querySelector(selector).value = id;
      }
      form.reset();
      if (sourceField) sourceField.value = sourceValue;
      await loadSummary();
    } catch (error) {
      status.textContent = error.message;
      status.classList.add("error");
    } finally {
      button.disabled = false;
    }
  });
}
document.querySelector("#agency-form [name=code]").addEventListener("input", event => {
  event.target.value = event.target.value.toUpperCase().replace(/[^A-Z0-9_]/g, "");
});
document.querySelector("#officer-agency-id").addEventListener("change", event => {
  loadPublishedCommands(event.target.value);
});
bindSubmissionForm("source-form", "/api/v1/admin/sources", "source-form-status", "Source created and awaiting independent review.");
bindSubmissionForm("agency-form", "/api/v1/admin/agencies", "agency-form-status", "Agency submitted as unverified and unpublished.");
bindSubmissionForm("command-form", "/api/v1/admin/commands", "command-form-status", "Command submitted as unverified and unpublished.");
bindSubmissionForm("officer-form", "/api/v1/admin/officers", "officer-form-status", "Officer submitted as unverified and unpublished.");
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
  try { await api("/api/v1/admin/logout", { method: "POST" }); }
  catch (error) { dashboardError.textContent = error.message; dashboardError.hidden = false; }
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
  } catch { showLogin(); }
})();
