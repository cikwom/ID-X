export const MAX_EVIDENCE_FILES = 5;
export const MAX_EVIDENCE_BYTES = 100 * 1024 * 1024;

const allowedTypes = new Map([
  ["image/jpeg", "image"], ["image/png", "image"], ["image/webp", "image"],
  ["image/heic", "image"], ["video/mp4", "video"], ["video/webm", "video"],
  ["application/pdf", "document"]
]);
const allowedExtensions = new Map([
  [".jpg", "image"], [".jpeg", "image"], [".png", "image"], [".webp", "image"],
  [".heic", "image"], [".mp4", "video"], [".webm", "video"], [".pdf", "document"]
]);

export function evidenceKind(file) {
  const mime = String(file?.type || "").toLowerCase();
  if (allowedTypes.has(mime)) return allowedTypes.get(mime);
  const name = String(file?.name || "").toLowerCase();
  const extension = name.slice(name.lastIndexOf("."));
  return allowedExtensions.get(extension) || null;
}

export function validateEvidenceFiles(files, existing = []) {
  const incoming = Array.from(files || []);
  const current = Array.from(existing || []);
  if (!incoming.length) return {valid: true, files: current, message: ""};
  if (current.length + incoming.length > MAX_EVIDENCE_FILES) {
    return {valid: false, files: current, message: "Choose no more than 5 files in total."};
  }
  for (const file of incoming) {
    if (!evidenceKind(file)) {
      return {valid: false, files: current, message: "Unsupported file. Choose JPEG, PNG, WebP, HEIC, MP4, WebM, or PDF."};
    }
    if (!Number.isFinite(file.size) || file.size <= 0 || file.size > MAX_EVIDENCE_BYTES) {
      return {valid: false, files: current, message: "Each file must be larger than 0 bytes and no more than 100 MiB."};
    }
  }
  const combinedBytes = current.reduce((sum, file) => sum + file.size, 0) + incoming.reduce((sum, file) => sum + file.size, 0);
  if (combinedBytes > MAX_EVIDENCE_BYTES) {
    return {valid: false, files: current, message: "Keep the combined local preview selection under 100 MiB."};
  }
  const unique = [...current];
  for (const file of incoming) {
    const duplicate = unique.some(item => item.name === file.name && item.size === file.size && item.lastModified === file.lastModified);
    if (!duplicate) unique.push(file);
  }
  return {valid: true, files: unique, message: unique.length + " file" + (unique.length === 1 ? "" : "s") + " selected for local preview only."};
}

export async function uploadEvidenceFiles(caseReference, files, fetchImpl = fetch) {
  if (!caseReference || !/^IDX-[A-Za-z0-9_-]{32}$/.test(caseReference)) {
    throw new Error("A valid accepted case reference is required before evidence can be uploaded.");
  }
  const results = [];
  for (const file of Array.from(files || [])) {
    const body = new FormData();
    body.append("case_reference", caseReference);
    body.append("file", file, file.name);
    try {
      const response = await fetchImpl("/api/v1/complaints/evidence", {
        method: "POST", body, credentials: "same-origin", cache: "no-store",
        headers: {Accept: "application/json"}
      });
      const result = await response.json().catch(() => ({}));
      const receipt = result && typeof result === "object" ? result : {};
      const acceptedStatuses = new Map([[201, "clean"], [202, "pending"], [422, "rejected"]]);
      const expectedScanStatus = acceptedStatuses.get(response.status);
      const scanStatus = receipt.scan_status;
      if (!response.ok && response.status !== 422) {
        results.push({file, stored: false, message: file.name + ": " + (receipt.error || "upload failed") + "."});
        continue;
      }
      if (!expectedScanStatus || typeof receipt.evidence_id !== "string" || !receipt.evidence_id.trim() || scanStatus !== expectedScanStatus) {
        results.push({
          file, stored: false,
          message: file.name + ": the server did not confirm a valid evidence receipt. Keep this file on this device and verify the case before retrying."
        });
        continue;
      }
      results.push({file, stored: true, evidenceId: receipt.evidence_id, scanStatus, message: file.name + ": " + scanStatus.replaceAll("_", " ") + "."});
    } catch {
      results.push({file, stored: false, message: file.name + ": network error; kept on this device for retry."});
    }
  }
  return results;
}

function formatBytes(bytes) {
  if (bytes < 1024 * 1024) return Math.max(1, Math.round(bytes / 1024)) + " KB";
  return (bytes / (1024 * 1024)).toFixed(1) + " MB";
}

