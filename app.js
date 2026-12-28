const states = ["Abia","Adamawa","Akwa Ibom","Anambra","Bauchi","Bayelsa","Benue","Borno","Cross River","Delta","Ebonyi","Edo","Ekiti","Enugu","FCT","Gombe","Imo","Jigawa","Kaduna","Kano","Katsina","Kebbi","Kogi","Kwara","Lagos","Nasarawa","Niger","Ogun","Ondo","Osun","Oyo","Plateau","Rivers","Sokoto","Taraba","Yobe","Zamfara"];
const form = document.querySelector("#report-form");
const reportAgency = document.querySelector("#report-agency");
const reportState = document.querySelector("#report-state");
const reportLGA = document.querySelector("#report-lga");
const otherAgencyField = document.querySelector("#other-agency-field");
const formResult = document.querySelector("#form-result");
const routeHint = document.querySelector("#route-hint");
const gpsButton = document.querySelector("#capture-gps");
const clearGpsButton = document.querySelector("#clear-gps");
const gpsStatus = document.querySelector("#gps-status");
const adjustLocationButton = document.querySelector("#adjust-location");
const manualPinFields = document.querySelector("#manual-pin-fields");
const applyPinButton = document.querySelector("#apply-pin");
let capturedIncidentLocation = null;
let selectedLocationCaptureMethod = "unavailable";

function updateLocationProvenance() {
  const method = form.elements.locationCaptureMethod;
  if (capturedIncidentLocation) {
    method.value = selectedLocationCaptureMethod;
    clearGpsButton.disabled = false;
    return;
  }
  clearGpsButton.disabled = true;
  selectedLocationCaptureMethod = form.elements.landmark.value.trim() || form.elements.specificLocation.value.trim()
    ? "manually_described" : "unavailable";
  method.value = selectedLocationCaptureMethod;
}

gpsButton.addEventListener("click", () => {
  if (!navigator.geolocation) {
    gpsStatus.textContent = "This browser does not support location access. You can enter a landmark or road instead.";
    return;
  }
  gpsButton.disabled = true;
  gpsStatus.textContent = "Waiting for your permission and device location…";
  try {
    navigator.geolocation.getCurrentPosition(position => {
      const {latitude, longitude, accuracy} = position.coords;
      if (!Number.isFinite(latitude) || latitude < -90 || latitude > 90 ||
          !Number.isFinite(longitude) || longitude < -180 || longitude > 180 ||
          !Number.isFinite(accuracy) || accuracy < 0) {
        capturedIncidentLocation = null;
        form.elements.pinLatitude.value = "";
        form.elements.pinLongitude.value = "";
        updateLocationProvenance();
        gpsStatus.textContent = "Your device returned an invalid location reading. You can enter a landmark or coordinates manually.";
        gpsButton.disabled = false;
        return;
      }
      capturedIncidentLocation = {
        latitude,
        longitude,
        accuracy_m: accuracy,
        captured_at: new Date(position.timestamp || Date.now()).toISOString()
      };
      selectedLocationCaptureMethod = "device_gps";
      form.elements.pinLatitude.value = latitude;
      form.elements.pinLongitude.value = longitude;
      updateLocationProvenance();
      gpsStatus.textContent = `Location captured on this device (reported accuracy ±${Math.round(accuracy)} m). It will be encrypted before storage if the server accepts the report.`;
      gpsButton.disabled = false;
    }, error => {
      capturedIncidentLocation = null;
      form.elements.pinLatitude.value = "";
      form.elements.pinLongitude.value = "";
      updateLocationProvenance();
      const reason = error.code === error.PERMISSION_DENIED ? "Location permission was denied." :
        error.code === error.POSITION_UNAVAILABLE ? "Your device could not determine its location." :
        "The location request timed out.";
      gpsStatus.textContent = reason + " You can still describe the location manually.";
      gpsButton.disabled = false;
    }, {enableHighAccuracy:true, timeout:12000, maximumAge:0});
  } catch {
    capturedIncidentLocation = null;
    form.elements.pinLatitude.value = "";
    form.elements.pinLongitude.value = "";
    updateLocationProvenance();
    gpsStatus.textContent = "The browser could not start the location request. Check your browser settings or enter the incident location manually.";
    gpsButton.disabled = false;
  }
});

