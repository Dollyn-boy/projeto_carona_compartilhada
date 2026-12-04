#!/usr/bin/env bash
set -euo pipefail
SCRIPT_DIR="$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")" && pwd)"
NETWORK_DIR="$(cd -- "$SCRIPT_DIR/.." && pwd)"
ENV_FILE="${ENV_FILE:-$NETWORK_DIR/.env.company}"
[[ -f "$ENV_FILE" ]] || { echo "Crie $ENV_FILE." >&2; exit 1; }
set -a; # shellcheck disable=SC1090
source "$ENV_FILE"; set +a
: "${COMPANY_CODE:?}" "${PEER_DOMAIN:?}"
VOLUME="vaijunto-peer-${COMPANY_CODE}-data"
TMP="vj-ledger-verify-manual-$$"
HELPER="vj-ledger-copy-manual-$$"
cleanup() { docker rm -f "$HELPER" >/dev/null 2>&1 || true; docker volume rm "$TMP" >/dev/null 2>&1 || true; }
trap cleanup EXIT

docker volume create "$TMP" >/dev/null
if ! docker image inspect alpine:3.22 >/dev/null 2>&1; then docker pull alpine:3.22 >/dev/null; fi
docker create --name "$HELPER" -v "$TMP:/staging" alpine:3.22 true >/dev/null
PEER="peer0.$PEER_DOMAIN"
was_running="$(docker inspect -f '{{.State.Running}}' "$PEER" 2>/dev/null || echo false)"
if [[ "$was_running" == true ]]; then docker pause "$PEER" >/dev/null; fi
if ! docker cp "$PEER:/var/hyperledger/production/ledgersData/chains/." "$HELPER:/staging/chains" >/dev/null; then
  [[ "$was_running" != true ]] || docker unpause "$PEER" >/dev/null 2>&1 || true
  echo "Não foi possível copiar o block store do peer." >&2
  exit 1
fi
[[ "$was_running" != true ]] || docker unpause "$PEER" >/dev/null

docker run --rm -v "$TMP:/verify" hyperledger/fabric-tools:2.5.16 \
  bash -lc 'set -e; ledgerutil verify /verify/chains -o /verify/result; if grep -R -E -q "\"valid\"[[:space:]]*:[[:space:]]*false" /verify/result; then echo "ERRO: histórico local inconsistente"; exit 2; fi; echo "Integridade dos hashes aprovada."'
