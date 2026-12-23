package main

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/spf13/cobra"
	"github.com/spf13/viper"
)

const phpVersionExpr = `[0-9]+\.[0-9]+(\.[0-9]+)?`

var phpVersionPattern = regexp.MustCompile("^" + phpVersionExpr + "$")
var phpBasePattern = regexp.MustCompile(`^FROM php:(` + phpVersionExpr + `)-fpm(\r?\n|$)`)

func newRebuildPHPCommand() *cobra.Command {
	var version, engine string
	cmd := &cobra.Command{
		Use:   "rebuild-php <domain>",
		Short: "Rebuild and recreate only the PHP service using the existing Compose configuration",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			domain := canonicalDomain(args[0])
			if err := validateDomainName(domain); err != nil {
				return err
			}
			if cmd.Flags().Changed("php-version") && !phpVersionPattern.MatchString(version) {
				return fmt.Errorf("expected a PHP version like 8.5 or 8.5.1")
			}
			if engine == "" {
				engine = viper.GetString("default_runtime")
			}
			if engine == "" {
				engine = "podman"
			}
			if engine != "podman" && engine != "docker" {
				return fmt.Errorf("unsupported runtime %q", engine)
			}
			db := initDB()
			defer db.Close()
			d, err := getDomainByName(db, domain)
			if err != nil {
				return err
			}
			if d.Domain != domain {
				return fmt.Errorf("database lookup for %s returned %s", domain, d.Domain)
			}
			builtVersion, err := rebuildPHP(cmd, *d, engine, version)
			if err != nil {
				return err
			}
			if version != "" || builtVersion != d.PHPVersion {
				if err := db.UpdateField(d, "PHPVersion", builtVersion); err != nil {
					return fmt.Errorf("PHP recreated but failed to save version: %w", err)
				}
			}
			cmd.Printf("Recreated PHP for %s\n", domain)
			return nil
		},
	}
	cmd.Flags().StringVar(&version, "php-version", "", "Change the PHP base image version (e.g. 8.5)")
	cmd.Flags().StringVar(&engine, "runtime", "", "Override container runtime (podman or docker)")
	return cmd
}

func rebuildPHP(cmd *cobra.Command, d DomainData, engine, version string) (string, error) {
	dir := domainOutputDir(&d)
	compose := func(args ...string) error {
		c := exec.Command(engine+"-compose", append([]string{"-f", "docker-compose.yml"}, args...)...)
		c.Dir = dir
		c.Stdout = cmd.OutOrStdout()
		c.Stderr = cmd.ErrOrStderr()
		return c.Run()
	}
	path := filepath.Join(dir, "php-fpm.Dockerfile")
	original, err := os.ReadFile(path)
	if err != nil {
		return "", err
	}
	// Verify the whole file using the version on disk, which may differ
	// from both the recorded version and the requested upgrade.
	base := phpBasePattern.FindSubmatch(original)
	if base == nil {
		return "", fmt.Errorf("refusing to rebuild: expected %s to start with FROM php:<version>-fpm", path)
	}
	d.PHPVersion = string(base[1])
	templatePath := filepath.Join(viper.GetString("template_dir"), "php-fpm.Dockerfile.tmpl")
	expected, err := renderTemplateWithFuncs(templatePath, d)
	if err != nil {
		return "", fmt.Errorf("cannot verify Dockerfile against %s: %w", templatePath, err)
	}
	if string(original) != expected {
		return "", fmt.Errorf("refusing to rebuild: %s differs from %s rendered for %s (PHP %s)", path, templatePath, d.Domain, d.PHPVersion)
	}
	changed := version != "" && version != d.PHPVersion
	if changed {
		d.PHPVersion = version
		updated, err := renderTemplateWithFuncs(templatePath, d)
		if err != nil {
			return "", err
		}
		if updated != strings.Replace(expected, string(base[1]), version, 1) {
			return "", fmt.Errorf("cannot change only the PHP base version in %s", path)
		}
		if err := os.WriteFile(path, []byte(updated), 0); err != nil {
			return "", err
		}
	}
	restore := func(cause error) error {
		if changed {
			if err := os.WriteFile(path, original, 0); err != nil {
				return fmt.Errorf("%w, restoring Dockerfile failed: %v", cause, err)
			}
		}
		return cause
	}
	if err := compose("build", "--pull", "php"); err != nil {
		return "", restore(fmt.Errorf("PHP build failed: %w", err))
	}
	if err := compose("up", "-d", "--no-deps", "--no-build", "--force-recreate", "php"); err != nil {
		return "", restore(fmt.Errorf("PHP image built but recreation failed, check the container before retrying: %w", err))
	}
	return d.PHPVersion, nil
}
