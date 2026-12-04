#!/usr/bin/env bash
set -euo pipefail
SCRIPT_DIR="$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")" && pwd)"
NETWORK_DIR="$(cd -- "$SCRIPT_DIR/.." && pwd)"
ENV_FILE="${ENV_FILE:-$NETWORK_DIR/.env.company}"
[[ -f "$ENV_FILE" ]] || { echo "Crie .env.company antes." >&2; exit 1; }
set -a; # shellcheck disable=SC1090
source "$ENV_FILE"; set +a
: "${COMPANY_CODE:?}" "${PEER_DOMAIN:?}" "${ORDERER_DOMAIN:?}" "${ORDERER_NODE:?}" "${PEER_MSP_ID:?}"
CHANNEL_ID="${VAIJUNTO_FABRIC_CHANNEL:-vaijunto}"
CHAINCODE_NAME="${VAIJUNTO_FABRIC_CHAINCODE:-vaijunto-ledger}"
VERSION="${CHAINCODE_VERSION:-1.0}"
SEQUENCE="${CHAINCODE_SEQUENCE:-1}"
LABEL="${CHAINCODE_NAME}_${VERSION}"
DATA="$NETWORK_DIR/company-data/$COMPANY_CODE"
PACKAGE="$DATA/channel-artifacts/${CHAINCODE_NAME}.tar.gz"
[[ -f "$PACKAGE" ]] || { echo "Copie o pacote comum para $PACKAGE (execute package-chaincode.sh em uma máquina)." >&2; exit 1; }
ORDERER_TARGET="${ORDERER_TARGET:-orderer-a.vaijunto.local}"
ORDERER_LETTER="${ORDERER_TARGET#orderer-}"; ORDERER_LETTER="${ORDERER_LETTER%%.*}"
ORDERER_CA="$DATA/orderer-tls-roots/orderer-${ORDERER_LETTER}-ca.crt"
[[ -f "$ORDERER_CA" ]] || { echo "CA do orderer $ORDERER_TARGET não encontrada." >&2; exit 1; }
POLICY="OutOf(2, 'OrgAMSP.peer', 'OrgBMSP.peer', 'OrgCMSP.peer')"

docker run --rm --network vaijunto-consortium \
  --add-host "orderer-a.vaijunto.local:${EMPRESA_A_IP}" \
  --add-host "orderer-b.vaijunto.local:${EMPRESA_B_IP}" \
  --add-host "orderer-c.vaijunto.local:${EMPRESA_C_IP}" \
  --add-host "peer0.org-a.vaijunto.local:${EMPRESA_A_IP}" \
  --add-host "peer0.org-b.vaijunto.local:${EMPRESA_B_IP}" \
  --add-host "peer0.org-c.vaijunto.local:${EMPRESA_C_IP}" \
  -v "$DATA:/company:ro" \
  -e PEER_DOMAIN="$PEER_DOMAIN" -e PEER_MSP_ID="$PEER_MSP_ID" \
  -e ORDERER_TARGET="$ORDERER_TARGET" -e ORDERER_CA_FILE="/company/orderer-tls-roots/orderer-${ORDERER_LETTER}-ca.crt" -e CHANNEL_ID="$CHANNEL_ID" \
  -e CHAINCODE_NAME="$CHAINCODE_NAME" -e VERSION="$VERSION" -e SEQUENCE="$SEQUENCE" \
  -e POLICY="$POLICY" -e LABEL="$LABEL" \
  hyperledger/fabric-tools:2.5.16 bash -lc '
    set -euo pipefail
    P=/company/peerOrganizations/$PEER_DOMAIN
    O=/company/orderer-tls-roots
    export CORE_PEER_LOCALMSPID="$PEER_MSP_ID"
    export CORE_PEER_ADDRESS="peer0.$PEER_DOMAIN:7051"
    export CORE_PEER_TLS_ENABLED=true
    export CORE_PEER_TLS_ROOTCERT_FILE="$P/peers/peer0.$PEER_DOMAIN/tls/ca.crt"
    export CORE_PEER_TLS_SERVERHOSTOVERRIDE="peer0.$PEER_DOMAIN"
    export CORE_PEER_MSPCONFIGPATH="$P/users/Admin@$PEER_DOMAIN/msp"
    PACKAGE_ID="$(peer lifecycle chaincode calculatepackageid "/company/channel-artifacts/$CHAINCODE_NAME.tar.gz")"
    echo "Package ID: $PACKAGE_ID"
    if ! peer lifecycle chaincode install "/company/channel-artifacts/$CHAINCODE_NAME.tar.gz"; then
      echo "A instalação falhou ou o pacote já existe; verificando o ID instalado."
    fi
    INSTALLED="$(peer lifecycle chaincode queryinstalled --output json)"
    if ! printf "%s" "$INSTALLED" | grep -Fq "$PACKAGE_ID"; then
      echo "Package ID $PACKAGE_ID não aparece em queryinstalled; aprovação cancelada." >&2
      printf "%s\n" "$INSTALLED" >&2
      exit 1
    fi
    peer lifecycle chaincode approveformyorg \
      -o "$ORDERER_TARGET:7050" --ordererTLSHostnameOverride "$ORDERER_TARGET" \
      --channelID "$CHANNEL_ID" --name "$CHAINCODE_NAME" \
      --version "$VERSION" --package-id "$PACKAGE_ID" --sequence "$SEQUENCE" \
      --signature-policy "$POLICY" --tls --cafile "$ORDERER_CA_FILE"
  '