adjustLocationButton.addEventListener("click", () => {
  const willOpen = manualPinFields.hidden;
  manualPinFields.hidden = !willOpen;
  adjustLocationButton.setAttribute("aria-expanded", String(willOpen));
  if (willOpen && capturedIncidentLocation) {
    form.elements.pinLatitude.value = capturedIncidentLocation.latitude;
    form.elements.pinLongitude.value = capturedIncidentLocation.longitude;
  }
});

applyPinButton.addEventListener("click", () => {
  const latitude = form.elements.pinLatitude.valueAsNumber;
  const longitude = form.elements.pinLongitude.valueAsNumber;
  const valid = Number.isFinite(latitude) && latitude >= -90 && latitude <= 90 &&
    Number.isFinite(longitude) && longitude >= -180 && longitude <= 180;
  form.elements.pinLatitude.setCustomValidity(Number.isFinite(latitude) && (latitude < -90 || latitude > 90)
    ? "Latitude must be between -90 and 90." : "");
  form.elements.pinLongitude.setCustomValidity(Number.isFinite(longitude) && (longitude < -180 || longitude > 180)
    ? "Longitude must be between -180 and 180." : "");
  if (!valid) {
    form.elements.pinLatitude.reportValidity();
    form.elements.pinLongitude.reportValidity();
    return;
  }
  capturedIncidentLocation = {latitude, longitude};
  selectedLocationCaptureMethod = "map_pin";
  updateLocationProvenance();
  gpsStatus.textContent = "Coordinate pin set manually. This point is not GPS-verified; check it against your own knowledge before submitting.";
  manualPinFields.hidden = true;
  adjustLocationButton.setAttribute("aria-expanded", "false");
});

clearGpsButton.addEventListener("click", () => {
  capturedIncidentLocation = null;
  selectedLocationCaptureMethod = "unavailable";
  form.elements.pinLatitude.value = "";
  form.elements.pinLongitude.value = "";
  updateLocationProvenance();
  gpsStatus.textContent = "Captured coordinates removed. You can enter a landmark or road instead.";
});

form.elements.landmark.addEventListener("input", updateLocationProvenance);
form.elements.specificLocation.addEventListener("input", updateLocationProvenance);
function validateIncidentTimeInputs() {
  const hasDate = Boolean(form.elements.date.value);
  const hasTime = Boolean(form.elements.time.value);
  const exactWithoutBoth = form.elements.timePrecision.value === "exact" && (!hasDate || !hasTime);
  const timeWithoutDate = hasTime && !hasDate;
  form.elements.date.setCustomValidity(timeWithoutDate
    ? "Add the encounter date when entering a time."
    : exactWithoutBoth ? "Exact time requires both the date and time." : "");
}
form.elements.date.addEventListener("change", validateIncidentTimeInputs);
form.elements.time.addEventListener("change", validateIncidentTimeInputs);
form.elements.timePrecision.addEventListener("change", validateIncidentTimeInputs);

