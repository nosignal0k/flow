#!/usr/bin/env bash
# =============================================================================
# flow Track B Cold Migration Packager (Same-Architecture Full Directory Move)
#
# Strictly stops the Docker Compose stack FIRST so PostgreSQL flushes all dirty
# pages cleanly before archiving docker-compose.yml, .env, and ./data/postgres.
# NEVER copies a live PostgreSQL data directory.
#
# Usage:
#   ./scripts/pack-deploy.sh [output-directory]
# =============================================================================
set -euo pipefail

CALLER_PWD="$(pwd)"
SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
DEPLOY_DIR="$(cd "${SCRIPT_DIR}/.." && pwd)"
if [[ -n "${1:-}" ]]; then
  if [[ "$1" = /* ]]; then
    OUT_DIR="$1"
  else
    OUT_DIR="${CALLER_PWD}/$1"
  fi
else
  OUT_DIR="${DEPLOY_DIR}"
fi

if ! command -v docker >/dev/null 2>&1; then
  echo "ERROR: docker CLI not found in PATH." >&2
  exit 1
fi

if ! docker compose version >/dev/null 2>&1; then
  echo "ERROR: 'docker compose' plugin is required." >&2
  exit 1
fi

cd "${DEPLOY_DIR}"

if [[ ! -f "docker-compose.yml" ]]; then
  echo "ERROR: docker-compose.yml not found in ${DEPLOY_DIR}." >&2
  exit 1
fi

if [[ ! -f ".env" ]]; then
  echo "ERROR: .env not found in ${DEPLOY_DIR}. Create it from .env.example first." >&2
  exit 1
fi

if [[ ! -d "data/postgres" ]]; then
  echo "ERROR: ./data/postgres directory not found in ${DEPLOY_DIR}." >&2
  exit 1
fi

mkdir -p "${OUT_DIR}"

echo "[1/4] Stopping flow & PostgreSQL cleanly via 'docker compose down'..."
docker compose down

echo "[2/4] Verifying all containers are stopped and PostgreSQL has shut down cleanly..."
RUNNING="$(docker compose ps --status running -q)"
if [[ -n "${RUNNING}" ]]; then
  echo "ERROR: Refusing to archive — Compose containers are still running:" >&2
  echo "${RUNNING}" >&2
  exit 1
fi

if [[ -f "data/postgres/postmaster.pid" ]]; then
  echo "ERROR: Refusing to archive — data/postgres/postmaster.pid still exists (PostgreSQL may still be running or did not shut down cleanly)." >&2
  exit 1
fi

TIMESTAMP="$(date -u +%Y%m%d-%H%M%S)"
ARCHIVE_NAME="flow-deploy-${TIMESTAMP}.tar.gz"
ARCHIVE_PATH="${OUT_DIR%/}/${ARCHIVE_NAME}"
SHA_PATH="${ARCHIVE_PATH}.sha256"

ITEMS=(docker-compose.yml .env data/postgres)
if [[ -d "scripts" ]]; then
  ITEMS+=(scripts)
fi

echo "[3/4] Creating cold migration archive: ${ARCHIVE_PATH}"
umask 077
tar -czf "${ARCHIVE_PATH}" "${ITEMS[@]}"
chmod 600 "${ARCHIVE_PATH}"

echo "[4/4] Generating SHA-256 checksum: ${SHA_PATH}"
if command -v sha256sum >/dev/null 2>&1; then
  (cd "$(dirname "${ARCHIVE_PATH}")" && sha256sum "$(basename "${ARCHIVE_PATH}")") > "${SHA_PATH}"
elif command -v shasum >/dev/null 2>&1; then
  (cd "$(dirname "${ARCHIVE_PATH}")" && shasum -a 256 "$(basename "${ARCHIVE_PATH}")") > "${SHA_PATH}"
else
  echo "ERROR: neither sha256sum nor shasum found to compute archive checksum." >&2
  exit 1
fi
chmod 600 "${SHA_PATH}"

cat <<EOF

Cold migration bundle created successfully:
  Archive : ${ARCHIVE_PATH}
  Checksum: ${SHA_PATH}

WARNING: This archive contains .env and the full PostgreSQL data directory.
Store and transfer it over an encrypted channel (e.g. scp/rsync over SSH).

To restore on a new server (same CPU architecture x86_64/arm64, postgres:16-alpine):
  1. Verify checksum : sha256sum -c ${ARCHIVE_NAME}.sha256
  2. Extract archive : mkdir -p flow-deploy && tar -xzf ${ARCHIVE_NAME} -C flow-deploy
  3. Start services  : cd flow-deploy && docker compose up -d

Note: Services on THIS host remain stopped. Run 'docker compose up -d' if you
want to bring this host back online.
EOF
