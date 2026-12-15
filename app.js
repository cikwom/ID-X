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
