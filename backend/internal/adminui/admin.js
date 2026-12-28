const loginView = document.querySelector("#login-view");
const dashboardView = document.querySelector("#dashboard-view");
const loginForm = document.querySelector("#login-form");
const loginError = document.querySelector("#login-error");
const dashboardError = document.querySelector("#dashboard-error");
const identity = document.querySelector("#identity");
const logoutButton = document.querySelector("#logout");
const queueList = document.querySelector("#queue-list");
const queueStatus = document.querySelector("#queue-status");
const complaintWorkspace = document.querySelector("#complaint-workspace");
const complaintQueueList = document.querySelector("#complaint-queue-list");
const complaintQueueStatus = document.querySelector("#complaint-queue-status");
const complaintDetailPanel = document.querySelector("#complaint-detail-panel");
const complaintDetailContent = document.querySelector("#complaint-detail-content");
const complaintContactPanel = document.querySelector("#complaint-contact-panel");
const complaintContactForm = document.querySelector("#complaint-contact-form");
const complaintContactStatus = document.querySelector("#complaint-contact-status");
const complaintContactResult = document.querySelector("#complaint-contact-result");
const complaintAuditPanel = document.querySelector("#complaint-audit-panel");
const complaintAuditContent = document.querySelector("#complaint-audit-content");
const complaintEvidenceContent = document.querySelector("#complaint-evidence-content");
const retentionWorkspace = document.querySelector("#retention-workspace");
const retentionDryRunButton = document.querySelector("#retention-dry-run");
const retentionStatus = document.querySelector("#retention-status");
const retentionResults = document.querySelector("#retention-results");
let currentComplaintID = "";

