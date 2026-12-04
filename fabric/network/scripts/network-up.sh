#!/usr/bin/env bash
set -euo pipefail

SCRIPT_DIR="$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")" && pwd)"
NETWORK_DIR="$(cd -- "$SCRIPT_DIR/.." && pwd)"
PROJECT_DIR="$(cd -- "$NETWORK_DIR/../.." && pwd)"
FABRIC_BIN="${FABRIC_BIN:-$HOME/fabric-dev/bin}"
CHANNEL_ID="${VAIJUNTO_FABRIC_CHANNEL:-vaijunto}"

for cmd in cryptogen configtxgen osnadmin peer docker; do
  if ! command -v "$cmd" >/dev/null 2>&1; then
    if [[ -x "$FABRIC_BIN/$cmd" ]]; then
      export PATH="$FABRIC_BIN:$PATH"
    else
      echo "Comando ausente: $cmd. Instale os binários Fabric 2.5.16 e Docker Compose v2." >&2
      exit 1
    fi
  fi
done

cd "$NETWORK_DIR"

if [[ ! -d organizations/peerOrganizations || ! -d organizations/ordererOrganizations ]]; then
  echo "Gerando identidades das três organizações peer e das três organizações orderer..."
  rm -rf organizations
  cryptogen generate --config=crypto-config.yaml --output=organizations
else
  echo "Material criptográfico existente: não será sobrescrito."
fi

mkdir -p organizations/ordererTLSRoots channel-artifacts
for org in a b c; do
  domain="orderer-${org}.vaijunto.local"
  node="orderer-${org}.${domain}"
  src="organizations/ordererOrganizations/${domain}/orderers/${node}/tls/ca.crt"
  if [[ ! -f "$src" ]]; then
    echo "Certificado TLS ausente: $src" >&2
    exit 1
  fi
  cp "$src" "organizations/ordererTLSRoots/orderer-${org}-ca.crt"
done

export FABRIC_CFG_PATH="$NETWORK_DIR"
if [[ ! -f "channel-artifacts/${CHANNEL_ID}.block" ]]; then
  echo "Gerando bloco de configuração do canal ${CHANNEL_ID}..."
  configtxgen -profile VaiJuntoChannel -channelID "$CHANNEL_ID" -outputBlock "channel-artifacts/${CHANNEL_ID}.block"
fi

if ! docker network inspect vaijunto-consortium >/dev/null 2>&1; then
  docker network create vaijunto-consortium >/dev/null
fi

docker compose -f docker-compose.yaml up -d

join_orderer() {
  local letter="$1" hostport="$2" adminport="$3"
  local domain="orderer-${letter}.vaijunto.local"
  local node="orderer-${letter}.${domain}"
  local base="organizations/ordererOrganizations/${domain}/orderers/${node}/tls"
  echo "Aguardando Orderer ${letter}..."
  local attempt
  for attempt in $(seq 1 30); do
    if osnadmin channel list -o "localhost:${adminport}" \
      --ca-file "${base}/ca.crt" --client-cert "${base}/server.crt" \
      --client-key "${base}/server.key" >/dev/null 2>&1; then
      break
    fi
    sleep 2
  done
  if ! osnadmin channel list -o "localhost:${adminport}" \
    --ca-file "${base}/ca.crt" --client-cert "${base}/server.crt" \
    --client-key "${base}/server.key" >/dev/null; then
    echo "Orderer ${letter} não disponibilizou a API administrativa. Confira docker logs orderer-${letter}." >&2
    return 1
  fi
  if ! osnadmin channel list --channelID "$CHANNEL_ID" -o "localhost:${adminport}" \
    --ca-file "${base}/ca.crt" --client-cert "${base}/server.crt" \
    --client-key "${base}/server.key" 2>/dev/null | grep -q '"name"'; then
    echo "Ingressando Orderer ${letter} no canal ${CHANNEL_ID}..."
    osnadmin channel join --channelID "$CHANNEL_ID" --config-block "channel-artifacts/${CHANNEL_ID}.block" \
      -o "localhost:${adminport}" --ca-file "${base}/ca.crt" \
      --client-cert "${base}/server.crt" --client-key "${base}/server.key"
  else
    echo "Orderer ${letter} já participa do canal ${CHANNEL_ID}."
  fi
}

join_orderer a 7050 9443
join_orderer b 8050 9444
join_orderer c 9050 9445

join_peer() {
  local letter="$1" hostport="$2"
  local msp="Org${letter^^}MSP" domain="org-${letter}.vaijunto.local"
  local peer="peer0.${domain}"
  export CORE_PEER_LOCALMSPID="$msp"
  export CORE_PEER_ADDRESS="localhost:${hostport}"
  export CORE_PEER_TLS_ENABLED=true
  export CORE_PEER_TLS_ROOTCERT_FILE="${NETWORK_DIR}/organizations/peerOrganizations/${domain}/peers/${peer}/tls/ca.crt"
  export CORE_PEER_TLS_SERVERHOSTOVERRIDE="$peer"
  export CORE_PEER_MSPCONFIGPATH="${NETWORK_DIR}/organizations/peerOrganizations/${domain}/users/Admin@${domain}/msp"
  if peer channel list 2>/dev/null | grep -q "$CHANNEL_ID"; then
    echo "${peer} já participa do canal ${CHANNEL_ID}."
  else
    echo "Ingressando ${peer} no canal ${CHANNEL_ID}..."
    peer channel join -b "${NETWORK_DIR}/channel-artifacts/${CHANNEL_ID}.block"
  fi
}

join_peer a 7051
join_peer b 8051
join_peer c 9051

echo "Rede Fabric inicializada. Verifique a topologia com: docker compose -f ${NETWORK_DIR}/docker-compose.yaml ps"
echo "Canal: ${CHANNEL_ID}; orderers: 3; peers: 3; quorum Raft: 2/3."
