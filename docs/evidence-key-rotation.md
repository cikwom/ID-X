# ID-X evidence encryption key rotation

## Configuration

The API accepts either the legacy single-key configuration or a versioned keyring with 1 to 32 distinct versions.

Keyring mode uses:

- `ID_X_EVIDENCE_ENCRYPTION_KEYS`: JSON object mapping positive version strings to base64-encoded 32-byte AES-256-GCM keys.
- `ID_X_EVIDENCE_ENCRYPTION_ACTIVE_KEY_VERSION`: the highest version in the keyring; this version encrypts new evidence.

Do not set `ID_X_EVIDENCE_ENCRYPTION_KEY` or `ID_X_EVIDENCE_ENCRYPTION_KEY_VERSION` when keyring mode is configured. Every key must be exactly 32 bytes and must differ from the complaint encryption key and rate-limit HMAC key. The application rejects an active version lower than the highest configured version to prevent accidental rollback.

Example shape only (never use these placeholder values as secrets):

```json
{
  "1": "<base64-encoded-old-32-byte-key>",
  "2": "<base64-encoded-new-32-byte-key>"
}
```

Set `ID_X_EVIDENCE_ENCRYPTION_ACTIVE_KEY_VERSION=2` for this example. Store the actual secret in the deployment secret manager; never commit it to GitHub or a .env file tracked by Git.

## Rotation procedure

1. Generate a new independent 32-byte key using an approved secrets-management process.
2. Add it to the keyring with a new, higher version while retaining every key version still referenced by stored evidence or backups.
3. Set the active version to the new highest version.
4. Roll out the same complete keyring and active version to every API instance before enabling uploads. Do not run mixed keyrings across instances.
5. Confirm new manifests use the new version and that old-version evidence remains readable and retryable.
6. Inventory all evidence manifests and all retained backups before considering removal of an old key:

   ```sql
   SELECT encryption_key_version, scan_status, count(*)
   FROM complaint_evidence_objects
   GROUP BY encryption_key_version, scan_status
   ORDER BY encryption_key_version, scan_status;
   ```

7. Remove an old key only after no live manifest, retained object version, backup, or restore point requires it. Keep any key needed to restore an older backup.

## Runtime behavior

- New uploads use the active key version.
- Encrypted object headers carry their original version; downloads also compare it with the manifest version.
- Retry workers select pending evidence for every key version present in both quarantine and clean keyrings.
- Quarantine-to-clean promotion copies ciphertext without decrypting/re-encrypting it; the manifest version therefore remains unchanged.
- If a referenced key is missing or mismatched, opening, downloading, retrying, or promotion fails closed. There is no plaintext fallback.
- The active version must be the highest configured version to prevent an accidental downgrade. Startup also checks every distinct live manifest version against the configured keyring and refuses to start if any required key is missing.

## Limitations and release gates

- No production key rotation has been performed by this code change.
- There is no automated key-generation, key-distribution, key-revocation, or bulk re-encryption service.
- Key removal is an operator decision and must include live manifests, object-store versions, and backups.
- A production rotation must be rehearsed with a verified backup and restore before old keys are retired.
