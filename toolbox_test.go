package main

import (
	"io"
	"path/filepath"
	"testing"

	"github.com/spf13/viper"
)

func TestToolboxAddDomain(t *testing.T) {
	defer viper.Reset()
	viper.Set("database_path", filepath.Join(t.TempDir(), "domains.db"))
	viper.Set("default_php_version", "8.3")
	db := initDB()
	original := DomainData{ID: 1, Domain: "existing.test", Username: "custom"}
	if err := db.Save(&original); err != nil {
		t.Fatal(err)
	}
	if err := addDomainAlias(db, original.Domain, "alias.test", true); err != nil {
		t.Fatal(err)
	}
	db.Close()

	run := func(wantError bool, args ...string) {
		t.Helper()
		cmd := newToolboxCommand()
		cmd.SetOut(io.Discard)
		cmd.SetErr(io.Discard)
		cmd.SetArgs(append([]string{"add-domain"}, args...))
		if err := cmd.Execute(); (err != nil) != wantError {
			t.Fatalf("%v returned %v, want error %v", args, err, wantError)
		}
	}
	run(false, " Restored.TEST. ")
	run(false, "custom.test", "--id", "7")
	run(true, "existing.TEST.")
	run(true, "alias.test")
	run(true, "other.test", "--id", "1")
	run(true, "invalid/path")

	db = initDB()
	defer db.Close()
	if _, err := createOrLoadDomainRecord(db, "next.test", false); err != nil {
		t.Fatal(err)
	}
	var rows []DomainData
	if err := db.All(&rows); err != nil {
		t.Fatal(err)
	}
	if len(rows) != 4 || rows[0] != original || rows[2].ID != 7 || rows[3].ID != 8 {
		t.Fatalf("unexpected records: %+v", rows)
	}
	d := rows[1]
	if d.Domain != "restored.test" || d.Username != "wp_restored_test" || d.DomainDashed != "restored-test" || d.PHPVersion != "8.3" || d.CreatedAt.IsZero() {
		t.Fatalf("unexpected restored domain: %+v", d)
	}
}