const roles = {
  platform_admin: ["agencies", "commands", "officers", "agencies-publish", "commands-publish", "officers-publish", "complaints"],
  directory_manager: ["agencies-publish", "commands-publish", "officers-publish"],
  verifier: ["agencies", "commands", "officers"],
  auditor: ["complaints"],
  case_manager: ["complaints"],
  privacy_officer: ["complaints"]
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
  clearComplaintPanels();
  complaintWorkspace.hidden = true;
  loginView.hidden = false;
  dashboardView.hidden = true;
  if (retentionWorkspace) retentionWorkspace.hidden = true;
  identity.hidden = true;
  logoutButton.hidden = true;
}
function showDashboard(user) {
  currentRole = user.role;
  if (retentionWorkspace) retentionWorkspace.hidden = currentRole !== "platform_admin";
  if (retentionResults) retentionResults.replaceChildren();
  if (retentionStatus) retentionStatus.textContent = "No retention review has been run in this session.";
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
  document.querySelector(".stats-grid").hidden = ["case_manager", "privacy_officer"].includes(currentRole);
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
  document.querySelectorAll(".tab").forEach(tab => {
    const active = tab.dataset.queue === name;
    tab.classList.toggle("active", active);
    tab.setAttribute("aria-selected", String(active));
  });
  clearComplaintPanels();
  if (name === "complaints") {
    document.querySelector("#queue-heading").textContent = "Complaint cases";
    document.querySelector("#queue-eyebrow").textContent = "RESTRICTED CASE HANDLING";
    queueStatus.hidden = true;
    queueList.hidden = true;
    complaintWorkspace.hidden = false;
    loadComplaintQueue();
    return;
  }
  complaintWorkspace.hidden = true;
  queueStatus.hidden = false;
  queueList.hidden = false;
  const config = queueConfig[name];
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
function clearComplaintPanels() {
  currentComplaintID = "";
  complaintDetailPanel.hidden = true;
  complaintContactPanel.hidden = true;
  complaintAuditPanel.hidden = true;
  const evidencePanel = document.querySelector("#complaint-evidence-panel");
  if (evidencePanel) evidencePanel.hidden = true;
  complaintDetailContent.replaceChildren();
  complaintContactResult.replaceChildren();
  complaintContactResult.hidden = true;
  complaintContactForm.reset();
  complaintContactStatus.textContent = "";
  complaintAuditContent.replaceChildren();
  if (complaintEvidenceContent) complaintEvidenceContent.replaceChildren();
}
function complaintActionButton(label, className, action) {
  const button = document.createElement("button");
  button.type = "button";
  button.className = className || "button button-outline";
  button.textContent = label;
  button.addEventListener("click", action);
  return button;
}
async function loadComplaintQueue() {
  complaintQueueList.replaceChildren();
  complaintQueueStatus.textContent = "Loading complaint cases…";
  try {
    const items = await api("/api/v1/admin/complaints/review-queue");
    const cases = Array.isArray(items) ? items : [];
    setText("complaint-count", cases.length);
    complaintQueueStatus.textContent = cases.length
      ? cases.length + " active case" + (cases.length === 1 ? "" : "s") + " · metadata only until you open an authorised action."
      : "No active complaint cases.";
    renderComplaintQueue(cases);
  } catch (error) {
    complaintQueueStatus.textContent = error.message;
  }
}
function renderComplaintQueue(items) {
  complaintQueueList.replaceChildren();
  const canViewCase = ["platform_admin", "case_manager"].includes(currentRole);
  const canViewContact = ["platform_admin", "privacy_officer"].includes(currentRole);
  const canViewAudit = ["platform_admin", "case_manager", "privacy_officer", "auditor"].includes(currentRole);
  for (const item of items) {
    const card = document.createElement("article");
    card.className = "queue-card complaint-card";
    const info = document.createElement("div");
    appendText(info, "h3", "Case ending " + (item.case_reference_hint || "----"));
    appendText(info, "p", [item.status, item.reporter_mode, item.agency].filter(Boolean).join(" · "));
    appendText(info, "p", [item.jurisdiction, item.location_type].filter(Boolean).join(" · "));
    appendText(info, "p", "Encounter: " + [item.encounter_date || "Date not provided", item.approximate_time || ""].filter(Boolean).join(" "));
    appendText(info, "p", "Officer identification: " + (item.officer_identification_status || "unknown"));
    appendText(info, "p", "Received: " + new Date(item.created_at).toLocaleString());
    const actions = document.createElement("div");
    actions.className = "queue-actions";
    if (canViewCase) {
      actions.append(complaintActionButton("Review case", "button button-outline", () => loadComplaintDetail(item.id)));
    }
    if (canViewContact && item.reporter_mode === "confidential") {
      actions.append(complaintActionButton("Contact access", "button button-outline", () => showComplaintContact(item.id)));
    }
    if (canViewAudit) {
      actions.append(complaintActionButton("Audit trail", "button button-outline", () => loadComplaintAudit(item.id)));
    }
    card.append(info, actions);
    complaintQueueList.append(card);
  }
}
async function downloadComplaintEvidence(complaintID, item, button) {
  if (!window.confirm("Download this clean, access-controlled evidence file? This access is recorded in the audit history.")) return;
  button.disabled = true;
  try {
    const response = await fetch("/api/v1/admin/complaints/" + encodeURIComponent(complaintID) + "/evidence/" + encodeURIComponent(item.id), {
      credentials: "same-origin", cache: "no-store", headers: {Accept: "*/*"}
    });
    if (!response.ok) {
      const body = await response.json().catch(() => ({}));
      if (response.status === 401) showLogin();
      throw new Error(body.error || "Evidence download failed (" + response.status + ").");
    }
    const blob = await response.blob();
    const extension = ({
      "image/jpeg":"jpg", "image/png":"png", "image/webp":"webp", "image/heic":"heic",
      "video/mp4":"mp4", "video/webm":"webm", "application/pdf":"pdf"
    })[item.media_type] || "bin";
    const url = URL.createObjectURL(blob);
    const link = document.createElement("a");
    link.href = url;
    link.download = "id-x-evidence-" + item.id.slice(0, 8) + "." + extension;
    document.body.append(link);
    link.click();
    link.remove();
    setTimeout(() => URL.revokeObjectURL(url), 1000);
  } catch (error) {
    complaintEvidenceContent.textContent = error.message;
  } finally {
    button.disabled = false;
  }
}
async function loadComplaintEvidence(id) {
  const panel = document.querySelector("#complaint-evidence-panel");
  if (!panel || !complaintEvidenceContent) return;
  panel.hidden = false;
  complaintEvidenceContent.textContent = "Loading evidence manifest…";
  try {
    const items = await api("/api/v1/admin/complaints/" + encodeURIComponent(id) + "/evidence");
    complaintEvidenceContent.replaceChildren();
    if (!Array.isArray(items) || items.length === 0) {
      complaintEvidenceContent.textContent = "No evidence files are attached to this case.";
      return;
    }
    for (const item of items) {
      const card = document.createElement("article");
      card.className = "evidence-admin-item";
      appendText(card, "strong", item.media_type || "Evidence file");
      appendText(card, "p", (Number(item.byte_size || 0) / (1024 * 1024)).toFixed(2) + " MiB · " + new Date(item.created_at).toLocaleString());
      const state = String(item.scan_status || "unknown");
      const stateLabel = state === "clean" ? "Clean — available for authorised download"
        : state === "rejected" ? "Rejected — download blocked"
        : "Pending malware scan — download blocked";
      appendText(card, "p", stateLabel, "evidence-scan-state " + state);
      if (state === "clean") {
        const download = complaintActionButton("Download clean evidence", "button button-outline", () => downloadComplaintEvidence(id, item, download));
        card.append(download);
      }
      complaintEvidenceContent.append(card);
    }
  } catch (error) {
    complaintEvidenceContent.textContent = error.message;
  }
}
async function loadComplaintDetail(id) {
  clearComplaintPanels();
  currentComplaintID = id;
  complaintDetailPanel.hidden = false;
  complaintDetailContent.textContent = "Loading restricted case details…";
  try {
    const data = await api("/api/v1/admin/complaints/" + encodeURIComponent(id));
    complaintDetailContent.replaceChildren();
    appendText(complaintDetailContent, "p", "Case ending " + (data.case_reference_hint || "----") + " · " + data.status, "case-meta");
    const fields = [
      ["Reporter mode", data.reporter_mode],
      ["Agency", data.agency],
      ["Jurisdiction", data.jurisdiction],
      ["Encounter location", data.location_type],
      ["Landmark", data.landmark],
      ["Road / checkpoint / station", data.location_details],
      ["Encounter date", data.encounter_date],
      ["Approximate time", data.approximate_time],
      ["Officer identification", data.officer_identification_status],
      ["Officer name", data.officer_name],
      ["Service number", data.service_number],
      ["Officer description", data.officer_description],
      ["Unit / vehicle details", data.unit_vehicle_details],
      ["Witness details (consented)", data.witness_details],
      ["Witness consent confirmation recorded", data.witness_consent_confirmed ? "Yes" : "No"]
    ];
    const list = document.createElement("dl");
    list.className = "complaint-fields";
    for (const entry of fields) {
      appendText(list, "dt", entry[0]);
      appendText(list, "dd", entry[1] || "Not provided");
    }
    complaintDetailContent.append(list);
    appendText(complaintDetailContent, "h4", "Report narrative");
    appendText(complaintDetailContent, "p", data.narrative || "No narrative supplied.", "complaint-narrative");
    if (data.status === "received" && ["platform_admin", "case_manager"].includes(currentRole)) {
      const markReview = complaintActionButton("Mark as under ID-X review", "button button-primary", async () => {
        markReview.disabled = true;
        try {
          await api("/api/v1/admin/complaints/" + encodeURIComponent(id) + "/status", {
            method: "POST",
            body: JSON.stringify({ status: "under_review" })
          });
          await Promise.all([loadComplaintQueue(), loadComplaintDetail(id)]);
          dashboardError.hidden = true;
        } catch (error) {
          dashboardError.textContent = error.message;
          dashboardError.hidden = false;
          markReview.disabled = false;
        }
      });
      complaintDetailContent.append(markReview);
      appendText(complaintDetailContent, "p", "This changes only the ID-X review status. It does not refer the report to an agency.", "muted");
    }
    await loadComplaintEvidence(id);
  } catch (error) {
    complaintDetailContent.textContent = error.message;
  }
}
function showComplaintContact(id) {
  clearComplaintPanels();
  currentComplaintID = id;
  complaintContactPanel.hidden = false;
  complaintContactStatus.textContent = "Choose and record a reason before revealing contact details.";
}
async function loadComplaintAudit(id) {
  clearComplaintPanels();
  currentComplaintID = id;
  complaintAuditPanel.hidden = false;
  complaintAuditContent.textContent = "Loading audit history…";
  try {
    const items = await api("/api/v1/admin/complaints/" + encodeURIComponent(id) + "/audit");
    complaintAuditContent.replaceChildren();
    if (!Array.isArray(items) || items.length === 0) {
      complaintAuditContent.textContent = "No audit events are available.";
      return;
    }
    for (const item of items) {
      const entry = document.createElement("article");
      entry.className = "audit-item";
      appendText(entry, "b", item.action || "Action");
      appendText(entry, "p", [item.actor_type, item.actor, item.outcome].filter(Boolean).join(" · "));
      appendText(entry, "small", new Date(item.created_at).toLocaleString());
      if (item.metadata && Object.keys(item.metadata).length) {
        appendText(entry, "p", JSON.stringify(item.metadata), "audit-metadata");
      }
      complaintAuditContent.append(entry);
    }
  } catch (error) {
    complaintAuditContent.textContent = error.message;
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
    if (!["case_manager", "privacy_officer"].includes(currentRole)) await loadSummary();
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
document.querySelector("#close-complaint-detail").addEventListener("click", clearComplaintPanels);
document.querySelector("#close-complaint-contact").addEventListener("click", clearComplaintPanels);
document.querySelector("#close-complaint-audit").addEventListener("click", clearComplaintPanels);
if (retentionDryRunButton) {
  retentionDryRunButton.addEventListener("click", async () => {
    retentionDryRunButton.disabled = true;
    retentionStatus.textContent = "Calculating retention candidates. No data will be deleted.";
    retentionResults.replaceChildren();
    try {
      const result = await api("/api/v1/admin/retention/dry-run", {method:"POST", body:JSON.stringify({})});
      retentionStatus.textContent = "Dry run " + result.run_id + " completed at " + new Date(result.created_at).toLocaleString() +
        ". Active legal holds: " + result.active_legal_hold_count + ". No records were deleted.";
      for (const item of result.categories || []) {
        const card = document.createElement("article");
        card.className = "retention-result-card";
        appendText(card, "strong", item.category.replaceAll("_", " "));
        appendText(card, "p", "Policy: " + item.policy_status.replaceAll("_", " "));
        appendText(card, "p", "Older-than-policy candidates: " + item.candidate_count + " · Purgeable: " + item.purgeable_count);
        appendText(card, "p", item.blocker, "muted");
        retentionResults.append(card);
      }
    } catch (error) {
      retentionStatus.textContent = error.message;
    } finally {
      retentionDryRunButton.disabled = false;
    }
  });
}
complaintContactForm.addEventListener("submit", async event => {
  event.preventDefault();
  if (!currentComplaintID) return;
  const reasonCode = new FormData(complaintContactForm).get("reason_code");
  if (!reasonCode) {
    complaintContactStatus.textContent = "Choose a reason before continuing.";
    return;
  }
  const submit = complaintContactForm.querySelector("button[type=submit]");
  submit.disabled = true;
  complaintContactStatus.textContent = "Recording access and retrieving encrypted contact…";
  complaintContactResult.replaceChildren();
  complaintContactResult.hidden = true;
  try {
    const data = await api("/api/v1/admin/complaints/" + encodeURIComponent(currentComplaintID) + "/contact", {
      method: "POST",
      body: JSON.stringify({ reason_code: reasonCode })
    });
    appendText(complaintContactResult, "p", "Preferred contact: " + (data.preferred_contact || "Not specified"));
    appendText(complaintContactResult, "p", "Email: " + (data.email || "Not provided"));
    appendText(complaintContactResult, "p", "Phone: " + (data.phone || "Not provided"));
    complaintContactResult.hidden = false;
    complaintContactStatus.textContent = "Access recorded in the complaint audit trail. Close this panel when finished.";
  } catch (error) {
    complaintContactStatus.textContent = error.message;
  } finally {
    submit.disabled = false;
  }
});
document.querySelector("#refresh").addEventListener("click", async () => {
  dashboardError.hidden = true;
  try {
    if (!["case_manager", "privacy_officer"].includes(currentRole)) await loadSummary();
    if (activeQueue === "complaints") { clearComplaintPanels(); await loadComplaintQueue(); }
    else await loadQueue(activeQueue);
  } catch (error) { dashboardError.textContent = error.message; dashboardError.hidden = false; }
});
(async function init() {
  try {
    const user = await api("/api/v1/admin/me");
    showDashboard(user);
    if (!["case_manager", "privacy_officer"].includes(currentRole)) await loadSummary();
  } catch { showLogin(); }
})();
