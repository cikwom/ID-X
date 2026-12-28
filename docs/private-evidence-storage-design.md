# Private evidence storage foundation

## Scope of this change

This package establishes a first server-side evidence-storage and malware-scanning foundation. It is deliberately not connected to public complaint intake or any HTTP upload route.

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

- The plain FileStore adapter stores bytes as provided. The API wraps both configured quarantine and clean FileStore instances in EncryptedStore; the evidence processor rejects unencrypted stores.
- Evidence key material is supplied externally as a base64-encoded 32-byte key, with a positive key version recorded in the evidence manifest by migration 0011. Migration 0012 adds bounded retry scheduling and an index for pending scans. It must be distinct from complaint and rate-limit keys. The configuration loader validates separate private roots and a private/loopback ClamAV IP:port. ID_X_EVIDENCE_STORAGE_ENABLED initializes the upload route, but complaint intake must also be enabled.
- Key rotation/keyring support, re-encryption of existing evidence, managed key custody, and disaster-recovery key escrow are not implemented. Losing the key makes evidence unrecoverable.
- The filesystem adapter is a single-host development option. It is not shared storage for multiple API instances and is not a production deployment recommendation.
- The opt-in POST /api/v1/complaints/evidence multipart endpoint is connected to encrypted quarantine/clean stores and complaint_evidence_objects. It accepts one file per request, receives the case reference in the multipart body rather than the URL, and enforces five files/100 MiB total per complaint.
- The upload writes a pending manifest row first, then records the scanner's clean/rejected transition in the same transaction. The receipt audit records evidence ID, media type, size, and scan status without storing the original filename or case reference. If scanning fails, the manifest remains pending and the encrypted object remains in quarantine.
- The browser still only previews files locally; it does not call the upload endpoint yet. A PostgreSQL-backed pending-scan worker retries failures with row locking and exponential backoff; it records no raw scanner error details. There is still no role-restricted evidence listing/download route.
- There is no retention/deletion worker, legal-hold-aware object purge, backup coverage, or restore drill yet.
- No production storage root, ClamAV daemon, live database, or deployment has been configured.

Keep complaint intake disabled. Do not upload real evidence or expose a file URL. The next implementation work must add role-restricted evidence listing and download with append-only access auditing. Any download handler must fully consume and verify the authenticated footer, plaintext size, and SHA-256 digest before sending evidence to a requester; a streaming reader can report truncation only when consumed to EOF. The frontend upload flow, production shared storage, retention/deletion, and backup/restore also remain outstanding. Only clean evidence may be retrievable, and retrieval must be an authorised audited API stream rather than a public URL.
