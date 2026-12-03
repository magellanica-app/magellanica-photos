package db

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"os"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// TestAppRole hands a database that the superuser migrated to the application's role, which then
// has to be able to do everything the application does to it.
func TestAppRole(t *testing.T) {
	url := os.Getenv("TEST_DATABASE_URL")
	if url == "" {
		t.Skip("TEST_DATABASE_URL is not set")
	}
	ctx := context.Background()
	// Roles belong to the whole cluster, so each run has its own. Cleanups run last first: the
	// database goes before the role that owns it.
	suffix := make([]byte, 8)
	if _, err := rand.Read(suffix); err != nil {
		t.Fatal(err)
	}
	role := "app_" + hex.EncodeToString(suffix)
	t.Cleanup(func() {
		conn, err := pgx.Connect(ctx, url)
		if err != nil {
			t.Error(err)
			return
		}
		defer conn.Close(ctx)
		if _, err := conn.Exec(ctx, "DROP ROLE IF EXISTS "+role); err != nil {
			t.Error(err)
		}
	})
	super := freshDatabase(t, ctx, url)
	script := strings.Replace(AppRoleSQL, "'magellanica'", "'"+role+"'", 1)
	run := func(pool *pgxpool.Pool, sql string) {
		t.Helper()
		if _, err := pool.Exec(ctx, sql); err != nil {
			t.Fatal(err)
		}
	}

	if err := Migrate(ctx, super); err != nil {
		t.Fatal(err)
	}
	// What the public demo's journal and a later migration may add: a schema with its own things.
	run(super, `CREATE SCHEMA extra; CREATE TYPE extra.mood AS ENUM ('ok'); CREATE DOMAIN extra.positive AS int CHECK (VALUE > 0);
		CREATE SEQUENCE extra.numbers; CREATE VIEW extra.logins AS SELECT login FROM users;
		CREATE FUNCTION extra.one() RETURNS int LANGUAGE sql AS 'SELECT 1'`)
	run(super, script)
	run(super, script) // Again, as after a restore.
	run(super, "ALTER ROLE "+role+" PASSWORD 'secret'")

	cfg := super.Config()
	cfg.ConnConfig.User, cfg.ConnConfig.Password = role, "secret"
	app, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(app.Close)

	var superuser bool
	if err := app.QueryRow(ctx, `SELECT rolsuper FROM pg_roles WHERE rolname = current_user`).Scan(&superuser); err != nil || superuser {
		t.Fatalf("superuser = %v, error = %v", superuser, err)
	}
	if err := Migrate(ctx, app); err != nil {
		t.Fatal(err)
	}
	// What migrations do: change what is there, add schemas and types, find the extension.
	run(app, `CREATE EXTENSION IF NOT EXISTS vector;
		ALTER TABLE photos ADD COLUMN app_role_check int; ALTER TYPE river_job_state ADD VALUE 'app_role_check';
		ALTER TYPE extra.mood ADD VALUE 'fine'; ALTER VIEW extra.logins RENAME TO names; CREATE OR REPLACE FUNCTION extra.one() RETURNS int LANGUAGE sql AS 'SELECT 2';
		CREATE SCHEMA more; REINDEX TABLE river_job;
		INSERT INTO users (login, password_hash, role) VALUES ('anna', 'x', 'user')`)

	var others []string
	rows, err := super.Query(ctx, `
		SELECT name FROM (
			SELECT c.oid::regclass::text AS name, c.relowner AS owner, c.oid, 'pg_class'::regclass AS class, c.relnamespace AS namespace FROM pg_class c
			UNION ALL SELECT p.oid::regprocedure::text, p.proowner, p.oid, 'pg_proc'::regclass, p.pronamespace FROM pg_proc p
			UNION ALL SELECT t.oid::regtype::text, t.typowner, t.oid, 'pg_type'::regclass, t.typnamespace FROM pg_type t WHERE t.typelem = 0
		) o JOIN pg_namespace n ON n.oid = o.namespace
		WHERE n.nspname !~ '^pg_' AND n.nspname <> 'information_schema' AND o.owner <> $1::regrole
			AND NOT EXISTS (SELECT FROM pg_depend d WHERE d.classid = o.class AND d.objid = o.oid AND d.deptype IN ('e', 'i'))`, role)
	if err != nil {
		t.Fatal(err)
	}
	if others, err = pgx.CollectRows(rows, pgx.RowTo[string]); err != nil {
		t.Fatal(err)
	}
	if len(others) > 0 {
		t.Errorf("still owned by others: %s", strings.Join(others, ", "))
	}
}

// TestAppRoleOnEmptyDatabase is a new installation: the role migrates from nothing.
func TestAppRoleOnEmptyDatabase(t *testing.T) {
	url := os.Getenv("TEST_DATABASE_URL")
	if url == "" {
		t.Skip("TEST_DATABASE_URL is not set")
	}
	ctx := context.Background()
	suffix := make([]byte, 8)
	if _, err := rand.Read(suffix); err != nil {
		t.Fatal(err)
	}
	role := "app_" + hex.EncodeToString(suffix)
	t.Cleanup(func() {
		conn, err := pgx.Connect(ctx, url)
		if err != nil {
			t.Error(err)
			return
		}
		defer conn.Close(ctx)
		if _, err := conn.Exec(ctx, "DROP ROLE IF EXISTS "+role); err != nil {
			t.Error(err)
		}
	})
	super := freshDatabase(t, ctx, url)
	if _, err := super.Exec(ctx, strings.Replace(AppRoleSQL, "'magellanica'", "'"+role+"'", 1)+"; ALTER ROLE "+role+" PASSWORD 'secret'"); err != nil {
		t.Fatal(err)
	}
	cfg := super.Config()
	cfg.ConnConfig.User, cfg.ConnConfig.Password = role, "secret"
	app, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(app.Close)
	if err := Migrate(ctx, app); err != nil {
		t.Fatal(err)
	}
}
