package handler

import (
	"context"
	"slices"
	"strings"
	"testing"

	"github.com/HenryKropp/app-hub/backend/internal/database"
)

// runEgressMigration applies every migration before 041 in a scratch
// schema, lets setup fill it, then applies 041. The transaction is undone.
func runEgressMigration(t *testing.T, schema, setup string) (block bool, domains []string) {
	t.Helper()
	ctx := context.Background()
	tx, err := testPool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback(ctx)
	if _, err := tx.Exec(ctx, `CREATE SCHEMA `+schema+`; SET LOCAL search_path = `+schema+`, public`); err != nil {
		t.Fatal(err)
	}
	names, sqls, err := database.MigrationFiles()
	if err != nil {
		t.Fatal(err)
	}
	var m041 string
	for _, n := range names {
		if strings.HasSuffix(n, "041_egress.sql") {
			m041 = sqls[n]
			continue
		}
		if strings.Compare(n[strings.LastIndex(n, "/")+1:], "041") > 0 {
			continue // later migrations run after 041
		}
		if _, err := tx.Exec(ctx, sqls[n]); err != nil {
			t.Fatalf("%s: %v", n, err)
		}
	}
	if m041 == "" {
		t.Fatal("041_egress.sql not found")
	}
	if setup != "" {
		if _, err := tx.Exec(ctx, setup); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := tx.Exec(ctx, m041); err != nil {
		t.Fatalf("041: %v", err)
	}
	if err := tx.QueryRow(ctx, `SELECT egress_block FROM security_settings`).Scan(&block); err != nil {
		t.Fatal(err)
	}
	if err := tx.QueryRow(ctx, `SELECT COALESCE((SELECT external_domains FROM app_security WHERE app_id = 1), '{}')`).Scan(&domains); err != nil {
		t.Fatal(err)
	}
	return block, domains
}

func TestEgressMigrationExistingCompany(t *testing.T) {
	block, domains := runEgressMigration(t, "scratch_041a", `
		INSERT INTO people (name, email, password_hash, role_id) VALUES ('Ada', 'ada@x.com', '', (SELECT id FROM roles WHERE key = 'admin'));
		INSERT INTO apps (slug, name, kind, folder_path, owner_id, manifest, created_by, area_id)
			VALUES ('a', 'A', 'reference', '/a', 1, '{}', 1, (SELECT id FROM areas LIMIT 1));
		INSERT INTO app_security (app_id, external_domains) VALUES (1, '{b.com}') ON CONFLICT (app_id) DO UPDATE SET external_domains = '{b.com}';
		INSERT INTO app_governance (app_id, approved_risk, ever_approved) VALUES (1, '{"domains":["a.com","b.com"]}', TRUE)
			ON CONFLICT (app_id) DO UPDATE SET approved_risk = EXCLUDED.approved_risk, ever_approved = TRUE;`)
	if block {
		t.Fatal("existing company must start with the block off")
	}
	slices.Sort(domains)
	if !slices.Equal(domains, []string{"a.com", "b.com"}) {
		t.Fatalf("external_domains = %v", domains)
	}
}

func TestEgressMigrationNewCompany(t *testing.T) {
	block, _ := runEgressMigration(t, "scratch_041b", "")
	if !block {
		t.Fatal("new company must start with the block on")
	}
}