function toggleFields() {
  const identity = form.querySelector('input[name="identification"]:checked')?.value;
  document.querySelector("#identity-fields").hidden = identity === "no" || !identity;
  if (identity === "no") {
    form.elements.officerName.value = "";
    form.elements.serviceNumber.value = "";
  }
  const knownWithoutIdentifier = identity === "yes" && !form.elements.officerName.value.trim() && !form.elements.serviceNumber.value.trim();
  form.elements.officerName.setCustomValidity(knownWithoutIdentifier ? "Enter an officer name or service number, or choose partial information." : "");
  const agencyIsOther = form.elements.agency.value === "other";
  otherAgencyField.hidden = !agencyIsOther;
  form.elements.otherAgency.required = agencyIsOther;
  if (!agencyIsOther) form.elements.otherAgency.value = "";
  const confidential = form.querySelector('input[name="privacy"]:checked')?.value === "confidential";
  document.querySelector("#contact-fields").hidden = !confidential;
  const preferred = form.elements.preferredContact.value;
  form.elements.preferredContact.required = confidential;
  form.elements.contactEmail.required = confidential && preferred === "email";
  form.elements.contactPhone.required = confidential && preferred === "phone";
  if (!confidential) {
    form.elements.contactEmail.value = "";
    form.elements.contactPhone.value = "";
    form.elements.preferredContact.value = "";
  }
  form.elements.witnessConsent.required = form.elements.witnessDetails.value.trim().length > 0;
}
form.querySelectorAll('input[name="identification"], input[name="privacy"]').forEach(input => input.addEventListener("change", toggleFields));
form.elements.officerName.addEventListener("input", toggleFields);
form.elements.serviceNumber.addEventListener("input", toggleFields);
form.elements.agency.addEventListener("change", () => {
  toggleFields();
  routeHint.textContent = "ID-X records the agency you select; it does not currently refer reports to agencies. Unlisted agencies can be entered as text and encrypted with the report.";
});
form.elements.preferredContact.addEventListener("change", toggleFields);
form.elements.witnessDetails.addEventListener("input", toggleFields);

async function loadReportLGAs() {
  const stateID = reportState.value;
  fillSelect(reportLGA, [], stateID ? "Loading LGAs…" : "Select state first (optional)");
  reportLGA.disabled = !stateID;
  if (!stateID) return;
  try {
    const lgas = await publicAPI("/api/v1/jurisdictions/states/" + encodeURIComponent(stateID) + "/lgas");
    if (reportState.value !== stateID) return;
    fillSelect(reportLGA, lgas, "Select LGA (optional)", item => item.name);
    reportLGA.disabled = lgas.length === 0;
    if (!lgas.length) reportLGA.options[0].textContent = "No verified LGAs available";
  } catch {
    reportLGA.options[0].textContent = "LGAs unavailable (optional)";
    reportLGA.disabled = true;
  }
}

async function loadReportFilters() {
  try {
    const agencies = await publicAPI("/api/v1/agencies");
    fillSelect(reportAgency, agencies, "Select a verified agency (if known)", item => item.acronym ? item.name + " (" + item.acronym + ")" : item.name);
  } catch {
    fillSelect(reportAgency, [], "Verified agency list unavailable");
  }
  const other = document.createElement("option");
  other.value = "other";
  other.textContent = "Other / not listed";
  reportAgency.append(other);
  const unknown = document.createElement("option");
  unknown.value = "unknown";
  unknown.textContent = "Not sure";
  reportAgency.append(unknown);

  try {
    const stateItems = await publicAPI("/api/v1/jurisdictions/states");
    fillSelect(reportState, stateItems, "Select state / FCT (optional)", item => item.name);
    reportState.disabled = false;
  } catch {
    fillSelect(reportState, [], "State list unavailable (optional)");
    reportState.disabled = true;
  }
  await loadReportLGAs();
}
reportState.addEventListener("change", loadReportLGAs);
form.elements.incidentTimezone.value = Intl.DateTimeFormat().resolvedOptions().timeZone || "Africa/Lagos";
loadReportFilters();
toggleFields();

