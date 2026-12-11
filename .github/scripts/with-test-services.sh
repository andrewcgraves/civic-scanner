#!/usr/bin/env bash
set -euo pipefail

if [ "$#" -eq 0 ]; then
  echo "usage: $0 <command> [args...]" >&2
  exit 2
fi

cd "$(dirname "$0")/../.."

COMPOSE_PROJECT_NAME="civic-ci-$(printf '%s' "$PWD" | shasum | cut -c1-12)"
export COMPOSE_PROJECT_NAME
trap 'docker compose down --volumes --remove-orphans >/dev/null 2>&1 || true' EXIT

POSTGRES_PORT=0 OBJECTSTORE_PORT=0 docker compose up -d --wait postgres objectstore

host_port() {
  docker compose port "$1" "$2" | awk -F: '{print $NF}'
}
POSTGRES_PORT="$(host_port postgres 5432)"
OBJECTSTORE_PORT="$(host_port objectstore 9090)"
export POSTGRES_PORT OBJECTSTORE_PORT
export DATABASE_URL="postgres://civic:civic@localhost:${POSTGRES_PORT}/civic?sslmode=disable"
export STORAGE_ENDPOINT="http://localhost:${OBJECTSTORE_PORT}"
echo "==> $COMPOSE_PROJECT_NAME: Postgres on localhost:$POSTGRES_PORT, object store on localhost:$OBJECTSTORE_PORT"

"$@"
