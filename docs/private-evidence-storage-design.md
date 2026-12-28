# Private evidence storage foundation

## Scope of this change

The evidence package provides private encrypted storage, malware scanning, and the opt-in multipart upload route described below. The upload route remains disabled unless both complaint intake and evidence storage are explicitly configured.

Implemented in backend/internal/evidence:

- Opaque, cryptographically random object keys with strict path validation; reporter filenames are not used as storage paths.
- A filesystem adapter that stores objects outside the web asset tree when configured with a separate private root. It creates the root and shard directories with owner-only 0700 permissions and files with 0600 permissions.
- A chunked AES-256-GCM encrypted-store wrapper. It encrypts both quarantine and clean objects when each store is wrapped, uses a fresh random nonce per chunk, and binds each chunk to the opaque object key, key version, and chunk index with authenticated additional data.
- An authenticated stream footer that binds plaintext byte count, chunk count, and SHA-256 digest. Truncated, reordered, modified, wrong-key, and wrong-version streams fail authenticated decryption; a reader must be consumed to EOF to validate the footer.
- Streaming size enforcement (maximum 100 MiB), non-empty file enforcement, signature-based media-type detection for JPEG, PNG, WebP, HEIC, MP4, WebM, and PDF, and SHA-256 integrity metadata.
- Quarantine and clean storage must be separate stores. The processing pipeline scans the quarantined bytes, verifies size/hash/type again during promotion, and only promotes a clean result.
- The processing pipeline refuses plain filesystem stores and requires authenticated encrypted wrappers for both quarantine and clean storage. An infected result remains encrypted in quarantine with rejected status. A scanner error leaves the object encrypted and pending in quarantine. Neither state is returned from the clean store.
- A ClamAV clamd INSTREAM adapter. An unavailable or indeterminate scanner result is an error; it can never be interpreted as clean.

## ClamAV operational boundary

The scanner speaks the ClamAV daemon INSTREAM protocol over TCP. The daemon must be reachable only on a private loopback or private service network. Do not expose clamd to the public internet. This adapter does not install ClamAV, provision a daemon, manage signature updates, or prove that signatures are current. Signature freshness monitoring and operational health checks remain required before live use.

## Important limitations — not ready for real evidence

This is a foundation, not a completed upload service:

- The plain FileStore adapter stores bytes as provided. The API service wraps both quarantine and clean FileStore instances in EncryptedStore before constructing the evidence processor; never configure a plain store for evidence.
- Evidence key material is supplied externally as a base64-encoded 32-byte key, with a positive key version recorded in the evidence manifest by migration 0011. It must be distinct from complaint and rate-limit keys. The configuration loader validates the opt-in settings, but ID_X_EVIDENCE_STORAGE_ENABLED is only a configuration gate today; it does not enable an upload route.
- Key rotation/keyring support, re-encryption of existing evidence, managed key custody, and disaster-recovery key escrow are not implemented. Losing the key makes evidence unrecoverable.
- The filesystem adapter is a single-host development option. It is not shared storage for multiple API instances and is not a production deployment recommendation.
- The opt-in POST /api/v1/complaints/evidence multipart endpoint is connected to encrypted quarantine/clean stores and complaint_evidence_objects. It accepts one file per request, receives the case reference in the multipart body rather than the URL, and enforces five files/100 MiB total per complaint.
- The upload writes a pending manifest row first, then records the scanner's clean/rejected transition in the same transaction. The receipt audit records evidence ID, media type, size, and scan status without storing the original filename or case reference. If scanning fails, the manifest remains pending and the encrypted object remains in quarantine.
- The browser keeps selected files local until the complaint API accepts the report, then uploads each selected file through the multipart endpoint using the case reference in the request body. Upload outcomes are shown as pending, clean, or rejected. Failed uploads remain local for explicit retry. The browser does not treat client-side validation as authoritative. A background worker checks up to 25 due pending objects every minute, using PostgreSQL advisory locks to prevent concurrent processing across API instances. Failed retries are scheduled with bounded exponential backoff (one minute up to one hour), with a 1,000-attempt ceiling that requires manual review. It re-scans the encrypted quarantine object, verifies the manifest size/SHA-256/media type, promotes only clean content, and commits the manifest transition with a system audit event. Scanner, storage, or audit failures leave the manifest pending and inaccessible; later ticks retry it. Only rows matching the configured evidence key version are processed. The administrator API provides role-restricted evidence listing and download. Only case_manager and platform_admin can access evidence; auditor and privacy_officer roles cannot. Listing and download attempts are written to complaint and administrator audit trails. Only clean manifest rows with the active configured encryption key version are downloadable. The download handler decrypts the full authenticated stream into a private 0600 temporary spool, verifies the footer, byte count, SHA-256 digest, and media type against the manifest, commits the access audit, and only then sends bytes. The administrator workspace shows scan state and exposes a download action only for clean files.
- There is no retention/deletion worker, legal-hold-aware object purge, backup coverage, or restore drill yet.
- No production storage root, ClamAV daemon, live database, or deployment has been configured.

Keep complaint intake disabled. Do not upload real evidence or expose a file URL. Production shared storage, key rotation/keyring support, signature freshness monitoring, retention/deletion, and backup/restore remain outstanding. The filesystem adapter is a single-host development option and must not be treated as shared multi-instance production storage. Any production storage choice must be private, encrypted, durable, recoverable, and available consistently to all API instances; do not select a paid provider without explicit approval. Only clean evidence may be retrievable, and retrieval must remain an authorised audited API stream rather than a public URL.
