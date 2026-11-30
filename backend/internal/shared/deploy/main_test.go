package deploy_test

import (
	"context"
	"os"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/HenryKropp/app-hub/backend/internal/shared/deploy/deploytest"
)

var pool *pgxpool.Pool

func TestMain(m *testing.M) {
	var err error
	pool, err = deploytest.Pool(context.Background(), "apphub_test_deploy")
	if err != nil {
		panic(err)
	}
	if pool == nil {
		os.Exit(0) // sem banco: os testes deste pacote não rodam
	}
	// The tests expect the sites switch on (new company). The test database
	// lives across runs, and migration 041 turns the switch off where apps
	// already exist, so start from a known state.
	if _, err := pool.Exec(context.Background(), `UPDATE security_settings SET egress_block = TRUE, egress_test_new_sites = 'wait'`); err != nil {
		panic(err)
	}
	os.Exit(m.Run())
}

func ptr[T any](v T) *T { return &v }
