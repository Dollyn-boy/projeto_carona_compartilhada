#!/usr/bin/env bash
set -euo pipefail
NETWORK_DIR="$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")/.." && pwd)"
docker compose -f "$NETWORK_DIR/docker-compose.yaml" down
# Os volumes são preservados para que um simples desligamento não apague o ledger.
echo "Contêineres parados. Os volumes dos peers/orderers foram preservados."
