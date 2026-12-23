package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/spf13/viper"
)

func TestPHPVersion(t *testing.T) {
	defer viper.Reset()
	viper.Set("default_runtime", "docker")
	dir := t.TempDir()
	t.Setenv("PATH", dir)
	for _, engine := range []string{"docker", "podman"} {
		err := os.WriteFile(filepath.Join(dir, engine), []byte(`#!/bin/sh
[ "$*" = "exec php-shop-example-org php-fpm -v" ] || exit 2
if [ "$STOPPED" = yes ]; then echo "container stopped" >&2; exit 1; fi
echo "${0##*/} PHP 8.4.1 (fpm-fcgi)"
`), 0755)
		if err != nil {
			t.Fatal(err)
		}
	}
	run := func(args ...string) (string, error) {
		var out bytes.Buffer
		cmd := newToolboxCommand()
		cmd.SetArgs(append([]string{"php-version", "Shop.Example.ORG."}, args...))
		cmd.SetOut(&out)
		cmd.SilenceUsage = true
		cmd.SilenceErrors = true
		err := cmd.Execute()
		return out.String(), err
	}
	t.Setenv("STOPPED", "no")
	if got, err := run(); err != nil || got != "docker PHP 8.4.1 (fpm-fcgi)\n" {
		t.Fatalf("%q %v", got, err)
	}
	if got, err := run("--runtime", "podman"); err != nil || got != "podman PHP 8.4.1 (fpm-fcgi)\n" {
		t.Fatalf("%q %v", got, err)
	}
	t.Setenv("STOPPED", "yes")
	if got, err := run(); err == nil || !strings.Contains(err.Error(), "container stopped") || got != "" {
		t.Fatalf("%q %v", got, err)
	}
}
