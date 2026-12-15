//go:build integration

package integration

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"fmt"
	"os"
	"strings"
	"testing"
	"time"

	_ "github.com/jackc/pgx/v5/stdlib"
	"github.com/stretchr/testify/require"
)

const (
	defaultPGHost     = "127.0.0.1"
	defaultPGPort     = "5432"
	defaultPGUser     = "postgres"
	defaultPGPassword = "postgres"
)

type pgConfig struct {
	Host     string
	Port     string
	User     string
	Password string
}

func readPGConfig() pgConfig {
	return pgConfig{
		Host:     envOrDefault("POSTGRES_HOST", defaultPGHost),
		Port:     envOrDefault("POSTGRES_PORT", defaultPGPort),
		User:     envOrDefault("POSTGRES_USER", defaultPGUser),
		Password: envOrDefault("POSTGRES_PASSWORD", defaultPGPassword),
	}
}

func envOrDefault(key, fallback string) string {
	if v := strings.TrimSpace(os.Getenv(key)); v != "" {
		return v
	}

	return fallback
}

func (c pgConfig) dsn(dbName string) string {
	return fmt.Sprintf(
		"host=%s port=%s user=%s password=%s dbname=%s sslmode=disable",
		c.Host,
		c.Port,
		c.User,
		c.Password,
		dbName,
	)
}

func createScratchDB(t *testing.T, prefix string) (pgConfig, string) {
	t.Helper()

	cfg := readPGConfig()

	var suffix [6]byte
	_, err := rand.Read(suffix[:])
	require.NoError(t, err)

	dbName := fmt.Sprintf("%s_%s", prefix, hex.EncodeToString(suffix[:]))

	adminDB, err := sql.Open("pgx", cfg.dsn(defaultPGUser))
	require.NoError(t, err)

	ctx, cancel := context.WithTimeout(t.Context(), 15*time.Second)
	defer cancel()

	require.NoError(t, adminDB.PingContext(ctx))

	_, err = adminDB.ExecContext(ctx, fmt.Sprintf(`CREATE DATABASE "%s"`, dbName))
	require.NoError(t, err)

	t.Cleanup(func() {
		dropCtx, dropCancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer dropCancel()

		_, _ = adminDB.ExecContext(dropCtx, fmt.Sprintf(`DROP DATABASE IF EXISTS "%s" WITH (FORCE)`, dbName))
		_ = adminDB.Close()
	})

	return cfg, dbName
}
