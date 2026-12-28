import test from "node:test";
import assert from "node:assert/strict";
import {evidenceKind, validateEvidenceFiles, uploadEvidenceFiles, MAX_EVIDENCE_BYTES, MAX_EVIDENCE_FILES, MAX_VIDEO_DURATION_MS} from "../evidence-preview.mjs";

const file = (name, type, size = 1024, lastModified = 1) => ({name, type, size, lastModified});

test("allows the evidence manifest media types", () => {
  for (const [name, type, kind] of [
    ["photo.jpg", "image/jpeg", "image"], ["photo.png", "image/png", "image"],
    ["photo.webp", "image/webp", "image"], ["photo.heic", "image/heic", "image"],
    ["clip.mp4", "video/mp4", "video"], ["clip.webm", "video/webm", "video"],
    ["record.pdf", "application/pdf", "document"]
  ]) assert.equal(evidenceKind(file(name, type)), kind);
});

test("uses a safe extension fallback when the browser omits MIME type", () => {
  assert.equal(evidenceKind(file("photo.HEIC", "")), "image");
  assert.equal(evidenceKind(file("report.exe", "")), null);
});

test("rejects unsupported types and empty or oversized files", () => {
  assert.equal(validateEvidenceFiles([file("script.js", "text/javascript")]).valid, false);
  assert.equal(validateEvidenceFiles([file("empty.jpg", "image/jpeg", 0)]).valid, false);
  assert.equal(validateEvidenceFiles([file("large.mp4", "video/mp4", MAX_EVIDENCE_BYTES + 1)]).valid, false);
});

test("limits selection to five files and 100 MiB combined", () => {
  const five = Array.from({length: MAX_EVIDENCE_FILES}, (_, i) => file(i + ".jpg", "image/jpeg"));
  assert.equal(validateEvidenceFiles(five).files.length, 5);
  assert.equal(validateEvidenceFiles([...five, file("six.jpg", "image/jpeg")]).valid, false);
  assert.equal(validateEvidenceFiles([file("a.mp4", "video/mp4", MAX_EVIDENCE_BYTES), file("b.jpg", "image/jpeg")]).valid, false);
});

test("deduplicates the same selected file without losing prior choices", () => {
  const first = file("photo.jpg", "image/jpeg", 1024, 9);
  const result = validateEvidenceFiles([first], [first]);
  assert.equal(result.valid, true);
  assert.equal(result.files.length, 1);
});

test("reports a valid local-only selection without implying upload", () => {
  const result = validateEvidenceFiles([file("proof.pdf", "application/pdf")]);
  assert.equal(result.valid, true);
  assert.match(result.message, /selected for local preview only/);
});


test("uploads only after a valid accepted case reference and reports pending scan", async () => {
  const evidence = new Blob(["private test evidence"], {type:"application/pdf"});
  Object.defineProperty(evidence, "name", {value:"proof.pdf"});
  let request;
  const results = await uploadEvidenceFiles("IDX-" + "A".repeat(32), [evidence], async (url, options) => {
    request = {url, options};
    return new Response(JSON.stringify({evidence_id:"evidence-id", scan_status:"pending"}), {
      status:202, headers:{"Content-Type":"application/json"}
    });
  });
  assert.equal(request.url, "/api/v1/complaints/evidence");
  assert.equal(request.options.method, "POST");
  assert.equal(request.options.body.get("case_reference"), "IDX-" + "A".repeat(32));
  assert.equal(request.options.body.get("file").name, "proof.pdf");
  assert.equal(results[0].stored, true);
  assert.equal(results[0].scanStatus, "pending");
});

test("records scanner rejection as stored but never as clean", async () => {
  const evidence = new Blob(["rejected"], {type:"image/png"});
  Object.defineProperty(evidence, "name", {value:"image.png"});
  const results = await uploadEvidenceFiles("IDX-" + "B".repeat(32), [evidence], async () =>
    new Response(JSON.stringify({evidence_id:"evidence-id", scan_status:"rejected"}), {
      status:422, headers:{"Content-Type":"application/json"}
    })
  );
  assert.equal(results[0].stored, true);
  assert.equal(results[0].scanStatus, "rejected");
});

test("keeps files local when upload is unavailable and rejects missing case references", async () => {
  const evidence = new Blob(["local only"], {type:"image/jpeg"});
  Object.defineProperty(evidence, "name", {value:"photo.jpg"});
  const results = await uploadEvidenceFiles("IDX-" + "C".repeat(32), [evidence], async () =>
    new Response(JSON.stringify({error:"evidence_upload_unavailable"}), {
      status:503, headers:{"Content-Type":"application/json"}
    })
  );
  assert.equal(results[0].stored, false);
  await assert.rejects(() => uploadEvidenceFiles("", [evidence], async () => {
    throw new Error("must not be called");
  }), /accepted case reference/);
});


test("keeps files local when an accepted HTTP status has no evidence ID", async () => {
  const evidence = new Blob(["uncertain receipt"], {type:"image/jpeg"});
  Object.defineProperty(evidence, "name", {value:"photo.jpg"});
  const results = await uploadEvidenceFiles("IDX-" + "D".repeat(32), [evidence], async () =>
    new Response(JSON.stringify({scan_status:"pending"}), {
      status:202, headers:{"Content-Type":"application/json"}
    })
  );
  assert.equal(results[0].stored, false);
  assert.match(results[0].message, /did not confirm a valid evidence receipt/);
});

test("keeps files local when HTTP status and scan state disagree", async () => {
  const evidence = new Blob(["mismatched receipt"], {type:"application/pdf"});
  Object.defineProperty(evidence, "name", {value:"proof.pdf"});
  const results = await uploadEvidenceFiles("IDX-" + "E".repeat(32), [evidence], async () =>
    new Response(JSON.stringify({evidence_id:"evidence-id", scan_status:"clean"}), {
      status:422, headers:{"Content-Type":"application/json"}
    })
  );
  assert.equal(results[0].stored, false);
});


test("accepts a complete rejected receipt without treating it as clean", async () => {
  const evidence = new Blob(["rejected content"], {type:"application/pdf"});
  Object.defineProperty(evidence, "name", {value:"rejected.pdf"});
  const results = await uploadEvidenceFiles("IDX-" + "F".repeat(32), [evidence], async () =>
    new Response(JSON.stringify({evidence_id:"evidence-receipt-id", scan_status:"rejected"}), {
      status:422, headers:{"Content-Type":"application/json"}
    })
  );
  assert.equal(results[0].stored, true);
  assert.equal(results[0].scanStatus, "rejected");
});


test("selects a browser-supported recording format", async () => {
  const recorder = {isTypeSupported: type => type === "video/webm"};
  const {selectRecordingMimeType} = await import("../evidence-preview.mjs");
  assert.equal(selectRecordingMimeType(recorder), "video/webm");
  assert.equal(selectRecordingMimeType({isTypeSupported: () => false}), "");
  assert.equal(selectRecordingMimeType(null), "");
});

test("explains camera permission and device errors without exposing internals", async () => {
  const {cameraErrorMessage} = await import("../evidence-preview.mjs");
  assert.match(cameraErrorMessage({name:"NotAllowedError"}), /permission was denied or blocked/i);
  assert.match(cameraErrorMessage({name:"NotFoundError"}), /No compatible camera/i);
  assert.match(cameraErrorMessage({name:"NotReadableError"}), /already in use/i);
  assert.match(cameraErrorMessage({name:"UnknownError"}), /could not be started/i);
});


test("caps in-browser video recording at one minute", () => {
  assert.equal(MAX_VIDEO_DURATION_MS, 60_000);
});