function friendlyRequestError(error, context) {
  const code = error && error.message ? error.message : "";
  if (code === "complaint_intake_unavailable" || code === "case_status_unavailable") {
    return "Secure reporting is not enabled on this server yet. No report was accepted. Your entries have not been saved.";
  }
  if (code === "invalid_agency") return "That agency is not currently verified and published. Choose Other / not listed or Not sure.";
  if (code === "invalid_jurisdiction") return "The selected state or LGA could not be verified. Clear the location selection or try again.";
  if (code === "directory_validation_unavailable") return "Verified agency or location records are temporarily unavailable. Your report was not accepted; please try again later.";
  if (code === "invalid_complaint" || code === "invalid_request") return "Please check the information and required fields, then try again.";
  if (code === "case_not_found" || code === "invalid_case_reference") return "No case matched that reference. Check the reference and try again.";
  if (error instanceof TypeError || code === "Failed to fetch") {
    return context === "submit"
      ? "We could not confirm whether the server accepted the report. Do not immediately submit it again. If you received a reference, use the status checker; otherwise wait until the connection is reliable before retrying."
      : "The status service could not be reached. Please try again when your connection is available.";
  }
  return context === "submit" ? "The report could not be submitted. Your form entries are still on this page; please try again later." : "The case status could not be checked. Please try again later.";
}

function buildComplaintPayload(data) {
  const agencyChoice = data.get("agency");
  const identification = data.get("identification");
  const locationType = data.get("locationType");
  const payload = {
    reporter_mode: data.get("privacy"),
    agency_unknown: agencyChoice === "unknown",
    agency_other: agencyChoice === "other" ? String(data.get("otherAgency") || "").trim() : "",
    agency_id: agencyChoice !== "other" && agencyChoice !== "unknown" ? agencyChoice : "",
    jurisdiction_id: reportLGA.value || reportState.value || "",
    location_type: locationType,
    landmark: String(data.get("landmark") || "").trim(),
    location_details: String(data.get("specificLocation") || "").trim(),
    encounter_date: data.get("date") || "",
    approximate_time: data.get("time") || "",
    incident_time_precision: !data.get("date") && !data.get("time") ? "unknown" :
      (data.get("date") && data.get("time") && data.get("timePrecision") === "exact" ? "exact" : "approximate"),
    incident_time_source: "reporter",
    incident_timezone: form.elements.incidentTimezone.value || "Africa/Lagos",
    location_capture_method: selectedLocationCaptureMethod,
    incident_location: capturedIncidentLocation,
    officer_identification_status: ({yes:"known",no:"unavailable",partial:"partial"})[identification],
    officer_name: String(data.get("officerName") || "").trim(),
    service_number: String(data.get("serviceNumber") || "").trim(),
    officer_description: String(data.get("officerDescription") || "").trim(),
    unit_vehicle_details: String(data.get("vehicleDetails") || "").trim(),
    witness_details: String(data.get("witnessDetails") || "").trim(),
    witness_consent: Boolean(data.get("witnessConsent")),
    narrative: String(data.get("incident") || "").trim()
  };
  if (payload.reporter_mode === "confidential") {
    payload.reporter_contact = {
      email: String(data.get("contactEmail") || "").trim(),
      phone: String(data.get("contactPhone") || "").trim(),
      preferred_contact: String(data.get("preferredContact") || "")
    };
  }
  return payload;
}

