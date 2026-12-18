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

var provisionableRoles = map[string]bool{
	"directory_manager": true,
	"verifier":          true,
	"auditor":           true,
	"case_manager":      true,
	"privacy_officer":   true,
}

func main() {
	email := strings.ToLower(strings.TrimSpace(os.Getenv("ADMIN_EMAIL")))
	password := os.Getenv("ADMIN_PASSWORD")
	role := strings.TrimSpace(strings.ToLower(os.Getenv("ADMIN_ROLE")))
	provisionedBy := strings.ToLower(strings.TrimSpace(os.Getenv("ADMIN_PROVISIONED_BY_EMAIL")))
	_ = os.Unsetenv("ADMIN_PASSWORD")

	address, err := mail.ParseAddress(email)
	if err != nil || address.Address != email || len(password) < 12 || len(password) > 1024 {
		log.Fatal("ADMIN_EMAIL must be valid and ADMIN_PASSWORD must contain 12–1024 bytes")
	}
	if !provisionableRoles[role] {
		log.Fatal("ADMIN_ROLE must be directory_manager, verifier, auditor, case_manager, or privacy_officer")
	}
	actorAddress, err := mail.ParseAddress(provisionedBy)
	if err != nil || actorAddress.Address != provisionedBy {
		log.Fatal("ADMIN_PROVISIONED_BY_EMAIL must identify an existing platform administrator")
	}

	hash, err := adminauth.HashPassword(password)
	password = ""
	if err != nil {
		log.Fatal("administrator password could not be hashed")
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
		log.Fatal("administrator provisioning transaction failed")
	}
	defer tx.Rollback()
	if _, err := tx.Exec("SELECT pg_advisory_xact_lock(731904222)"); err != nil {
		log.Fatal("administrator provisioning lock failed")
	}

	var actorID string
	err = tx.QueryRow(`
		SELECT id::text FROM admin_users
		WHERE email = $1 AND role = 'platform_admin' AND is_active = TRUE
	`, provisionedBy).Scan(&actorID)
	if err != nil {
		log.Fatal("an active platform administrator matching ADMIN_PROVISIONED_BY_EMAIL is required")
	}

	var newID string
	err = tx.QueryRow(`
		INSERT INTO admin_users (email, password_hash, role, created_by)
		VALUES ($1, $2, $3, $4::uuid)
		RETURNING id::text
	`, email, hash, role, actorID).Scan(&newID)
	if err != nil {
		log.Fatal("administrator account could not be created")
	}
	metadata, _ := json.Marshal(map[string]string{"method": "operator_cli", "role": role})
	if _, err := tx.Exec(`
		INSERT INTO admin_audit_events
			(actor_admin_id, action, resource_type, resource_id, outcome, metadata)
		VALUES ($1::uuid, 'admin.provision', 'admin_user', $2, 'success', $3::jsonb)
	`, actorID, newID, metadata); err != nil {
		log.Fatal("administrator provisioning audit failed")
	}
	if err := tx.Commit(); err != nil {
		log.Fatal("administrator provisioning commit failed")
	}
	fmt.Printf("Provisioned %s with role %s. Deliver credentials through an approved secure channel.\n", email, role)
}
