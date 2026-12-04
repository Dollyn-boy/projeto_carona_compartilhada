#!/usr/bin/env bash
set -euo pipefail
SCRIPT_DIR="$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")" && pwd)"
NETWORK_DIR="$(cd -- "$SCRIPT_DIR/.." && pwd)"
PROJECT_DIR="$(cd -- "$NETWORK_DIR/../.." && pwd)"
CHANNEL_ID="${VAIJUNTO_FABRIC_CHANNEL:-vaijunto}"
CHAINCODE_NAME="${VAIJUNTO_FABRIC_CHAINCODE:-vaijunto-ledger}"
VERSION="${CHAINCODE_VERSION:-1.0}"
LABEL="${CHAINCODE_NAME}_${VERSION}"
OUT="$NETWORK_DIR/channel-artifacts"
mkdir -p "$OUT"
command -v docker >/dev/null 2>&1 || { echo "Docker é necessário." >&2; exit 1; }
docker run --rm \
  -v "$PROJECT_DIR:/workspace:ro" \
  -v "$OUT:/artifacts" \
  hyperledger/fabric-tools:2.5.16 \
  peer lifecycle chaincode package "/artifacts/${CHAINCODE_NAME}.tar.gz" \
    --path /workspace/fabric/chaincode/vaijunto-ledger/chaincode-go \
    --lang golang --label "$LABEL"
echo "Pacote criado: $OUT/${CHAINCODE_NAME}.tar.gz"
echo "Copie esse mesmo arquivo para company-data/empresa-{a,b,c}/channel-artifacts/ antes de instalar."
