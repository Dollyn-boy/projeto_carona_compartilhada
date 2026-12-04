#!/usr/bin/env bash
set -euo pipefail
SCRIPT_DIR="$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")" && pwd)"
NETWORK_DIR="$(cd -- "$SCRIPT_DIR/.." && pwd)"
ENV_FILE="${ENV_FILE:-$NETWORK_DIR/.env.company}"
[[ -f "$ENV_FILE" ]] || { echo "Crie $ENV_FILE a partir de .env.company.example." >&2; exit 1; }
set -a; # shellcheck disable=SC1090
source "$ENV_FILE"
set +a
: "${COMPANY_CODE:?}" "${COMPANY_LETTER:?}" "${PEER_DOMAIN:?}" "${ORDERER_DOMAIN:?}" "${ORDERER_NODE:?}"
DATA="$NETWORK_DIR/company-data/$COMPANY_CODE"
CHANNEL_ID="${VAIJUNTO_FABRIC_CHANNEL:-vaijunto}"
BLOCK="$DATA/channel-artifacts/$CHANNEL_ID.block"
[[ -f "$BLOCK" ]] || { echo "Bloco do canal ausente: $BLOCK. Copie o bundle correto." >&2; exit 1; }
: "${EMPRESA_A_IP:?Defina EMPRESA_A_IP}" "${EMPRESA_B_IP:?Defina EMPRESA_B_IP}" "${EMPRESA_C_IP:?Defina EMPRESA_C_IP}"
cd "$NETWORK_DIR"
docker network inspect vaijunto-consortium >/dev/null 2>&1 || docker network create vaijunto-consortium >/dev/null
docker compose --env-file "$ENV_FILE" -f docker-compose-company.yaml config >/dev/null
docker compose --env-file "$ENV_FILE" -f docker-compose-company.yaml up -d orderer peer ledger-guard servidor

# A etapa de ingresso usa uma imagem oficial com os utilitários administrativos.
# O contêiner recebe somente as credenciais necessárias à empresa local.
docker run --rm --network vaijunto-consortium \
  --add-host "orderer-a.vaijunto.local:${EMPRESA_A_IP}" \
  --add-host "orderer-b.vaijunto.local:${EMPRESA_B_IP}" \
  --add-host "orderer-c.vaijunto.local:${EMPRESA_C_IP}" \
  --add-host "peer0.org-a.vaijunto.local:${EMPRESA_A_IP}" \
  --add-host "peer0.org-b.vaijunto.local:${EMPRESA_B_IP}" \
  --add-host "peer0.org-c.vaijunto.local:${EMPRESA_C_IP}" \
  -v "$DATA:/company:ro" \
  -e PEER_DOMAIN="$PEER_DOMAIN" -e ORDERER_DOMAIN="$ORDERER_DOMAIN" -e ORDERER_NODE="$ORDERER_NODE" \
  -e PEER_MSP_ID="$PEER_MSP_ID" -e CHANNEL_ID="$CHANNEL_ID" \
  hyperledger/fabric-tools:2.5.16 bash -lc '
    set -euo pipefail
    O=/company/ordererOrganizations/$ORDERER_DOMAIN/orderers/$ORDERER_NODE/tls
    P=/company/peerOrganizations/$PEER_DOMAIN
    if ! osnadmin channel list -o "$ORDERER_DOMAIN:9443" --ca-file "$O/ca.crt" --client-cert "$O/server.crt" --client-key "$O/server.key" 2>/dev/null | grep -q "$CHANNEL_ID"; then
      echo "Ingressando orderer local no canal $CHANNEL_ID..."
      osnadmin channel join --channelID "$CHANNEL_ID" --config-block "/company/channel-artifacts/$CHANNEL_ID.block" -o "$ORDERER_DOMAIN:9443" --ca-file "$O/ca.crt" --client-cert "$O/server.crt" --client-key "$O/server.key"
    else
      echo "Orderer já participa do canal $CHANNEL_ID."
    fi
    export CORE_PEER_LOCALMSPID="$PEER_MSP_ID"
    export CORE_PEER_ADDRESS="peer0.$PEER_DOMAIN:7051"
    export CORE_PEER_TLS_ENABLED=true
    export CORE_PEER_TLS_ROOTCERT_FILE="$P/peers/peer0.$PEER_DOMAIN/tls/ca.crt"
    export CORE_PEER_TLS_SERVERHOSTOVERRIDE="peer0.$PEER_DOMAIN"
    export CORE_PEER_MSPCONFIGPATH="$P/users/Admin@$PEER_DOMAIN/msp"
    if ! peer channel list 2>/dev/null | grep -q "$CHANNEL_ID"; then
      echo "Ingressando peer local no canal $CHANNEL_ID..."
      peer channel join -b "/company/channel-artifacts/$CHANNEL_ID.block"
    else
      echo "Peer já participa do canal $CHANNEL_ID."
    fi
  '

echo "Empresa $VAIJUNTO_EMPRESA_ID iniciada. Containers: orderer-$COMPANY_LETTER, peer0.$PEER_DOMAIN e servidor-$COMPANY_LETTER."
