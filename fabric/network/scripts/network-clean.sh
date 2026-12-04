#!/usr/bin/env bash
set -euo pipefail
NETWORK_DIR="$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")/.." && pwd)"
echo "ATENÇÃO: isto apaga os ledgers locais e as identidades criptográficas geradas."
read -r -p "Digite APAGAR para continuar: " confirm
[[ "$confirm" == "APAGAR" ]] || exit 1
docker compose -f "$NETWORK_DIR/docker-compose.yaml" down -v
rm -rf "$NETWORK_DIR/organizations" "$NETWORK_DIR/channel-artifacts"/*.block "$NETWORK_DIR/channel-artifacts"/*.tar.gz
echo "Dados locais removidos. A próxima inicialização gerará novas identidades e um canal vazio."
