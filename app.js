const states = ["Abia","Adamawa","Akwa Ibom","Anambra","Bauchi","Bayelsa","Benue","Borno","Cross River","Delta","Ebonyi","Edo","Ekiti","Enugu","FCT","Gombe","Imo","Jigawa","Kaduna","Kano","Katsina","Kebbi","Kogi","Kwara","Lagos","Nasarawa","Niger","Ogun","Ondo","Osun","Oyo","Plateau","Rivers","Sokoto","Taraba","Yobe","Zamfara"];
const form = document.querySelector("#report-form");
const stateSelect = form.elements.state;
for (const state of states) {
  const option = document.createElement("option");
  option.value = state;
  option.textContent = state;
  stateSelect.append(option);
}

function toggleFields() {
  const identity = form.querySelector('input[name="identification"]:checked')?.value;
  document.querySelector("#identity-fields").hidden = identity === "no" || !identity;
  const confidential = form.querySelector('input[name="privacy"]:checked')?.value === "confidential";
  document.querySelector("#contact-fields").hidden = !confidential;
  form.elements.contact.required = confidential;
}
form.querySelectorAll('input[name="identification"], input[name="privacy"]').forEach(input => input.addEventListener("change", toggleFields));

const routes = {
  "Nigeria Police Force": "Police reports should be referred to the relevant Police Command and, where appropriate, the legally authorised police oversight body.",
  "Federal Road Safety Corps (FRSC)": "FRSC reports should be referred to the relevant FRSC Sector Command or authorised headquarters channel.",
  "State Vehicle Inspection / VIO": "VIO reports should be referred to the relevant state vehicle inspection authority.",
  "Nigeria Security and Civil Defence Corps (NSCDC)": "NSCDC reports should be referred to the relevant State Command or authorised headquarters channel.",
  "Nigeria Customs Service": "Customs reports should be referred to the relevant Customs Area Command or authorised headquarters channel.",
  "Nigeria Immigration Service": "Immigration reports should be referred to the relevant State Command or authorised headquarters channel.",
  "Other public enforcement agency": "The appropriate destination depends on the agency's lawful mandate and designated oversight route."
};
form.elements.agency.addEventListener("change", event => {
  document.querySelector("#route-hint").textContent = routes[event.target.value] || "The selected agency will help determine the appropriate command or oversight route. Official destinations must be verified before live referrals.";
});

form.addEventListener("submit", event => {
  event.preventDefault();
  if (!form.reportValidity()) return;
  const data = new FormData(form);
  const mode = data.get("privacy") === "anonymous" ? "Anonymous" : "Confidential";
  const identity = ({yes:"Officer details supplied",no:"Officer identification unavailable",partial:"Partial officer information"})[data.get("identification")];
  const result = document.querySelector("#form-result");
  result.hidden = false;
  result.innerHTML = "";
  const heading = document.createElement("strong");
  heading.textContent = "Your report details are ready for review.";
  const summary = document.createElement("p");
  summary.textContent = `${identity}. Agency: ${data.get("agency")}. Location: ${data.get("lga")}, ${data.get("state")}. Reporting choice: ${mode}.`;
  const warning = document.createElement("p");
  warning.textContent = "Prototype notice: this page does not send, store, or create a complaint reference. Do not treat this preview as a submitted report. A secure backend, evidence storage, verified referral directory, privacy controls and case tracking must be implemented before live use.";
  result.append(heading, summary, warning);
  result.scrollIntoView({behavior:matchMedia("(prefers-reduced-motion: reduce)").matches?"auto":"smooth",block:"center"});
});


const directoryForm = document.querySelector("#directory-search-form");
const directoryStatus = document.querySelector("#directory-status");
const directoryResults = document.querySelector("#directory-results");
const directoryAgency = document.querySelector("#directory-agency");
const directoryState = document.querySelector("#directory-state");
const directoryLGA = document.querySelector("#directory-lga");
const directoryCommand = document.querySelector("#directory-command");
const directoryName = document.querySelector("#directory-name");

async function publicAPI(path) {
  const response = await fetch(path, {
    headers: { Accept: "application/json" },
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
