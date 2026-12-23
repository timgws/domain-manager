package main

import (
	"fmt"
	"time"

	"github.com/spf13/cobra"
)

func newPHPVersionCommand() *cobra.Command {
	var runtimeOverride string
	cmd := &cobra.Command{
		Use:   "php-version <domain>",
		Short: "Run php-fpm -v inside the site's running container",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			domain := canonicalDomain(args[0])
			if err := validateDomainName(domain); err != nil {
				return err
			}
			engine, err := resolveContainerRuntime(runtimeOverride)
			if err != nil {
				return err
			}
			container := "php-" + dashedDomain(domain)
			output, err := runCommandOutput(cmd.Context(), 15*time.Second, engine, "exec", container, "php-fpm", "-v")
			if err != nil {
				return fmt.Errorf("cannot check PHP-FPM in %s using %s: %s", container, engine, summarizeOutput(output, err))
			}
			_, err = cmd.OutOrStdout().Write(output)
			return err
		},
	}
	cmd.Flags().StringVar(&runtimeOverride, "runtime", "", "Override container runtime (podman or docker)")
	return cmd
}