function showAcceptedReport(reference) {
  formResult.replaceChildren();
  formResult.hidden = false;
  const heading = document.createElement("strong");
  heading.textContent = "Your report was accepted by ID-X.";
  const message = document.createElement("p");
  message.textContent = "Keep this private case reference. It is shown only once and is required to check the limited status of your report. ID-X has not referred the report to an agency.";
  const code = document.createElement("code");
  code.className = "case-reference-code";
  code.textContent = reference;
  const copy = document.createElement("button");
  copy.type = "button";
  copy.className = "button button-outline";
  copy.textContent = "Copy case reference";
  const copyStatus = document.createElement("span");
  copyStatus.className = "form-status";
  copyStatus.setAttribute("role", "status");
  copy.addEventListener("click", async () => {
    try {
      await navigator.clipboard.writeText(reference);
      copyStatus.textContent = "Reference copied. Keep it private.";
    } catch {
      copyStatus.textContent = "Copy is unavailable here. Select the reference above and copy it manually.";
    }
  });
  const evidenceUploadStatus = document.createElement("p");
  evidenceUploadStatus.className = "form-status";
  evidenceUploadStatus.setAttribute("role", "status");
  evidenceUploadStatus.textContent = window.IDXEvidence?.hasFiles()
    ? "Sending your selected evidence to the secure, malware-scanned service…"
    : "No evidence files were selected.";
  const retryUpload = document.createElement("button");
  retryUpload.type = "button";
  retryUpload.className = "button button-outline";
  retryUpload.textContent = "Retry remaining evidence uploads";
  retryUpload.hidden = true;
  const uploadEvidence = async () => {
    if (!window.IDXEvidence?.hasFiles()) {
      retryUpload.hidden = true;
      evidenceUploadStatus.textContent = "No evidence files were selected.";
      return {remaining: 0};
    }
    retryUpload.disabled = true;
    evidenceUploadStatus.textContent = "Uploading evidence securely. Files remain private and unavailable until malware scanning completes.";
    try {
      const result = await window.IDXEvidence.upload(reference);
      retryUpload.hidden = result.remaining === 0;
      evidenceUploadStatus.textContent = result.remaining
        ? result.messages.join(" ") + " Select retry to send the remaining files."
        : result.messages.join(" ") + " Evidence receipt is complete; files remain unavailable until the server marks them clean.";
      return result;
    } catch (error) {
      retryUpload.hidden = false;
      evidenceUploadStatus.textContent = error.message + " Your remaining files are still only on this device.";
      return {remaining: 1};
    } finally {
      retryUpload.disabled = false;
    }
  };
  retryUpload.addEventListener("click", uploadEvidence);
  formResult.append(heading, message, code, copy, copyStatus, evidenceUploadStatus, retryUpload);
  formResult.scrollIntoView({behavior:matchMedia("(prefers-reduced-motion: reduce)").matches?"auto":"smooth",block:"center"});
  return uploadEvidence;
}

form.addEventListener("submit", async event => {
  event.preventDefault();
  toggleFields();
  validateIncidentTimeInputs();
  if (!form.reportValidity()) return;
  const submit = form.querySelector('button[type="submit"]');
  submit.disabled = true;
  submit.textContent = "Submitting securely…";
  formResult.hidden = true;
  try {
    const result = await publicAPI("/api/v1/complaints", {
      method: "POST",
      headers: {"Content-Type": "application/json"},
      body: JSON.stringify(buildComplaintPayload(new FormData(form)))
    });
    if (!result.case_reference) throw new Error("submission_response_incomplete");
    const uploadEvidence = showAcceptedReport(result.case_reference);
    const uploadResult = await uploadEvidence();
    if (uploadResult.remaining > 0) window.IDXEvidence?.preserveOnNextReset();
    form.reset();
    capturedIncidentLocation = null;
    selectedLocationCaptureMethod = "unavailable";
    form.elements.pinLatitude.value = "";
    form.elements.pinLongitude.value = "";
    manualPinFields.hidden = true;
    adjustLocationButton.setAttribute("aria-expanded", "false");
    form.elements.incidentTimezone.value = Intl.DateTimeFormat().resolvedOptions().timeZone || "Africa/Lagos";
    gpsStatus.textContent = "GPS is off. You can enter a landmark or road instead; location permission is never requested automatically.";
    updateLocationProvenance();
    toggleFields();
    await loadReportLGAs();
  } catch (error) {
    formResult.replaceChildren();
    formResult.hidden = false;
    const message = document.createElement("p");
    message.textContent = friendlyRequestError(error, "submit");
    formResult.append(message);
    formResult.scrollIntoView({behavior:matchMedia("(prefers-reduced-motion: reduce)").matches?"auto":"smooth",block:"center"});
  } finally {
    submit.disabled = false;
    submit.textContent = "Submit secure report →";
  }
});

