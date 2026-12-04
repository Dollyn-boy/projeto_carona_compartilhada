#!/usr/bin/env bash
set -euo pipefail
SCRIPT_DIR="$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")" && pwd)"
NETWORK_DIR="$(cd -- "$SCRIPT_DIR/.." && pwd)"
ENV_FILE="${ENV_FILE:-$NETWORK_DIR/.env.company}"
[[ -f "$ENV_FILE" ]] || { echo "Arquivo ausente: $ENV_FILE" >&2; exit 1; }
docker compose --env-file "$ENV_FILE" -f "$NETWORK_DIR/docker-compose-company.yaml" down
echo "Containers parados. Volumes persistentes foram preservados."
