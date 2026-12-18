package main

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"net/mail"
	"os"
	"strings"

	"github.com/cikwom/id-x/backend/internal/adminauth"
	"github.com/cikwom/id-x/backend/internal/config"
	"github.com/cikwom/id-x/backend/internal/store"
)

func main() {
	actorEmail := strings.ToLower(strings.TrimSpace(os.Getenv("ADMIN_RECOVERY_ACTOR_EMAIL")))
	targetEmail := strings.ToLower(strings.TrimSpace(os.Getenv("ADMIN_RECOVERY_TARGET_EMAIL")))
	password := os.Getenv("ADMIN_RECOVERY_NEW_PASSWORD")
	_ = os.Unsetenv("ADMIN_RECOVERY_NEW_PASSWORD")

	actorAddress, actorErr := mail.ParseAddress(actorEmail)
	targetAddress, targetErr := mail.ParseAddress(targetEmail)
	if actorErr != nil || actorAddress.Address != actorEmail || targetErr != nil || targetAddress.Address != targetEmail {
		log.Fatal("ADMIN_RECOVERY_ACTOR_EMAIL and ADMIN_RECOVERY_TARGET_EMAIL must be valid email addresses")
	}
	hash, err := adminauth.HashPassword(password)
	password = ""
	if err != nil {
		log.Fatal("ADMIN_RECOVERY_NEW_PASSWORD must contain 12–1024 bytes")
	}

	cfg, err := config.Load()
	if err != nil {
		log.Fatal("configuration error")
	}
	db, err := store.Open(context.Background(), cfg.DatabaseURL)
	if err != nil {
		log.Fatal("database connection failed")
	}
	defer db.Close()

	tx, err := db.Begin()
	if err != nil {
		log.Fatal("administrator recovery transaction failed")
	}
	defer tx.Rollback()
	if _, err := tx.Exec("SELECT pg_advisory_xact_lock(731904223)"); err != nil {
		log.Fatal("administrator recovery lock failed")
	}

	var actorID, targetID string
	err = tx.QueryRow(`
		SELECT id::text FROM admin_users
		WHERE email = $1 AND role = 'platform_admin' AND is_active = TRUE
	`, actorEmail).Scan(&actorID)
	if err != nil {
		log.Fatal("an active platform administrator matching ADMIN_RECOVERY_ACTOR_EMAIL is required")
	}
	err = tx.QueryRow(`
		SELECT id::text FROM admin_users WHERE email = $1 AND is_active = TRUE FOR UPDATE
	`, targetEmail).Scan(&targetID)
	if err != nil {
		log.Fatal("active target administrator account was not found")
	}

	if _, err := tx.Exec(`
		UPDATE admin_users
		SET password_hash = $2, password_changed_at = now(),
		    failed_login_attempts = 0, locked_until = NULL,
		    mfa_secret_ciphertext = NULL, mfa_enabled_at = NULL,
		    mfa_last_used_step = 0, failed_mfa_attempts = 0, mfa_locked_until = NULL,
		    updated_at = now()
		WHERE id = $1::uuid
	`, targetID, hash); err != nil {
		log.Fatal("administrator credentials could not be reset")
	}
	if _, err := tx.Exec("DELETE FROM admin_mfa_recovery_codes WHERE admin_user_id = $1::uuid", targetID); err != nil {
		log.Fatal("administrator recovery codes could not be reset")
	}
	result, err := tx.Exec(`
		UPDATE admin_sessions SET revoked_at = now()
		WHERE admin_user_id = $1::uuid AND revoked_at IS NULL
	`, targetID)
	if err != nil {
		log.Fatal("administrator sessions could not be revoked")
	}
	revoked, err := result.RowsAffected()
	if err != nil {
		log.Fatal("administrator revoked-session count unavailable")
	}
	metadata, _ := json.Marshal(map[string]any{"method": "operator_cli", "mfa_reset": true, "sessions_revoked": revoked})
	if _, err := tx.Exec(`
		INSERT INTO admin_audit_events (actor_admin_id, action, resource_type, resource_id, outcome, metadata)
		VALUES ($1::uuid, 'admin.account.recovered', 'admin_user', $2, 'success', $3::jsonb)
	`, actorID, targetID, metadata); err != nil {
		log.Fatal("administrator recovery audit could not be written")
	}
	if err := tx.Commit(); err != nil {
		log.Fatal("administrator recovery transaction could not be committed")
	}
	fmt.Printf("Recovered %s. All sessions were revoked; the administrator must enrol MFA again at next sign-in.\n", targetEmail)
}
