package main

import (
	"context"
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
	email := strings.ToLower(strings.TrimSpace(os.Getenv("ADMIN_EMAIL")))
	password := os.Getenv("ADMIN_PASSWORD")
	address, err := mail.ParseAddress(email)
	if err != nil || address.Address != email || password == "" {
		log.Fatal("ADMIN_EMAIL must be a valid email and ADMIN_PASSWORD must be set")
	}
	hash, err := adminauth.HashPassword(password)
	if err != nil {
		log.Fatal(err)
	}
	cfg, err := config.Load()
	if err != nil {
		log.Fatal(err)
	}
	db, err := store.Open(context.Background(), cfg.DatabaseURL)
	if err != nil {
		log.Fatal("database connection failed")
	}
	defer db.Close()

	tx, err := db.Begin()
	if err != nil {
		log.Fatal(err)
	}
	defer tx.Rollback()
	if _, err := tx.Exec("SELECT pg_advisory_xact_lock(731904221)"); err != nil {
		log.Fatal(err)
	}
	var count int
	if err := tx.QueryRow("SELECT count(*) FROM admin_users").Scan(&count); err != nil {
		log.Fatal("admin schema missing; run reviewed migrations first")
	}
	if count != 0 {
		log.Fatal("bootstrap refused: an administrator already exists")
	}
	var id string
	err = tx.QueryRow(`
		INSERT INTO admin_users (email, password_hash, role)
		VALUES ($1, $2, 'platform_admin')
		RETURNING id::text
	`, email, hash).Scan(&id)
	if err != nil {
		log.Fatal(err)
	}
	if _, err := tx.Exec(`
		INSERT INTO admin_audit_events (actor_admin_id, action, resource_type, resource_id, outcome, metadata)
		VALUES ($1, 'admin.bootstrap', 'admin_user', $1, 'success', '{"method":"one_time_cli"}'::jsonb)
	`, id); err != nil {
		log.Fatal(err)
	}
	if err := tx.Commit(); err != nil {
		log.Fatal(err)
	}
	fmt.Println("Initial platform administrator provisioned. Remove ADMIN_PASSWORD from the environment.")
}
