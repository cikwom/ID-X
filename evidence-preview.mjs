export const MAX_VIDEO_DURATION_MS = 60_000;

export function selectRecordingMimeType(MediaRecorderImpl = globalThis.MediaRecorder) {
  if (!MediaRecorderImpl || typeof MediaRecorderImpl.isTypeSupported !== "function") return "";
  return [
    "video/webm;codecs=vp9,opus",
    "video/webm;codecs=vp8,opus",
    "video/webm",
    "video/mp4"
  ].find(type => MediaRecorderImpl.isTypeSupported(type)) || "";
}

export function cameraErrorMessage(error) {
  const name = String(error?.name || "");
  if (name === "NotAllowedError" || name === "PermissionDeniedError" || name === "SecurityError") {
    return "Camera or microphone permission was denied or blocked. Allow access in your browser settings, then try again. You can also choose an existing file.";
  }
  if (name === "NotFoundError" || name === "DevicesNotFoundError") {
    return "No compatible camera was found. Connect or enable a camera, or choose an existing file.";
  }
  if (name === "NotReadableError" || name === "TrackStartError") {
    return "The camera is already in use or could not start. Close other apps using it, then try again.";
  }
  if (name === "OverconstrainedError" || name === "ConstraintNotSatisfiedError") {
    return "This camera cannot meet the requested settings. Try another camera or choose an existing file.";
  }
  return "The camera could not be started. Check browser permissions and device availability, or choose an existing file.";
}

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
  const cameraPanel = document.querySelector("#evidence-camera-panel");
  const cameraVideo = document.querySelector("#evidence-camera-live");
  const cameraStatus = document.querySelector("#evidence-camera-status");
  const takePhotoButton = document.querySelector("#evidence-camera-take-photo");
  const startVideoButton = document.querySelector("#evidence-camera-start-video");
  const stopVideoButton = document.querySelector("#evidence-camera-stop-video");
  const closeCameraButton = document.querySelector("#evidence-camera-close");
  if (form && photoInput && videoInput && pickerInput && status && previewList && photoButton && videoButton && pickerButton &&
      cameraPanel && cameraVideo && cameraStatus && takePhotoButton && startVideoButton && stopVideoButton && closeCameraButton) {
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
          media.addEventListener("error", () => {
            const note = document.createElement("small");
            note.className = "evidence-preview-unavailable";
            note.textContent = "This browser cannot preview this format. The original file remains selected locally.";
            card.append(note);
          }, {once:true});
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

    function addCapturedFile(file) {
      const result = validateEvidenceFiles([file], selectedFiles);
      if (!result.valid) {
        cameraStatus.textContent = result.message;
        return false;
      }
      selectedFiles = result.files;
      renderPreviews();
      status.textContent = result.message + " Captured media remains local until a report is accepted.";
      cameraStatus.textContent = file.name + " was added to the local preview.";
      return true;
    }

    let cameraStream = null;
    let mediaRecorder = null;
    let recordingChunks = [];
    let recordingTimer = null;
    let videoHasNoAudio = false;
    let cameraRequestId = 0;
    let discardCurrentRecording = false;

    function stopCameraTracks() {
      if (cameraStream) {
        for (const track of cameraStream.getTracks()) track.stop();
        cameraStream = null;
      }
      cameraVideo.srcObject = null;
    }

    function handleCameraTrackEnded() {
      cameraRequestId += 1;
      if (!cameraStream) return;
      if (mediaRecorder && mediaRecorder.state !== "inactive") {
        discardCurrentRecording = true;
        cameraStatus.textContent = "Camera or microphone access ended, or the device disconnected. The active recording is being discarded.";
        mediaRecorder.stop();
        return;
      }
      stopCameraTracks();
      cameraPanel.hidden = true;
      takePhotoButton.hidden = true;
      startVideoButton.hidden = true;
      stopVideoButton.hidden = true;
      photoButton.disabled = false;
      videoButton.disabled = false;
      status.textContent = "Camera or microphone access ended, or the device disconnected. No capture was saved. Reconnect the device or choose an existing file.";
    }

    function closeCamera() {
      cameraRequestId += 1;
      if (mediaRecorder && mediaRecorder.state !== "inactive") {
        discardCurrentRecording = true;
        mediaRecorder.stop();
        return;
      }
      if (recordingTimer) clearTimeout(recordingTimer);
      recordingTimer = null;
      stopCameraTracks();
      cameraPanel.hidden = true;
      takePhotoButton.hidden = true;
      startVideoButton.hidden = true;
      stopVideoButton.hidden = true;
      photoButton.disabled = false;
      videoButton.disabled = false;
    }

    async function openCamera(mode) {
      const requestId = ++cameraRequestId;
      photoButton.disabled = true;
      videoButton.disabled = true;
      cameraPanel.hidden = false;
      cameraStatus.textContent = "Requesting camera permission. Your camera is not accessed until this action.";
      takePhotoButton.hidden = mode !== "photo";
      startVideoButton.hidden = mode !== "video";
      stopVideoButton.hidden = true;
      if (!window.isSecureContext || !navigator.mediaDevices?.getUserMedia) {
        photoButton.disabled = false;
        videoButton.disabled = false;
        cameraPanel.hidden = true;
        status.textContent = "Live camera access requires HTTPS (or localhost) and a browser that supports camera access. Opening the device capture/file picker instead.";
        (mode === "photo" ? photoInput : videoInput).click();
        return;
      }
      stopCameraTracks();
      try {
        const constraints = {video:{facingMode:{ideal:"environment"}}, audio:mode === "video"};
        try {
          const stream = await navigator.mediaDevices.getUserMedia(constraints);
          if (requestId !== cameraRequestId) {
            for (const track of stream.getTracks()) track.stop();
            return;
          }
          cameraStream = stream;
          for (const track of cameraStream.getTracks()) {
            track.addEventListener("ended", handleCameraTrackEnded, {once:true});
          }
          videoHasNoAudio = false;
        } catch (error) {
          if (mode !== "video" || !["NotAllowedError", "PermissionDeniedError"].includes(error?.name)) throw error;
          cameraStatus.textContent = "Microphone access was not granted. Trying camera-only video recording…";
          const stream = await navigator.mediaDevices.getUserMedia({video:{facingMode:{ideal:"environment"}},audio:false});
          if (requestId !== cameraRequestId) {
            for (const track of stream.getTracks()) track.stop();
            return;
          }
          cameraStream = stream;
          for (const track of cameraStream.getTracks()) {
            track.addEventListener("ended", handleCameraTrackEnded, {once:true});
          }
          videoHasNoAudio = true;
        }
        cameraVideo.srcObject = cameraStream;
        await cameraVideo.play();
        if (requestId !== cameraRequestId) {
          stopCameraTracks();
          return;
        }
        cameraStatus.textContent = mode === "photo"
          ? "Camera is ready. Check the preview and capture only when safe."
          : videoHasNoAudio
            ? "Camera is ready. Microphone access was not granted; this recording will have no audio."
            : "Camera and microphone are ready. Recording starts only when you press Start video recording.";
      } catch (error) {
        if (requestId !== cameraRequestId) return;
        stopCameraTracks();
        cameraStatus.textContent = cameraErrorMessage(error);
        takePhotoButton.hidden = true;
        startVideoButton.hidden = true;
        photoButton.disabled = false;
        videoButton.disabled = false;
      }
    }

    async function capturePhoto() {
      if (!cameraStream || !cameraVideo.videoWidth || !cameraVideo.videoHeight) {
        cameraStatus.textContent = "The camera preview is not ready yet. Wait a moment and try again.";
        return;
      }
      const canvas = document.createElement("canvas");
      canvas.width = cameraVideo.videoWidth;
      canvas.height = cameraVideo.videoHeight;
      const context = canvas.getContext("2d");
      if (!context) {
        cameraStatus.textContent = "Photo capture is unavailable in this browser. Choose an existing file instead.";
        return;
      }
      context.drawImage(cameraVideo, 0, 0, canvas.width, canvas.height);
      const blob = await new Promise(resolve => canvas.toBlob(resolve, "image/jpeg", 0.9));
      if (!blob || !blob.size) {
        cameraStatus.textContent = "The photo could not be created. Please try again or choose an existing file.";
        return;
      }
      const now = Date.now();
      addCapturedFile(new File([blob], "id-x-photo-" + now + ".jpg", {type:"image/jpeg",lastModified:now}));
    }

    function startVideoRecording() {
      if (!cameraStream || typeof MediaRecorder === "undefined") {
        cameraStatus.textContent = "Video recording is not supported by this browser. Choose an existing video file instead.";
        status.textContent = cameraStatus.textContent;
        closeCamera();
        return;
      }
      try {
        const mimeType = selectRecordingMimeType();
        mediaRecorder = new MediaRecorder(cameraStream, mimeType ? {mimeType} : undefined);
        recordingChunks = [];
        discardCurrentRecording = false;
        mediaRecorder.addEventListener("dataavailable", event => {
          if (event.data && event.data.size) recordingChunks.push(event.data);
        });
        mediaRecorder.addEventListener("error", () => {
          cameraStatus.textContent = "Video recording failed. The partial recording was not added; please try again.";
          status.textContent = cameraStatus.textContent;
          recordingChunks = [];
          closeCamera();
        }, {once:true});
        mediaRecorder.addEventListener("stop", () => {
          if (recordingTimer) clearTimeout(recordingTimer);
          recordingTimer = null;
          const type = (mediaRecorder.mimeType || mimeType || "video/webm").split(";")[0];
          const extension = type.includes("mp4") ? "mp4" : "webm";
          const blob = new Blob(recordingChunks, {type});
          const shouldKeepRecording = !discardCurrentRecording;
          discardCurrentRecording = false;
          recordingChunks = [];
          mediaRecorder = null;
          stopCameraTracks();
          cameraPanel.hidden = true;
          photoButton.disabled = false;
          videoButton.disabled = false;
          stopVideoButton.hidden = true;
          if (shouldKeepRecording && blob.size) {
            const now = Date.now();
            addCapturedFile(new File([blob], "id-x-video-" + now + "." + extension, {type,lastModified:now}));
          } else if (shouldKeepRecording) cameraStatus.textContent = "No video data was captured. Please try again.";
          else cameraStatus.textContent = "Recording cancelled and discarded. Nothing was added to your evidence.";
        }, {once:true});
        mediaRecorder.start(1000);
        takePhotoButton.hidden = true;
        startVideoButton.hidden = true;
        stopVideoButton.hidden = false;
        cameraStatus.textContent = "Recording. Keep yourself safe; recording stops automatically after 60 seconds.";
        recordingTimer = setTimeout(() => {
          if (mediaRecorder && mediaRecorder.state === "recording") mediaRecorder.stop();
        }, MAX_VIDEO_DURATION_MS);
      } catch {
        cameraStatus.textContent = "This browser could not start video recording. Choose an existing video file instead.";
        status.textContent = cameraStatus.textContent;
        closeCamera();
      }
    }

    photoButton.addEventListener("click", () => openCamera("photo"));
    videoButton.addEventListener("click", () => openCamera("video"));
    takePhotoButton.addEventListener("click", capturePhoto);
    startVideoButton.addEventListener("click", startVideoRecording);
    stopVideoButton.addEventListener("click", () => {
      if (mediaRecorder && mediaRecorder.state === "recording") mediaRecorder.stop();
    });
    closeCameraButton.addEventListener("click", closeCamera);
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
    window.addEventListener("pagehide", () => {
      discardCurrentRecording = true;
      if (mediaRecorder && mediaRecorder.state !== "inactive") mediaRecorder.stop();
      stopCameraTracks();
      for (const url of previewUrls) URL.revokeObjectURL(url);
    });
  }
}