const caseStatusForm = document.querySelector("#case-status-form");
const caseStatusMessage = document.querySelector("#case-status-message");
const caseStatusResult = document.querySelector("#case-status-result");
caseStatusForm.addEventListener("submit", async event => {
  event.preventDefault();
  if (!caseStatusForm.reportValidity()) return;
  const enteredReference = String(new FormData(caseStatusForm).get("caseReference") || "").trim();
  const reference = enteredReference.slice(0, 4).toUpperCase() + enteredReference.slice(4);
  const submit = caseStatusForm.querySelector('button[type="submit"]');
  submit.disabled = true;
  caseStatusMessage.textContent = "Checking private case status…";
  caseStatusResult.replaceChildren();
  caseStatusResult.hidden = true;
  try {
    const result = await publicAPI("/api/v1/complaints/status", {
      method: "POST",
      headers: {"Content-Type": "application/json"},
      body: JSON.stringify({case_reference: reference})
    });
    caseStatusResult.replaceChildren();
    const heading = document.createElement("strong");
    heading.textContent = "Case ending " + (result.case_reference_hint || "----");
    const status = document.createElement("p");
    status.className = "case-status-current";
    status.textContent = "Current status: " + String(result.status || "unknown").replaceAll("_", " ");
    caseStatusResult.append(heading, status);
    const events = Array.isArray(result.events) ? result.events : [];
    for (const item of events) {
      const entry = document.createElement("article");
      entry.className = "case-status-event";
      const eventStatus = document.createElement("b");
      eventStatus.textContent = String(item.status || "Update").replaceAll("_", " ");
      const message = document.createElement("p");
      message.textContent = item.public_message || "No public update message.";
      const date = document.createElement("small");
      date.textContent = item.created_at ? new Date(item.created_at).toLocaleString() : "";
      entry.append(eventStatus, message, date);
      caseStatusResult.append(entry);
    }
    caseStatusResult.hidden = false;
    caseStatusMessage.textContent = "Status information loaded. This page does not show the complaint narrative or reporter contact details.";
  } catch (error) {
    caseStatusMessage.textContent = friendlyRequestError(error, "status");
  } finally {
    submit.disabled = false;
  }
});


const directoryForm = document.querySelector("#directory-search-form");
const directoryStatus = document.querySelector("#directory-status");
const directoryResults = document.querySelector("#directory-results");
const directoryAgency = document.querySelector("#directory-agency");
const directoryState = document.querySelector("#directory-state");
const directoryLGA = document.querySelector("#directory-lga");
const directoryCommand = document.querySelector("#directory-command");
const directoryName = document.querySelector("#directory-name");

async function publicAPI(path, options = {}) {
  const response = await fetch(path, {
    ...options,
    headers: { Accept: "application/json", ...(options.headers || {}) },
    cache: "no-store"
  });
  const body = await response.json().catch(() => ({}));
  if (!response.ok) throw new Error(body.error || "Directory service is unavailable.");
  return body.data ?? body;
}

function fillSelect(select, items, placeholder, labelFor) {
  select.replaceChildren();
  const first = document.createElement("option");
  first.value = "";
  first.textContent = placeholder;
  select.append(first);
  for (const item of items) {
    const option = document.createElement("option");
    option.value = item.id;
    option.textContent = labelFor(item);
    select.append(option);
  }
}

async function loadDirectoryCommands() {
  const agencyID = directoryAgency.value;
  fillSelect(directoryCommand, [], "All commands");
  directoryCommand.disabled = !agencyID;
  if (!agencyID) return;
  directoryCommand.options[0].textContent = "Loading commands…";
  try {
    const commands = await publicAPI("/api/v1/agencies/" + encodeURIComponent(agencyID) + "/commands");
    if (directoryAgency.value !== agencyID) return;
    fillSelect(directoryCommand, commands, "All commands", item => item.name);
    directoryCommand.disabled = commands.length === 0;
    if (commands.length === 0) directoryCommand.options[0].textContent = "No published commands";
  } catch {
    directoryCommand.options[0].textContent = "Commands unavailable";
    directoryCommand.disabled = true;
  }
}

