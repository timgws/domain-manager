package main

import (
	"errors"
	"fmt"

	"github.com/asdine/storm/v3"
	"github.com/spf13/cobra"
)

func newToolboxCommand() *cobra.Command {
	toolbox := &cobra.Command{Use: "toolbox", Short: "Maintain domain records and PHP containers"}
	var id int
	add := &cobra.Command{
		Use:   "add-domain <domain>",
		Short: "Register an existing site in the database without running setup",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			domain := canonicalDomain(args[0])
			if err := validateDomainName(domain); err != nil {
				return err
			}
			if cmd.Flags().Changed("id") && id <= 0 {
				return fmt.Errorf("--id must be positive")
			}

			db := initDB()
			defer db.Close()

			var alias DomainAliasRecord
			if err := db.One("Alias", domain, &alias); err == nil {
				return fmt.Errorf("%q is already an alias for %q", domain, alias.Domain)
			} else if !errors.Is(err, storm.ErrNotFound) {
				return fmt.Errorf("failed to check aliases: %w", err)
			}

			record, err := insertDomainRecord(db, domain, id)
			if err != nil {
				return err
			}
			cmd.Printf("Registered %s (ID %d, PHP port %d) in the database only.\n", domain, record.ID, 9000+record.ID)
			return nil
		},
	}
	add.Flags().IntVar(&id, "id", 0, "Original domain ID (PHP host port minus 9000)")
	toolbox.AddCommand(add, newRebuildPHPCommand(), newPHPVersionCommand(), newFixCounterCommand())
	return toolbox
}
