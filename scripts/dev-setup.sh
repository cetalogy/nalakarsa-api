#!/bin/sh
set -eu

cd "$(dirname "$0")/.."
env_file=.env.microservices.local
secrets_dir=deploy/.dev-secrets

ensure_service_tokens() {
    for setting in IDENTITY_TO_COMMUNITY_TOKEN IDENTITY_TO_TIMELINE_TOKEN COMMUNITY_TO_IDENTITY_TOKEN \
        COMMUNITY_TO_TIMELINE_TOKEN TIMELINE_TO_COMMUNITY_TOKEN; do
        if ! grep -q "^$setting=" "$1"; then
            value=$(openssl rand -hex 32)
            printf '%s=%s\n' "$setting" "$value" >> "$1"
        fi
    done
}

if [ -e "$env_file" ] || [ -e "$secrets_dir" ]; then
    if [ -f "$env_file" ] && [ -f "$secrets_dir/identity-private.pem" ] && \
        [ -f "$secrets_dir/identity-public.pem" ] && [ -f "$secrets_dir/mailpit-cert.pem" ] && \
        [ -f "$secrets_dir/mailpit-key.pem" ]; then
        ensure_service_tokens "$env_file"
        printf 'Development credentials are ready in %s and %s.\n' "$env_file" "$secrets_dir"
        exit 0
    fi
    printf 'Development credentials are incomplete. Check %s and %s before regenerating.\n' "$env_file" "$secrets_dir" >&2
    exit 1
fi

umask 077
staging_dir=$(mktemp -d deploy/.dev-secrets.XXXXXX)
trap 'rm -rf "$staging_dir"' EXIT

openssl genpkey -algorithm Ed25519 -out "$staging_dir/identity-private.pem"
openssl pkey -in "$staging_dir/identity-private.pem" -pubout -out "$staging_dir/identity-public.pem"
openssl req -x509 -newkey ed25519 -nodes -days 3650 \
    -subj '/CN=mailpit' -addext 'subjectAltName=DNS:mailpit' \
    -keyout "$staging_dir/mailpit-key.pem" -out "$staging_dir/mailpit-cert.pem"

for setting in POSTGRES_PASSWORD IDENTITY_DB_PASSWORD COMMUNITY_DB_PASSWORD TIMELINE_DB_PASSWORD \
    IDENTITY_MIGRATION_PASSWORD COMMUNITY_MIGRATION_PASSWORD TIMELINE_MIGRATION_PASSWORD \
    JWT_REFRESH_SECRET MAILPIT_SMTP_PASSWORD; do
    value=$(openssl rand -hex 32)
    printf '%s=%s\n' "$setting" "$value" >> "$staging_dir/env"
done
ensure_service_tokens "$staging_dir/env"

# Bind mounts expose only the listed files. The parent directory limits host access.
chmod 444 "$staging_dir/identity-private.pem" "$staging_dir/identity-public.pem" "$staging_dir/mailpit-cert.pem"
mv "$staging_dir/env" "$env_file"
mv "$staging_dir" "$secrets_dir"
printf 'Created %s and %s.\n' "$env_file" "$secrets_dir"
printf 'Start with: docker compose --env-file %s up --build -d --wait\n' "$env_file"
