package postgres

import (
	"context"
	"os"
	"strings"
	"testing"
	"time"

	"chronos/backend/internal/domain"
	"chronos/backend/internal/engine"
	"chronos/backend/internal/store"
	"chronos/backend/internal/store/migrations"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

var _ store.Store = (*Store)(nil)

func TestEmbeddedMigrationsIntegrity(t *testing.T) {
	ups, err := migrations.UpFiles()
	require.NoError(t, err)
	require.NotEmpty(t, ups)
	assert.Contains(t, ups, "000001_init.up.sql")

	rawUp, err := migrations.Files.ReadFile("000001_init.up.sql")
	require.NoError(t, err)
	upSQL := string(rawUp)
	requiredTables := []string{
		"users",
		"sessions",
		"universes",
		"universe_shares",
		"factions",
		"relationships",
		"timelines",
		"simulation_rules",
		"scheduled_events",
		"conditional_events",
		"event_executions",
		"snapshots",
		"simulation_jobs",
	}
	for _, tbl := range requiredTables {
		assert.True(t, strings.Contains(upSQL, "CREATE TABLE IF NOT EXISTS "+tbl), "missing table %s in migration", tbl)
	}

	rawDown, err := migrations.Files.ReadFile("000001_init.down.sql")
	require.NoError(t, err)
	assert.Contains(t, string(rawDown), "DROP TABLE IF EXISTS users;")
}

func TestPostgresIntegrationWhenDatabaseAvailable(t *testing.T) {
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("TEST_DATABASE_URL not set; skipping live PostgreSQL integration test")
	}

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	pool, err := pgxpool.New(ctx, dsn)
	require.NoError(t, err)
	defer pool.Close()

	require.NoError(t, migrations.RunUp(ctx, pool))

	st := New(pool)
	require.NoError(t, st.Ping(ctx))

	uid := uuid.NewString()[:8]
	user, err := st.CreateUser(ctx, domain.User{
		Email:        "pgtest-" + uid + "@chronos.local",
		Username:     "pguser_" + uid,
		DisplayName:  "PG Tester",
		PasswordHash: "hashed-pw",
		Theme:        "dark",
	})
	require.NoError(t, err)

	univ, rootTL, err := st.CreateUniverse(ctx, domain.Universe{
		OwnerID:     user.ID,
		Name:        "PG Universe",
		Description: "Integration test universe",
		Seed:        42,
		InitialConfig: domain.InitialUniverseConfig{
			Factions: []domain.FactionState{
				{ID: "sol", Name: "Solaris", Population: 100, Food: 100, Energy: 100, Materials: 100, Technology: 10, Stability: 500},
			},
			Rules: engine.DefaultRuleSet(),
		},
	}, "Root")
	require.NoError(t, err)
	assert.Equal(t, int64(0), rootTL.CurrentTick)

	snap0, err := st.GetSnapshotAtTick(ctx, rootTL.ID, user.ID, 0)
	require.NoError(t, err)
	assert.Equal(t, int64(0), snap0.Tick)
	assert.Len(t, snap0.StateHash, 64)

	require.NoError(t, st.DeleteUniverse(ctx, univ.ID, user.ID))
}
