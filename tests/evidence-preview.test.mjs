import test from "node:test";
import assert from "node:assert/strict";
import {evidenceKind, validateEvidenceFiles, MAX_EVIDENCE_BYTES, MAX_EVIDENCE_FILES} from "../evidence-preview.mjs";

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
