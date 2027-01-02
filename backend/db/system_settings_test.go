package db

import (
	"context"
	"io/fs"
	"os"
	"testing"

	"github.com/jackc/pgx/v5/stdlib"
	"github.com/pressly/goose/v3"
)

// TestSystemSettingsMigration checks that 00082 carries every setting into the one table and back.
func TestSystemSettingsMigration(t *testing.T) {
	url := os.Getenv("TEST_DATABASE_URL")
	if url == "" {
		t.Skip("TEST_DATABASE_URL is not set")
	}
	ctx := context.Background()
	pool := freshDatabase(t, ctx, url)

	sqlDB := stdlib.OpenDBFromPool(pool)
	defer sqlDB.Close()
	dir, err := fs.Sub(migrations, "migrations")
	if err != nil {
		t.Fatal(err)
	}
	provider, err := goose.NewProvider(goose.DialectPostgres, sqlDB, dir)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := provider.UpTo(ctx, 81); err != nil {
		t.Fatal(err)
	}
	// password_admins_only alone keeps its default, to tell it from create_users.
	if _, err := pool.Exec(ctx, `
		UPDATE preview_settings SET format = 'jpeg', webp_quality = 61, webp_effort = 5, jpeg_quality = 62, grid_edge = 300, viewer_edge = 3000;
		UPDATE metadata_settings SET show_location = true;
		UPDATE video_settings SET transcode = 'upload';
		UPDATE media_settings SET warm = true;
		UPDATE sign_in_settings SET create_users = true, allowed = '{example.com,a@example.org}', password_admins_only = false;
		UPDATE storage_settings SET reserve_bytes = 5368709120;
		UPDATE face_settings SET retry_min_score = 0.5, regroup_pending = true`); err != nil {
		t.Fatal(err)
	}

	check := func(what, query, want string) {
		t.Helper()
		var got string
		if err := pool.QueryRow(ctx, query).Scan(&got); err != nil {
			t.Fatalf("%s: %v", what, err)
		}
		if got != want {
			t.Errorf("%s: got %s, want %s", what, got, want)
		}
	}

	if _, err := provider.UpTo(ctx, 82); err != nil {
		t.Fatal(err)
	}
	check("system settings", `SELECT s::text FROM system_settings s`,
		`(1,jpeg,61,5,62,300,3000,t,upload,t,t,"{example.com,a@example.org}",f,5368709120,0.5,t)`)
	check("the reserve as older compose files read it", `SELECT reserve_bytes::text FROM storage_settings`, "5368709120")

	if _, err := provider.DownTo(ctx, 81); err != nil {
		t.Fatal(err)
	}
	for table, want := range map[string]string{
		"preview_settings":  "(1,jpeg,61,5,62,300,3000)",
		"metadata_settings": "(1,t)",
		"video_settings":    "(1,upload)",
		"media_settings":    "(1,t)",
		"sign_in_settings":  `(1,t,"{example.com,a@example.org}",f)`,
		"storage_settings":  "(1,5368709120)",
		"face_settings":     "(1,0.5,t)",
	} {
		check(table+" after going back", "SELECT s::text FROM "+table+" s", want)
	}
}