async function loadDirectoryLGAs() {
  const stateID = directoryState.value;
  fillSelect(directoryLGA, [], "All LGAs");
  directoryLGA.disabled = !stateID;
  if (!stateID) return;
  directoryLGA.options[0].textContent = "Loading LGAs…";
  try {
    const lgas = await publicAPI("/api/v1/jurisdictions/states/" + encodeURIComponent(stateID) + "/lgas");
    if (directoryState.value !== stateID) return;
    fillSelect(directoryLGA, lgas, "All LGAs", item => item.name);
    directoryLGA.disabled = lgas.length === 0;
    if (lgas.length === 0) directoryLGA.options[0].textContent = "No LGAs available";
  } catch {
    directoryLGA.options[0].textContent = "LGAs unavailable";
    directoryLGA.disabled = true;
  }
}

function renderDirectoryResults(items) {
  directoryResults.replaceChildren();
  if (!items.length) {
    const empty = document.createElement("div");
    empty.className = "directory-empty";
    empty.textContent = "No published, verified officer records match this search. Broaden the filters or check again later. ID-X only displays records that have passed review and explicit publication.";
    directoryResults.append(empty);
    return;
  }

  for (const officer of items) {
    const card = document.createElement("article");
    card.className = "directory-card";
    const heading = document.createElement("h3");
    heading.textContent = officer.name || "Name not available";
    card.append(heading);

    if (officer.rank_or_title) {
      const rank = document.createElement("p");
      rank.className = "directory-rank";
      rank.textContent = officer.rank_or_title;
      card.append(rank);
    }

    const details = document.createElement("dl");
    const fields = [
      ["Agency", officer.agency],
      ["Command / unit", officer.command],
      ["Jurisdiction", officer.jurisdiction]
    ];
    for (const [label, value] of fields) {
      if (!value) continue;
      const term = document.createElement("dt");
      term.textContent = label;
      const description = document.createElement("dd");
      description.textContent = value;
      details.append(term, description);
    }
    card.append(details);
    directoryResults.append(card);
  }
}

async function searchDirectory(event) {
  if (event) event.preventDefault();
  directoryStatus.textContent = "Searching verified public records…";
  directoryResults.replaceChildren();

  const params = new URLSearchParams();
  if (directoryAgency.value) params.set("agency_id", directoryAgency.value);
  if (directoryLGA.value) params.set("jurisdiction_id", directoryLGA.value);
  else if (directoryState.value) params.set("jurisdiction_id", directoryState.value);
  if (directoryCommand.value) params.set("command_id", directoryCommand.value);
  if (directoryName.value.trim()) params.set("q", directoryName.value.trim());

  try {
    const suffix = params.toString();
    const items = await publicAPI("/api/v1/officers" + (suffix ? "?" + suffix : ""));
    renderDirectoryResults(items);
    directoryStatus.textContent = items.length
      ? "Showing " + items.length + (items.length === 50 ? " results (maximum per search)." : " verified officer " + (items.length === 1 ? "record." : "records."))
      : "No matching public records found.";
  } catch {
    directoryStatus.textContent = "The public directory is temporarily unavailable. Please try again later.";
    const error = document.createElement("div");
    error.className = "directory-empty";
    error.textContent = "We could not load directory records. Please retry in a moment.";
    directoryResults.append(error);
  }
}

