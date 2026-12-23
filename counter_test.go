package main

import (
	"bytes"
	"path/filepath"
	"strings"
	"testing"

	"github.com/asdine/storm/v3"
	"github.com/spf13/viper"
	bolt "go.etcd.io/bbolt"
)

// Use Storm directly so a repair in the application's add path can't hide
// an incorrect metadata key, encoding, or off-by-one error.
func checkNextStormID(t *testing.T, db *storm.DB, name string, want int) *DomainData {
	t.Helper()
	d := &DomainData{Domain: name}
	if err := db.Save(d); err != nil {
		t.Fatal(err)
	}
	if d.ID != want {
		t.Fatalf("Storm allocated %d, want %d", d.ID, want)
	}
	return d
}

func TestFixCounter(t *testing.T) {
	defer viper.Reset()
	viper.Set("database_path", filepath.Join(t.TempDir(), "domains.db"))
	run := func(want string) {
		t.Helper()
		cmd := newToolboxCommand()
		var out bytes.Buffer
		cmd.SetOut(&out)
		cmd.SetArgs([]string{"fix-counter"})
		if err := cmd.Execute(); err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(out.String(), want) {
			t.Fatalf("expected %q in %q", want, out.String())
		}
	}
	run("Next automatic ID: 1")
	db := initDB()
	checkNextStormID(t, db, "first.test", 1)
	if err := db.Save(&DomainData{ID: 47, Domain: "legacy.test"}); err != nil {
		t.Fatal(err)
	}
	db.Close()
	run("Previous Storm counter: 1\nCurrent Storm counter: 47\nNext automatic ID: 48")
	run("Previous Storm counter: 47\nCurrent Storm counter: 47")
	db = initDB()
	d := checkNextStormID(t, db, "next.test", 48)
	if err := db.DeleteStruct(d); err != nil {
		t.Fatal(err)
	}
	db.Close()
	run("Next automatic ID: 49")
	db = initDB()
	defer db.Close()
	d, err := insertDomainRecord(db, "new.test", 0)
	if err != nil || d.ID != 49 {
		t.Fatalf("add after deletion: %+v, %v", d, err)
	}
}

func TestCounterAfterMigrationAndExplicitIDs(t *testing.T) {
	db, err := storm.Open(filepath.Join(t.TempDir(), "domains.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	legacy := []legacyDomainRecord{{ID: 9, Domain: "nine.test"}, {ID: 2, Domain: "two.test"}}
	if err := migrateDomainRecords(db, legacy, false); err != nil {
		t.Fatal(err)
	}
	checkNextStormID(t, db, "ten.test", 10)
	for _, entry := range []DomainData{{ID: 20, Domain: "twenty.test"}, {ID: 5, Domain: "five.test"}} {
		if _, err := insertDomainRecord(db, entry.Domain, entry.ID); err != nil {
			t.Fatal(err)
		}
	}
	checkNextStormID(t, db, "next.test", 21)
	if err := migrateDomainRecords(db, legacy, true); err != nil {
		t.Fatal(err)
	}
	checkNextStormID(t, db, "after.test", 22)
}

func TestInvalidCounterRollsBackInsert(t *testing.T) {
	db, err := storm.Open(filepath.Join(t.TempDir(), "domains.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	checkNextStormID(t, db, "first.test", 1)
	if err := db.Bolt.Update(func(tx *bolt.Tx) error {
		return tx.Bucket([]byte("DomainData")).Bucket([]byte("__storm_metadata")).Put([]byte("IDcounter"), []byte{1})
	}); err != nil {
		t.Fatal(err)
	}
	for _, id := range []int{0, 5} {
		if _, err := insertDomainRecord(db, "other.test", id); err == nil {
			t.Fatal("accepted malformed counter")
		}
	}
	var rows []DomainData
	if err := db.All(&rows); err != nil || len(rows) != 1 || rows[0].Domain != "first.test" {
		t.Fatalf("unexpected records %+v, %v", rows, err)
	}
}