if (typeof document !== "undefined") {
  const form = document.querySelector("#report-form");
  const photoInput = document.querySelector("#evidence-photo-input");
  const videoInput = document.querySelector("#evidence-video-input");
  const pickerInput = document.querySelector("#evidence-picker-input");
  const status = document.querySelector("#evidence-status");
  const previewList = document.querySelector("#evidence-preview-list");
  const photoButton = document.querySelector("#capture-evidence-photo");
  const videoButton = document.querySelector("#capture-evidence-video");
  const pickerButton = document.querySelector("#choose-evidence-files");
  if (form && photoInput && videoInput && pickerInput && status && previewList && photoButton && videoButton && pickerButton) {
    let selectedFiles = [];
    let previewUrls = [];

    let preserveNextReset = false;

    function clearPreviews() {
      for (const url of previewUrls) URL.revokeObjectURL(url);
      previewUrls = [];
      selectedFiles = [];
      previewList.replaceChildren();
      status.textContent = "No files selected. You can submit a report without evidence.";
    }

    function renderPreviews() {
      for (const url of previewUrls) URL.revokeObjectURL(url);
      previewUrls = [];
      previewList.replaceChildren();
      selectedFiles.forEach((file, index) => {
        const card = document.createElement("article");
        card.className = "evidence-preview-item";
        const kind = evidenceKind(file);
        if (kind === "image" || kind === "video") {
          const url = URL.createObjectURL(file);
          previewUrls.push(url);
          const media = document.createElement(kind === "image" ? "img" : "video");
          media.src = url;
          media.alt = kind === "image" ? "Local preview of " + file.name : "";
          if (kind === "video") {
            media.controls = true;
            media.playsInline = true;
            media.preload = "metadata";
          }
          card.append(media);
        }
        const details = document.createElement("p");
        details.textContent = file.name + " · " + formatBytes(file.size);
        const remove = document.createElement("button");
        remove.type = "button";
        remove.textContent = "Remove";
        remove.setAttribute("aria-label", "Remove " + file.name);
        remove.addEventListener("click", () => {
          selectedFiles.splice(index, 1);
          renderPreviews();
          status.textContent = selectedFiles.length
            ? selectedFiles.length + " file(s) remain in this local preview only. Nothing has been uploaded."
            : "No files selected. You can submit a report without evidence.";
        });
        card.append(details, remove);
        previewList.append(card);
      });
    }

    function addFiles(input) {
      const result = validateEvidenceFiles(input.files, selectedFiles);
      input.value = "";
      if (!result.valid) {
        status.textContent = result.message;
        return;
      }
      selectedFiles = result.files;
      renderPreviews();
      status.textContent = result.message + " Nothing has been uploaded, attached to the report, or saved by ID-X.";
    }

    photoButton.addEventListener("click", () => photoInput.click());
    videoButton.addEventListener("click", () => videoInput.click());
    pickerButton.addEventListener("click", () => pickerInput.click());
    for (const input of [photoInput, videoInput, pickerInput]) {
      input.addEventListener("change", () => addFiles(input));
    }
    async function uploadSelectedEvidence(caseReference) {
      if (!selectedFiles.length) return {uploaded: 0, remaining: 0, messages: []};
      const results = await uploadEvidenceFiles(caseReference, selectedFiles);
      const storedFiles = new Set(results.filter(result => result.stored).map(result => result.file));
      selectedFiles = selectedFiles.filter(file => !storedFiles.has(file));
      renderPreviews();
      const messages = results.map(result => result.message);
      const remaining = selectedFiles.length;
      status.textContent = messages.join(" ") + (remaining
        ? " " + remaining + " file(s) remain on this device and can be retried below."
        : " All selected files have been received by the secure evidence service.");
      return {uploaded: storedFiles.size, remaining, messages};
    }

    window.IDXEvidence = {
      hasFiles: () => selectedFiles.length > 0,
      upload: uploadSelectedEvidence,
      preserveOnNextReset: () => { preserveNextReset = true; }
    };

    form.addEventListener("reset", () => queueMicrotask(() => {
      if (preserveNextReset) { preserveNextReset = false; return; }
      clearPreviews();
    }));
    window.addEventListener("beforeunload", () => {
      for (const url of previewUrls) URL.revokeObjectURL(url);
    });
  }
}