async function initialiseDirectory() {
  if (!directoryForm) return;
  directoryForm.addEventListener("submit", searchDirectory);
  directoryAgency.addEventListener("change", async () => {
    await loadDirectoryCommands();
    searchDirectory();
  });
  directoryState.addEventListener("change", async () => {
    await loadDirectoryLGAs();
    searchDirectory();
  });
  directoryLGA.addEventListener("change", searchDirectory);
  directoryCommand.addEventListener("change", searchDirectory);
  directoryForm.addEventListener("reset", () => {
    Promise.resolve().then(() => {
      fillSelect(directoryLGA, [], "All LGAs");
      directoryLGA.disabled = true;
      fillSelect(directoryCommand, [], "All commands");
      directoryCommand.disabled = true;
      searchDirectory();
    });
  });

  directoryStatus.textContent = "Loading verified agencies and jurisdictions…";
  try {
    const [agencies, states] = await Promise.all([
      publicAPI("/api/v1/agencies"),
      publicAPI("/api/v1/jurisdictions/states")
    ]);
    fillSelect(directoryAgency, agencies, "All published agencies", item => item.acronym ? item.name + " (" + item.acronym + ")" : item.name);
    fillSelect(directoryState, states, "All states / FCT", item => item.name);
    if (agencies.length === 0) {
      directoryStatus.textContent = "No agencies or officer records have been published yet. The directory will populate only after independent verification and publication.";
      renderDirectoryResults([]);
      return;
    }
    directoryStatus.textContent = "Search the verified directory. Only approved and published officer records are shown.";
    await searchDirectory();
  } catch {
    directoryStatus.textContent = "Directory filters could not be loaded. Please try again later.";
    const error = document.createElement("div");
    error.className = "directory-empty";
    error.textContent = "Verified agency and location filters are temporarily unavailable.";
    directoryResults.append(error);
  }
}

initialiseDirectory();


const encounterLogForm = document.querySelector("#encounter-log-form");
if (encounterLogForm) {
  const logStateSelect = encounterLogForm.querySelector("#log-state");
  const logStatus = encounterLogForm.querySelector("#encounter-log-status");

  for (const state of states) {
    const option = document.createElement("option");
    option.value = state;
    option.textContent = state === "FCT" ? "Federal Capital Territory (FCT)" : state;
    logStateSelect.append(option);
  }

  const noteValue = value => String(value || "").trim() || "Not provided";

  encounterLogForm.addEventListener("submit", event => {
    event.preventDefault();
    if (!encounterLogForm.reportValidity()) return;

    const data = new FormData(encounterLogForm);
    const lines = [
      "ID-X — Personal encounter notes",
      "Created on this device: " + new Date().toLocaleString(),
      "",
      "Agency: " + noteValue(data.get("logAgency")),
      "State / FCT: " + noteValue(data.get("logState")),
      "LGA / landmark: " + noteValue(data.get("logLandmark")),
      "Date: " + noteValue(data.get("logDate")),
      "Approximate time: " + noteValue(data.get("logTime")),
      "Location type: " + noteValue(data.get("logLocation")),
      "Officer identification: " + noteValue(data.get("logIdentification")),
      "",
      "What happened:",
      noteValue(data.get("logNarrative")),
      "",
      "Officer / unit / vehicle details:",
      noteValue(data.get("logDetails")),
      "",
      "PRIVACY NOTICE",
      "This note was generated locally in your browser. It was not sent to ID-X or any agency.",
      "ID-X did not save these entries and did not create a complaint or case reference.",
      "Keep the downloaded file private. Anyone with access to the file or device may be able to read it."
    ];

    const blob = new Blob([lines.join("\n")], { type: "text/plain;charset=utf-8" });
    const objectURL = URL.createObjectURL(blob);
    const link = document.createElement("a");
    const datePart = noteValue(data.get("logDate")) === "Not provided" ? "undated" : data.get("logDate");
    link.href = objectURL;
    link.download = "id-x-encounter-notes-" + datePart + ".txt";
    document.body.append(link);
    link.click();
    link.remove();
    setTimeout(() => URL.revokeObjectURL(objectURL), 1000);

    logStatus.textContent = "Your encounter notes were downloaded to this device. Nothing was sent to ID-X.";
  });

  encounterLogForm.addEventListener("reset", () => {
    logStatus.textContent = "";
  });
}
