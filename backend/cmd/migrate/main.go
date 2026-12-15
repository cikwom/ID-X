package main

import (
	"context"
	"fmt"
	"log"
	"os"
	"time"

	"github.com/cikwom/id-x/backend/internal/config"
	"github.com/cikwom/id-x/backend/internal/migrate"
	"github.com/cikwom/id-x/backend/internal/store"
)

func main() {
	directory := "../database/migrations"
	if len(os.Args) > 2 {
		log.Fatalf("usage: go run ./cmd/migrate [migration-directory]")
	}
	if len(os.Args) == 2 {
		directory = os.Args[1]
	}

	cfg, err := config.Load()
	if err != nil {
		log.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()

	db, err := store.Open(ctx, cfg.DatabaseURL)
	if err != nil {
		log.Fatalf("connect to database: %v", err)
	}
	defer db.Close()

	if err := migrate.Up(ctx, db, directory); err != nil {
		log.Fatal(err)
	}
	fmt.Println("Database migrations are up to date.")
}
