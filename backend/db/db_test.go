package db

import (
	"context"
	"errors"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

func TestMigrate(t *testing.T) {
	url := os.Getenv("TEST_DATABASE_URL")
	if url == "" {
		t.Skip("TEST_DATABASE_URL is not set")
	}
	ctx := context.Background()

	pool, err := Open(ctx, url)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()

	// A second run must be a no-op, because the server migrates on every start.
	for range 2 {
		if err := Migrate(ctx, pool); err != nil {
			t.Fatal(err)
		}
	}

	for _, table := range []string{"users", "sessions", "photos", "river_job"} {
		var found bool
		err := pool.QueryRow(ctx, `SELECT to_regclass($1) IS NOT NULL`, table).Scan(&found)
		if err != nil {
			t.Fatal(err)
		}
		if !found {
			t.Errorf("table %s does not exist", table)
		}
	}

	t.Run("duplicate photo per owner is rejected", func(t *testing.T) {
		tx, err := pool.Begin(ctx)
		if err != nil {
			t.Fatal(err)
		}
		defer tx.Rollback(ctx)

		var owner int64
		err = tx.QueryRow(ctx, `INSERT INTO users (login, password_hash, role)
			VALUES ('alice', 'x', 'user') RETURNING id`).Scan(&owner)
		if err != nil {
			t.Fatal(err)
		}

		insert := `INSERT INTO photos (owner_id, sha256, mime, size)
			VALUES ($1, decode(repeat('ab', 32), 'hex'), 'image/jpeg', 1)`
		if _, err := tx.Exec(ctx, insert, owner); err != nil {
			t.Fatal(err)
		}
		_, err = tx.Exec(ctx, insert, owner)
		var pgErr *pgconn.PgError
		if !errors.As(err, &pgErr) || pgErr.Code != "23505" {
			t.Fatalf("got %v, want unique violation", err)
		}
	})
}

func TestMigrateConcurrent(t *testing.T) {
	url := os.Getenv("TEST_DATABASE_URL")
	if url == "" {
		t.Skip("TEST_DATABASE_URL is not set")
	}
	first := freshDatabase(t, context.Background(), url)
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	cfg := first.Config()
	cfg.MinConns, cfg.MinIdleConns, cfg.MaxConns = 0, 0, 1
	second, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		t.Fatal(err)
	}
	defer second.Close()

	start := make(chan struct{})
	results := make(chan error, 2)
	for _, pool := range []*pgxpool.Pool{first, second} {
		go func() {
			<-start
			results <- Migrate(ctx, pool)
		}()
	}
	close(start)
	for range 2 {
		if err := <-results; err != nil {
			t.Error(err)
		}
	}
	if t.Failed() {
		return
	}

	// Stall River and check that another process still cannot take the lock.
	tx, err := first.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback(context.Background())
	if _, err := tx.Exec(ctx, "LOCK TABLE river_migration IN ACCESS EXCLUSIVE MODE"); err != nil {
		t.Fatal(err)
	}
	go func() { results <- Migrate(ctx, second) }()

	ticker := time.NewTicker(10 * time.Millisecond)
	defer ticker.Stop()
	for {
		var blocked bool
		err := tx.QueryRow(ctx, `
			SELECT EXISTS (
				SELECT FROM pg_locks
				WHERE relation = 'river_migration'::regclass
				  AND NOT granted
				  AND pg_backend_pid() = ANY(pg_blocking_pids(pid))
			)`).Scan(&blocked)
		if err != nil {
			t.Fatal(err)
		}
		if blocked {
			break
		}
		select {
		case <-ticker.C:
		case err := <-results:
			t.Fatalf("migration returned before waiting for River: %v", err)
		case <-ctx.Done():
			t.Fatal(ctx.Err())
		}
	}
	var acquired bool
	if err := tx.QueryRow(ctx, "SELECT pg_try_advisory_xact_lock($1, 0)", migrationLockClass).Scan(&acquired); err != nil {
		t.Fatal(err)
	}
	if acquired {
		t.Error("migration lock was available while River was blocked")
	}
	if err := tx.Rollback(ctx); err != nil {
		t.Fatal(err)
	}
	if err := <-results; err != nil {
		t.Fatal(err)
	}
}

// A build older than the database must not run against it.
func TestMigrateRefusesNewerDatabase(t *testing.T) {
	url := os.Getenv("TEST_DATABASE_URL")
	if url == "" {
		t.Skip("TEST_DATABASE_URL is not set")
	}
	ctx := context.Background()
	pool := freshDatabase(t, ctx, url)
	if err := Migrate(ctx, pool); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, "INSERT INTO goose_db_version (version_id, is_applied) VALUES (99999, true)"); err != nil {
		t.Fatal(err)
	}
	if err := Migrate(ctx, pool); err == nil || !strings.Contains(err.Error(), "99999") {
		t.Errorf("Migrate = %v, want a refusal", err)
	}
}
