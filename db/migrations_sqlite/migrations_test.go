package migrations_sqlite_test

import (
	"database/sql"
	"testing"

	migrations_sqlite "github.com/gabehf/koito/db/migrations_sqlite"
	"github.com/pressly/goose/v3"
	"github.com/stretchr/testify/require"
	_ "modernc.org/sqlite"
)

func TestMigrationsUp(t *testing.T) {
	db, err := sql.Open("sqlite", ":memory:")
	require.NoError(t, err)
	defer db.Close()

	goose.SetBaseFS(migrations_sqlite.Files)
	require.NoError(t, goose.SetDialect("sqlite3"))
	require.NoError(t, goose.Up(db, "."))

	for _, tbl := range []string{"artist_mbz_info", "album_mbz_info"} {
		var name string
		err = db.QueryRow(`SELECT name FROM sqlite_master WHERE type='table' AND name=?`, tbl).Scan(&name)
		require.NoError(t, err)
		require.Equal(t, tbl, name)
	}
}
