package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/spf13/viper"
)

func TestRebuildPHP(t *testing.T) {
	root := t.TempDir()
	defer viper.Reset()
	viper.Set("database_path", filepath.Join(root, "domains.db"))
	viper.Set("base_output_dir", root)
	viper.Set("template_dir", root)
	viper.Set("default_php_version", "8.3")
	t.Setenv("PATH", root)
	db := initDB()
	d, err := insertDomainRecord(db, "example.org", 12)
	db.Close()
	if err != nil {
		t.Fatal(err)
	}
	dir := domainOutputDir(d)
	if err := os.Mkdir(dir, 0755); err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(dir, "php-fpm.Dockerfile")
	const custom = "\r\n# custom settings\n"
	for path, contents := range map[string]string{
		filepath.Join(root, "php-fpm.Dockerfile.tmpl"): "FROM php:{{ .PHPVersion }}-fpm" + custom,
		file:                                  "FROM php:8.3-fpm" + custom,
		filepath.Join(root, "podman-compose"): "#!/bin/sh\necho \"$*\" >> calls\nexit ${STATUS:-0}\n",
	} {
		if err := os.WriteFile(path, []byte(contents), 0755); err != nil {
			t.Fatal(err)
		}
	}
	check := func(path, want string) {
		t.Helper()
		got, err := os.ReadFile(path)
		if err != nil || string(got) != want {
			t.Fatalf("%s: got %q, want %q, err %v", path, got, want, err)
		}
	}
	run := func(args ...string) error {
		cmd := newToolboxCommand()
		cmd.SetArgs(append([]string{"rebuild-php", "example.org"}, args...))
		return cmd.Execute()
	}
	for _, modified := range []string{"FROM php:8.3-fpm" + custom + "# local change\n", "FROM php:8.4-fpm" + custom + "# local change\n", "FROM php:8.4-cli" + custom, "FROM other/php:8.4-fpm" + custom} {
		if err := os.WriteFile(file, []byte(modified), 0644); err != nil {
			t.Fatal(err)
		}
		for _, args := range [][]string{nil, {"--php-version", "8.5"}} {
			if err := run(args...); err == nil || !strings.Contains(err.Error(), "refusing to rebuild") {
				t.Fatalf("expected mismatch, got %v", err)
			}
			check(file, modified)
		}
	}
	if _, err := os.Stat(filepath.Join(dir, "calls")); !os.IsNotExist(err) {
		t.Fatal("unexpected Compose invocation")
	}
	if err := os.WriteFile(file, []byte("FROM php:8.4.1-fpm"+custom), 0644); err != nil {
		t.Fatal(err)
	}
	t.Setenv("STATUS", "1")
	if run("--php-version", "8.4") == nil {
		t.Fatal("expected build failure")
	}
	check(file, "FROM php:8.4.1-fpm"+custom)
	t.Setenv("STATUS", "0")
	if err := run("--php-version", "8.5"); err != nil {
		t.Fatal(err)
	}
	if err := run(); err != nil {
		t.Fatal(err)
	}
	check(file, "FROM php:8.5-fpm"+custom)
	const build = "-f docker-compose.yml build --pull php\n"
	const up = "-f docker-compose.yml up -d --no-deps --no-build --force-recreate php\n"
	if err := os.WriteFile(file, []byte("FROM php:8.4-fpm"+custom), 0644); err != nil {
		t.Fatal(err)
	}
	if err := run(); err != nil {
		t.Fatal(err)
	}
	check(file, "FROM php:8.4-fpm"+custom)
	check(filepath.Join(dir, "calls"), build+build+up+build+up+build+up)
	got, err := GetByName(d.Domain)
	if err != nil || got.PHPVersion != "8.4" || got.ID != 12 {
		t.Fatalf("record %+v, err %v", got, err)
	}
}
