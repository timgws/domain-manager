package main

import (
	"encoding/binary"
	"fmt"

	"github.com/asdine/storm/v3"
	"github.com/spf13/cobra"
	bolt "go.etcd.io/bbolt"
)

const maxDomainID = 65535 - 9000

type counterReport struct {
	highest, before, after int64
}

// Storm v3.2.1 stores the last issued ID as a big-endian int64, independently
// of Bolt's bucket sequence. Explicit IDs bypass Storm's increment logic.
func syncDomainCounter(tx *bolt.Tx, domains []DomainData, floor int64) (counterReport, error) {
	var r counterReport
	for _, d := range domains {
		r.highest = max(r.highest, int64(d.ID))
	}
	bucket := tx.Bucket([]byte("DomainData"))
	if bucket == nil && len(domains) == 0 && floor == 0 {
		return r, nil
	}
	if bucket == nil {
		return r, fmt.Errorf("missing DomainData bucket")
	}
	meta := bucket.Bucket([]byte("__storm_metadata"))
	if meta == nil {
		return r, fmt.Errorf("missing Storm metadata for DomainData")
	}
	key := []byte("IDcounter")
	if raw := meta.Get(key); raw != nil {
		if len(raw) != 8 || raw[0]&0x80 != 0 {
			return r, fmt.Errorf("invalid Storm DomainData IDcounter")
		}
		r.before = int64(binary.BigEndian.Uint64(raw))
	}
	r.after = max(r.before, r.highest, floor)
	if r.after > r.before {
		return r, meta.Put(key, binary.BigEndian.AppendUint64(nil, uint64(r.after)))
	}
	return r, nil
}

func newFixCounterCommand() *cobra.Command {
	return &cobra.Command{
		Use:   "fix-counter",
		Short: "Raise Storm's domain ID counter to cover existing domain IDs",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			db := initDB()
			defer db.Close()
			var report counterReport
			err := db.Bolt.Update(func(tx *bolt.Tx) error {
				var domains []DomainData
				if err := db.WithTransaction(tx).All(&domains); err != nil {
					return err
				}
				var err error
				report, err = syncDomainCounter(tx, domains, 0)
				return err
			})
			if err != nil {
				return err
			}
			cmd.Printf("Highest existing domain ID: %d\nPrevious Storm counter: %d\nCurrent Storm counter: %d\n", report.highest, report.before, report.after)
			if report.after >= maxDomainID {
				cmd.Println("No automatic IDs remain in the PHP port range.")
			} else {
				cmd.Printf("Next automatic ID: %d\n", report.after+1)
			}
			return nil
		},
	}
}

func saveNewDomain(db *storm.DB, record *DomainData) error {
	return db.Bolt.Update(func(tx *bolt.Tx) error {
		node := db.WithTransaction(tx)
		var domains []DomainData
		if err := node.All(&domains); err != nil {
			return err
		}
		for _, existing := range domains {
			if canonicalDomain(existing.Domain) == record.Domain {
				return fmt.Errorf("domain %q already exists", record.Domain)
			}
			if existing.ID == record.ID {
				return fmt.Errorf("ID %d already belongs to %q", record.ID, existing.Domain)
			}
		}
		explicit := record.ID != 0
		if !explicit {
			// Repair older installations before Storm can reuse an occupied ID.
			report, err := syncDomainCounter(tx, domains, 0)
			if err != nil {
				return err
			}
			if report.after >= maxDomainID {
				return fmt.Errorf("no automatic domain IDs remain in the PHP port range")
			}
		}
		if err := node.Save(record); err != nil {
			return fmt.Errorf("failed to save domain record: %w", err)
		}
		if explicit {
			_, err := syncDomainCounter(tx, domains, int64(record.ID))
			return err
		}
		return nil
	})
}
