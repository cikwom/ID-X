# Private evidence storage foundation

## Scope of this change

This package establishes a first server-side evidence-storage and malware-scanning foundation. It is deliberately not connected to public complaint intake or any HTTP upload route.

Implemented in backend/internal/evidence:

- Opaque, cryptographically random object keys with strict path validation; reporter filenames are not used as storage paths.
- A filesystem adapter that stores objects outside the web asset tree when configured with a separate private root. It creates the root and shard directories with owner-only 0700 permissions and files with 0600 permissions.
- Streaming size enforcement (maximum 100 MiB), non-empty file enforcement, signature-based media-type detection for JPEG, PNG, WebP, HEIC, MP4, WebM, and PDF, and SHA-256 integrity metadata.
- Quarantine and clean storage must be separate stores. The processing pipeline scans the quarantined bytes, verifies size/hash/type again during promotion, and only promotes a clean result.
- An infected result remains in quarantine with rejected status. A scanner error leaves the object pending in quarantine. Neither state is returned from the clean store.
- A ClamAV clamd INSTREAM adapter. An unavailable or indeterminate scanner result is an error; it can never be interpreted as clean.

## ClamAV operational boundary

The scanner speaks the ClamAV daemon INSTREAM protocol over TCP. The daemon must be reachable only on a private loopback or private service network. Do not expose clamd to the public internet. This adapter does not install ClamAV, provision a daemon, manage signature updates, or prove that signatures are current. Signature freshness monitoring and operational health checks remain required before live use.

## Important limitations — not ready for real evidence

This is a foundation, not a completed upload service:

- The filesystem adapter does not yet encrypt files at rest. Filesystem permissions are not a substitute for encryption. Do not store real complaint evidence with this adapter until the encryption layer and key-management/recovery design are implemented and reviewed.
- The adapter is a single-host development option. It is not shared storage for multiple API instances and is not a production deployment recommendation.
- No multipart HTTP endpoint is connected. The existing browser evidence selection remains local-only and uploads no bytes.
- The package is not yet wired to complaint_evidence_objects, complaint transaction/audit records, administrator role checks, or evidence-download routes.
- There is no retention/deletion worker, legal-hold-aware object purge, backup coverage, or restore drill yet.
- No production storage root, ClamAV daemon, live database, or deployment has been configured.

Keep complaint intake disabled. Do not upload real evidence or expose a file URL. The next implementation work must add encrypted-at-rest storage and explicit configuration, then integrate upload/quarantine/manifest transitions transactionally with the existing complaint database, role checks, and append-only access audit. Only clean evidence may be retrievable, and retrieval must be an authorised audited API stream rather than a public URL.
