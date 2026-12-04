#!/usr/bin/env bash
set -euo pipefail

NETWORK_DIR="$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")/.." && pwd)"
PROJECT_DIR="$(cd -- "$NETWORK_DIR/../.." && pwd)"
FABRIC_BIN="${FABRIC_BIN:-$HOME/fabric-dev/bin}"
CHANNEL_ID="${VAIJUNTO_FABRIC_CHANNEL:-vaijunto}"
CHAINCODE_NAME="${VAIJUNTO_FABRIC_CHAINCODE:-vaijunto-ledger}"
CHAINCODE_VERSION="${CHAINCODE_VERSION:-1.0}"
CHAINCODE_SEQUENCE="${CHAINCODE_SEQUENCE:-1}"
PACKAGE_LABEL="${CHAINCODE_NAME}_${CHAINCODE_VERSION}"
POLICY="OutOf(2, 'OrgAMSP.peer', 'OrgBMSP.peer', 'OrgCMSP.peer')"
PACKAGE_FILE="${NETWORK_DIR}/channel-artifacts/${CHAINCODE_NAME}.tar.gz"
ORDERER_CA="${NETWORK_DIR}/organizations/ordererOrganizations/orderer-a.vaijunto.local/orderers/orderer-a.orderer-a.vaijunto.local/tls/ca.crt"

export PATH="$FABRIC_BIN:$PATH"
for cmd in peer; do command -v "$cmd" >/dev/null 2>&1 || { echo "Instale os binários Fabric 2.5.16 (peer)." >&2; exit 1; }; done
[[ -d "$NETWORK_DIR/organizations" ]] || { echo "Rode scripts/network-up.sh antes." >&2; exit 1; }

peer_env() {
  local letter="$1" hostport="$2"
  local upper="${letter^^}" org="org-${letter}.vaijunto.local" peer="peer0.org-${letter}.vaijunto.local"
  export CORE_PEER_LOCALMSPID="Org${upper}MSP"
  export CORE_PEER_ADDRESS="localhost:${hostport}"
  export CORE_PEER_TLS_ENABLED=true
  export CORE_PEER_TLS_ROOTCERT_FILE="${NETWORK_DIR}/organizations/peerOrganizations/${org}/peers/${peer}/tls/ca.crt"
  export CORE_PEER_MSPCONFIGPATH="${NETWORK_DIR}/organizations/peerOrganizations/${org}/users/Admin@${org}/msp"
}

mkdir -p "${NETWORK_DIR}/channel-artifacts"
peer_env a 7051
peer lifecycle chaincode package "$PACKAGE_FILE" --path "${PROJECT_DIR}/fabric/chaincode/vaijunto-ledger/chaincode-go" --lang golang --label "$PACKAGE_LABEL"

for spec in "a:7051" "b:8051" "c:9051"; do
  letter="${spec%%:*}"; hostport="${spec##*:}"
  peer_env "$letter" "$hostport"
  echo "Instalando chaincode no peer da Org${letter^^}..."
  peer lifecycle chaincode install "$PACKAGE_FILE"
done

peer_env a 7051
installed="$(peer lifecycle chaincode queryinstalled)"
PACKAGE_ID="$(printf '%s\n' "$installed" | sed -n "s/^Package ID: \([^,]*\), Label: ${PACKAGE_LABEL}$/\1/p" | head -n1)"
if [[ -z "$PACKAGE_ID" ]]; then
  echo "Não foi possível obter Package ID. Saída do queryinstalled:" >&2
  printf '%s\n' "$installed" >&2
  exit 1
fi

authorize_org() {
  local letter="$1" hostport="$2"
  peer_env "$letter" "$hostport"
  echo "Aprovando definição na Org${letter^^}..."
  peer lifecycle chaincode approveformyorg \
    -o localhost:7050 --ordererTLSHostnameOverride orderer-a.vaijunto.local \
    --channelID "$CHANNEL_ID" --name "$CHAINCODE_NAME" \
    --version "$CHAINCODE_VERSION" --package-id "$PACKAGE_ID" \
    --sequence "$CHAINCODE_SEQUENCE" --signature-policy "$POLICY" \
    --tls --cafile "$ORDERER_CA"
}

authorize_org a 7051
authorize_org b 8051
authorize_org c 9051

peer_env a 7051
echo "Verificando aprovações..."
peer lifecycle chaincode checkcommitreadiness \
  --channelID "$CHANNEL_ID" --name "$CHAINCODE_NAME" \
  --version "$CHAINCODE_VERSION" --sequence "$CHAINCODE_SEQUENCE" \
  --signature-policy "$POLICY" --output json

echo "Efetuando commit da definição com endosso 2 de 3 organizações..."
peer lifecycle chaincode commit \
  -o localhost:7050 --ordererTLSHostnameOverride orderer-a.vaijunto.local \
  --channelID "$CHANNEL_ID" --name "$CHAINCODE_NAME" \
  --version "$CHAINCODE_VERSION" --sequence "$CHAINCODE_SEQUENCE" \
  --signature-policy "$POLICY" \
  --peerAddresses localhost:7051 --tlsRootCertFiles "${NETWORK_DIR}/organizations/peerOrganizations/org-a.vaijunto.local/peers/peer0.org-a.vaijunto.local/tls/ca.crt" \
  --peerAddresses localhost:8051 --tlsRootCertFiles "${NETWORK_DIR}/organizations/peerOrganizations/org-b.vaijunto.local/peers/peer0.org-b.vaijunto.local/tls/ca.crt" \
  --peerAddresses localhost:9051 --tlsRootCertFiles "${NETWORK_DIR}/organizations/peerOrganizations/org-c.vaijunto.local/peers/peer0.org-c.vaijunto.local/tls/ca.crt" \
  --tls --cafile "$ORDERER_CA"

peer lifecycle chaincode querycommitted --channelID "$CHANNEL_ID" --name "$CHAINCODE_NAME"
echo "Chaincode ${CHAINCODE_NAME} implantado no canal ${CHANNEL_ID}."
