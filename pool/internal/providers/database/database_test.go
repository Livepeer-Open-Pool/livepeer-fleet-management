package database_test

import (
	"path/filepath"
	"testing"

	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/pool/internal/providers/database"
)

// A store that writes through the read pool by mistake is told at once,
// rather than writing beside the one connection every other store waits its
// turn on.
func TestOnlyTheWriteConnectionWrites(t *testing.T) {
	db, err := database.Open(filepath.Join(t.TempDir(), "pool.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	if _, err := db.Write.Exec(`CREATE TABLE notes (body TEXT)`); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Read.Exec(`INSERT INTO notes (body) VALUES ('by mistake')`); err == nil {
		t.Fatal("the read pool wrote")
	}
	if _, err := db.Write.Exec(`INSERT INTO notes (body) VALUES ('in turn')`); err != nil {
		t.Fatal(err)
	}
	var n int
	if err := db.Read.QueryRow(`SELECT count(*) FROM notes`).Scan(&n); err != nil || n != 1 {
		t.Fatalf("the read pool reads %d notes (%v); want the one written in turn", n, err)
	}
}
