# domain-manager

**Domain Manager** is a lightweight CLI tool written in Go to help you self-host multiple PHP-based websites — especially WordPress or Laravel — using per-domain `php-fpm` containers, backed by Docker or Podman. It's designed for a simplified setup where nginx and MySQL run directly on the host, and each site gets its own isolated PHP runtime. The tool automates all scaffolding: directory layout, container config, MySQL database creation, and nginx integration. Ideal for developers who want to self-host multiple sites with minimal overhead, full control, and no panel bloat.

---

## Why Use domain-manager Instead of cPanel?

Traditional hosting panels are heavy, opinionated, and often come with licensing costs, background services, and bundled features you may never use. `domain-manager` is built for developers and sysadmins who want:

* 🧱 **Full control** — No hidden automation or black-box behavior
* 🐧 **Linux-native** — Works seamlessly with your system's users, files, and firewalls
* 🐳 **Container-based isolation** — Each site runs its own PHP-FPM container for clean separation
* 🔍 **Transparent configuration** — Every file (nginx, Docker, MySQL) is visible and editable
* 📦 **DevOps-friendly** — Easily integrates with GitOps, systemd, and shell automation

`domain-manager` is ideal for minimal, scalable, modern PHP hosting — no control panel bloat required.

---

## ✨ Features

- 🔧 Per-domain `php-fpm` container generation (Docker/Podman)
- 📂 Mount WordPress files from `/data/websites/{domain}`
- 💾 Per-domain backup command that creates a `.tar.bz2` archive
- 🐧 Creates isolated Unix system user per domain
- 🐬 MySQL database provisioning with namespaced DBs (e.g. `example_com_main`)
- 🔑 Auto-generated secure MySQL passwords (displayed once)
- 🔌 nginx configuration with FastCGI routing
- ⚙️ Configurable via `config.yaml` (powered by `spf13/viper`)
- 📋 Domain and DB state tracking with `storm` (BoltDB wrapper)
- 🧪 Lifecycle commands: `add`, `list`, `info`, `delete`
- 🚀 Supports `--runtime`, `--force`, `--no-up`, `--no-reload` flags

---

## 🛠 Requirements

- Go 1.20+
- Podman or Docker
- nginx installed and running on the host
- MySQL server running on the host
- Directory structure: `/data/websites/{domain}`

---

## 🐬 Installing MySQL (Percona Server 8.4 LTS)
To keep your setup lean, Domain Manager assumes that **MySQL is running on the host**, not in a container. For maximum compatibility and long-term support, we recommend using Percona Server for [MySQL 8.4 LTS](https://www.percona.com/software/mysql-database/percona-server-for-mysql), a drop-in replacement for MySQL with extended support and observability features.

Here's how to install it on RHEL-based systems (e.g. AlmaLinux, Rocky Linux):

```
dnf install https://repo.percona.com/yum/percona-release-latest.noarch.rpm
percona-release enable pdps-84-lts
dnf install percona-server-server percona-server-client

# Disable telemetry
systemctl stop percona-telemetry-agent
systemctl mask percona-telemetry-agent

systemctl enable --now mysqld
```

Make sure that you 

```
CREATE USER 'root'@'127.0.0.1' IDENTIFIED BY ')AS8SDA(sgd89a98';
GRANT ALL PRIVILEGES ON *.* TO 'root'@'127.0.0.1' WITH GRANT OPTION;
FLUSH PRIVILEGES;
```

---

## Allowing users to SFTP files
Add the SFTP config from `system-config/sshd_config` to `/etc/sshd_config` to ensure that users are jailed to `jailhomes`.

Either give users access to SFTP with a password using `passwd <user>` (not recommended) or set them up with an SSH key.

---

## 📦 Install

```bash
git clone https://github.com/timgws/domain-manager.git
cd domain-manager
go build -o domain-manager .
```

## 🚀 Usage
```sh
# List all of the domains that we are managing
./domain-manager list

# Add, find info, and delete domains
./domain-manager add example.com
./domain-manager info example.com
./domain-manager delete example.com

# Manage MySQL databases
./domain-manager mysql create example.com example_db_name
./domain-manager mysql list example.com --stats

# SSL
./domain-manager enable-ssl example.com --cloudflare
```

## Restore a missing domain

For an existing site missing from `list`, add just its primary domain record to the configured domain-manager database.

```sh
./domain-manager toolbox add-domain example.com
./domain-manager list
```

**Check the existing PHP port first.** Domain-manager calculates the host port as 9000 plus the domain ID. If the site's Compose file maps `9012:9000`, use the following command instead to preserve that mapping.

```sh
./domain-manager toolbox add-domain example.com --id 12
```

Without `--id`, the command uses one above the highest current domain ID, starting at 1. It refuses existing domains, aliases and occupied IDs. It records the generated username, configured default PHP version and current time. It leaves site files, Docker builds, containers, Unix users, nginx and MySQL untouched.

## Backups

The `backup` command creates a `.tar.bz2` archive containing:

- `site/` — the website root for the domain
- `databases/` — SQL dumps for all MySQL databases associated with the domain
- `metadata.txt` — basic domain backup metadata

Example:

```bash
./domain-manager backup example.com --output-dir /backups
```

### Flags
* `--runtime docker|podman` — override container runtime
* `--force` — recreate existing container (runs down before up)
* `--no-up` — skip container startup
* `--no-reload` — skip nginx reload

## Troubleshooting
### Setting up servers for reboots
```
# Check if podman has set the restart policy away from 'no'.
podman inspect php-example-org --format '{{.HostConfig.RestartPolicy.Name}}'

# Change the restart policy to unless-stopped.
podman update --restart=unless-stopped php-example-org

# Make sure that rootful Podman is set up to enable automatic startup on boot
systemctl enable podman-restart.service

# Audit all container restart policies
podman ps -aq | xargs -r podman inspect --format \
       '{{.Name}} {{.State.Status}} {{.HostConfig.RestartPolicy.Name}}' \
       | column -t

# Set all containers to always restart
podman ps -q --filter 'name=^php-' | \
    xargs -r -n1 podman update \
    --restart=unless-stopped
```

### Rebuild or upgrade PHP for one site

Use the existing files in the managed site's Docker directory. Pick one command.

```sh
# Rebuild with the PHP tag already in php-fpm.Dockerfile
./domain-manager toolbox rebuild-php example.org

# Switch to PHP 8.5 and rebuild
./domain-manager toolbox rebuild-php example.org --php-version 8.5

# Verify the running version with Podman.
podman exec php-example-org php -v
```

## 🧱 Stack
* `nginx` serves static files and proxies `.php` requests to host-mapped container ports
* `PHP-FPM` runs per-site in containers
* MySQL is shared across all sites

## 📁 Directory Structure
```
/opt/domain-manager/docker/example.com/
  ├── Dockerfile (from template)
  └── docker-compose.yaml

/etc/nginx/conf.d/example-com.conf

/data/websites/example.com/
```

## 📚 License

MIT License — use it, modify it, fork it.
