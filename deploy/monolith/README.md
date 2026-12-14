# Nalakarsa API

Pushes and PRs to `stagging` and `main` run Go vet, tests, a Docker build and an isolated PostgreSQL API test. The test marks only its disposable fixture verified. It does not send real mail or test the SMTP provider.

Nest polls the public repository over HTTPS every five minutes. Only a successful push run of monolith.yml for the current branch tip qualifies. Protect both branches and require review of workflow and Dockerfile changes. The host rebuilds the tested source revision. Host scripts are installed separately and require a reviewed reinstall when changed.

## First installation on a dedicated host

Use Linux amd64 with Docker Compose v2, git, curl, Python 3, flock and systemd. Attach PostgreSQL 15 to the external Docker network `nalakarsa-db`. Provision an empty database with a dedicated owner and permission to install uuid-ossp and pg_trgm. Keep backups outside the container. Never use a microservice database or the developer compose defaults.

Create /opt/nalakarsa/monolith as root with mode 0700 and service.env with mode 0600. Configure DB_HOST (PostgreSQL container DNS), DB_PORT, DB_USER, DB_PASSWORD, DB_NAME, DB_SSLMODE, ENV, GIN_MODE=release, independent random JWT_SECRET and JWT_REFRESH_SECRET, FRONTEND_URL, CORS_ALLOWED_ORIGINS and SMTP or Brevo. Configure storage and chat credentials if enabled. Use separate secrets for each host. Keep PORT=8080 and DB_AUTO_MIGRATE=false. For production configure HTTPS and proxy /api/v1/ to 127.0.0.1:18081 without rewriting the path.

From an audited checkout run as root with BRANCH set to stagging for Nest or main for the future production VPS. Set SHA to the full approved commit on that branch.

```sh
bash deploy/monolith/install.sh "$BRANCH"
cd /opt/nalakarsa/monolith
bash release.sh bootstrap "$SHA"
bash release.sh pull "$SHA"
curl -fsS http://127.0.0.1:18081/healthz
```

Bootstrap is for a new empty public schema only. Back up and apply reviewed, backward-compatible migrations separately before subsequent deploys. Normal starts skip legacy schema changes and seeds. On staging only, after verification, run `systemctl enable --now nalakarsa-monolith.timer`. Production always requires an explicit SHA via `bash release.sh pull "$SHA"`. Do not enable the timer there.

## Operations

Check `journalctl -u nalakarsa-monolith.service -n 30` and `cat /opt/nalakarsa/monolith/current`. A failed readiness or public discussion check restores the previous healthy image when available. For manual rollback stop the staging timer first, then run `bash release.sh rollback "$PREVIOUS_SHA"` from the install directory. Use a local image listed in healthy. Restore the desired branch tip before restarting the timer. Image rollback does not revert schema or user data.

Staging runs on 18081. The older microservice gateway uses 18080 and has separate data. For local Vite use an SSH forward from 127.0.0.1:28081 to 127.0.0.1:18081 and NEST_GATEWAY_ORIGIN=http://127.0.0.1:28081 in the frontend .env.nest.local. Sign in again after switching.
