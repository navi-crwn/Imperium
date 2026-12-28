package db

import (
	"os"
	"path/filepath"
	"testing"
)

// The database holds the secrets of every app: nobody but the account that runs Imperium may read it, also when an
// older version made it readable.
func TestDatabaseIsPrivate(t *testing.T) {
	path := filepath.Join(t.TempDir(), "i.db")
	check := func(when string) {
		t.Helper()
		for _, name := range []string{path, path + "-wal", path + "-shm"} {
			st, err := os.Stat(name)
			if err != nil {
				t.Fatalf("%s: %v", when, err)
			}
			if st.Mode().Perm()&0o077 != 0 {
				t.Errorf("%s: %s has mode %o", when, filepath.Base(name), st.Mode().Perm())
			}
		}
	}
	d, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	d.AddAudit(t.Context(), &Audit{Action: "x"})
	check("a new database")
	for _, name := range []string{path, path + "-wal", path + "-shm"} { // as versions up to 1.4.0 left it, and still open
		if err := os.Chmod(name, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	d2, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	check("a database of an older version")
	d2.Close()
	d.Close()
	if _, err := Open(filepath.Join(t.TempDir(), "no", "such", "folder.db")); err == nil {
		t.Error("a folder that is not there gives no error")
	}
}
