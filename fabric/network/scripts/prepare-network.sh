#!/usr/bin/env bash
set -euo pipefail
SCRIPT_DIR="$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")" && pwd)"
NETWORK_DIR="$(cd -- "$SCRIPT_DIR/.." && pwd)"
FABRIC_BIN="${FABRIC_BIN:-$HOME/fabric-dev/bin}"
CHANNEL_ID="${VAIJUNTO_FABRIC_CHANNEL:-vaijunto}"
for cmd in cryptogen configtxgen; do
  if ! command -v "$cmd" >/dev/null 2>&1; then
    [[ -x "$FABRIC_BIN/$cmd" ]] || { echo "Comando ausente: $cmd (instale os binários Fabric 2.5.16)." >&2; exit 1; }
    export PATH="$FABRIC_BIN:$PATH"
  fi
done
cd "$NETWORK_DIR"
if [[ ! -d organizations/peerOrganizations || ! -d organizations/ordererOrganizations ]]; then
  mkdir -p organizations
  cryptogen generate --config=crypto-config.yaml --output=organizations
else
  echo "Identidades já existem; não serão regeneradas."
fi
mkdir -p organizations/ordererTLSRoots channel-artifacts
for org in a b c; do
  domain="orderer-${org}.vaijunto.local"
  node="orderer-${org}.${domain}"
  cert="organizations/ordererOrganizations/${domain}/orderers/${node}/tls/ca.crt"
  [[ -f "$cert" ]] || { echo "Certificado ausente: $cert" >&2; exit 1; }
  cp "$cert" "organizations/ordererTLSRoots/orderer-${org}-ca.crt"
done
if [[ ! -f "channel-artifacts/${CHANNEL_ID}.block" ]]; then
  FABRIC_CFG_PATH="$NETWORK_DIR" configtxgen -profile VaiJuntoChannel -channelID "$CHANNEL_ID" -outputBlock "channel-artifacts/${CHANNEL_ID}.block"
fi
echo "Identidades e bloco do canal preparados em $NETWORK_DIR."
echo "Próximo passo: scripts/export-company-bundles.sh"
