#!/usr/bin/env bash
set -euo pipefail

SCRIPT_DIR="$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")" && pwd)"
NETWORK_DIR="$(cd -- "$SCRIPT_DIR/.." && pwd)"
ENV_FILE="${ENV_FILE:-$NETWORK_DIR/.env.company}"
[[ -f "$ENV_FILE" ]] || { echo "Crie .env.company antes." >&2; exit 1; }
set -a; # shellcheck disable=SC1090
source "$ENV_FILE"
set +a
: "${COMPANY_CODE:?}" "${PEER_DOMAIN:?}"

PEER_CONTAINER="${PEER_CONTAINER:-peer0.$PEER_DOMAIN}"
PEER_VOLUME="${PEER_DATA_VOLUME:-}"
COPY_IMAGE="${COPY_IMAGE:-alpine:3.22}"

cat <<WARNING
ATENÇÃO: este teste altera permanentemente um byte do block store local.
Use somente em um peer de demonstração. Não faça isso na rede/dados de produção.
Após o teste, descarte o volume corrompido e reconstrua o peer a partir do canal.
WARNING

read -r -p "Digite CORROMPER para continuar: " confirmation
[[ "$confirmation" == "CORROMPER" ]] || { echo "Cancelado."; exit 1; }

docker inspect "$PEER_CONTAINER" >/dev/null
if [[ -z "$PEER_VOLUME" ]]; then
  PEER_VOLUME="$(docker inspect -f '{{range .Mounts}}{{if eq .Destination "/var/hyperledger/production"}}{{.Name}}{{end}}{{end}}' "$PEER_CONTAINER")"
fi
[[ -n "$PEER_VOLUME" ]] || { echo "Não foi possível identificar o volume do block store." >&2; exit 1; }
docker volume inspect "$PEER_VOLUME" >/dev/null

was_running="$(docker inspect -f '{{.State.Running}}' "$PEER_CONTAINER")"
[[ "$was_running" == "true" ]] || { echo "O peer precisa estar ativo antes do teste." >&2; exit 1; }

cleanup() {
  docker unpause "$PEER_CONTAINER" >/dev/null 2>&1 || true
}
trap cleanup EXIT INT TERM

docker pause "$PEER_CONTAINER" >/dev/null
if ! docker image inspect "$COPY_IMAGE" >/dev/null 2>&1; then docker pull "$COPY_IMAGE" >/dev/null; fi

docker run --rm -v "$PEER_VOLUME:/data" "$COPY_IMAGE" sh -c '
  set -eu
  file="$(find /data/ledgersData/chains/chains -type f -name "blockfile_*" | sort | head -n 1)"
  [ -n "$file" ] || { echo "Nenhum blockfile encontrado em /data/ledgersData/chains/chains" >&2; exit 1; }
  size="$(wc -c < "$file")"
  [ "$size" -gt 64 ] || { echo "Blockfile pequeno demais para o teste: $size bytes" >&2; exit 1; }
  original="$(od -An -tu1 -N1 -j 32 "$file" | tr -d " ")"
  [ -n "$original" ] || exit 1
  altered=$((original ^ 1))
  octal="$(printf '\\%03o' "$altered")"
  printf '%b' "$octal" | dd of="$file" bs=1 seek=32 count=1 conv=notrunc 2>/dev/null
  echo "Um byte foi alterado em $file (offset 32)."
'

docker unpause "$PEER_CONTAINER" >/dev/null
trap - EXIT INT TERM

echo "Block store alterado. Aguarde o próximo ciclo do ledger-guard e acompanhe:"
echo "  docker logs -f ledger-guard-${COMPANY_LETTER:-${COMPANY_CODE##*-}}"
echo "O peer deverá ser parado automaticamente se ledgerutil detectar hash inválido ou não conseguir validar o block store."
