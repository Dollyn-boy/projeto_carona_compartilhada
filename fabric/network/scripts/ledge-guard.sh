#!/bin/sh
set -eu

: "${PEER_CONTAINER:?PEER_CONTAINER é obrigatório}"
: "${PEER_DATA_VOLUME:?PEER_DATA_VOLUME é obrigatório}"
INTERVAL="${CHECK_INTERVAL_SECONDS:-60}"
TOOLS_IMAGE="${FABRIC_TOOLS_IMAGE:-hyperledger/fabric-tools:2.5.16}"
COPY_IMAGE="${COPY_IMAGE:-alpine:3.22}"

cleanup() {
  [ -z "${HELPER:-}" ] || docker rm -f "$HELPER" >/dev/null 2>&1 || true
  [ -z "${VERIFY_VOLUME:-}" ] || docker volume rm "$VERIFY_VOLUME" >/dev/null 2>&1 || true
}
trap cleanup EXIT INT TERM

# Verifica uma vez no início se a imagem realmente contém ledgerutil.
# Se a ferramenta não estiver disponível, o monitor não deve fingir que validou.
docker run --rm "$TOOLS_IMAGE" ledgerutil --help >/dev/null

echo "[ledger-guard] monitorando $PEER_CONTAINER; intervalo=${INTERVAL}s"
while true; do
  if ! docker inspect "$PEER_CONTAINER" >/dev/null 2>&1; then
    echo "[ledger-guard] peer ainda não existe; aguardando"
    sleep "$INTERVAL"
    continue
  fi
  running="$(docker inspect -f '{{.State.Running}}' "$PEER_CONTAINER" 2>/dev/null || echo false)"
  if [ "$running" != "true" ]; then
    echo "[ledger-guard] peer $PEER_CONTAINER está parado; não será iniciado automaticamente"
    sleep "$INTERVAL"
    continue
  fi

  suffix="$(date +%s)-$$"
  VERIFY_VOLUME="vj-ledger-verify-$suffix"
  HELPER="vj-ledger-copy-$suffix"
  docker volume create "$VERIFY_VOLUME" >/dev/null
  if ! docker image inspect "$COPY_IMAGE" >/dev/null 2>&1; then
    docker pull "$COPY_IMAGE" >/dev/null
  fi
  docker create --name "$HELPER" -v "$VERIFY_VOLUME:/staging" "$COPY_IMAGE" true >/dev/null

  # Pausa curta para obter uma cópia consistente. ledgerutil verifica a cópia,
  # nunca o block store ativo do peer.
  docker pause "$PEER_CONTAINER" >/dev/null
  if ! docker cp "$PEER_CONTAINER:/var/hyperledger/production/ledgersData/chains/." "$HELPER:/staging/chains" >/dev/null 2>&1; then
    docker unpause "$PEER_CONTAINER" >/dev/null 2>&1 || true
    echo "[ledger-guard] não foi possível copiar o block store; peer mantido ativo"
    cleanup
    VERIFY_VOLUME=""; HELPER=""
    sleep "$INTERVAL"
    continue
  fi
  docker unpause "$PEER_CONTAINER" >/dev/null

  # O código de saída da ferramenta e o JSON são analisados separadamente.
  # Hash inválido ou falha ao validar o block store causam isolamento (fail-closed).
  docker run --rm -v "$VERIFY_VOLUME:/verify" "$TOOLS_IMAGE" \
    bash -lc 'set +e; mkdir -p /verify/result; ledgerutil verify /verify/chains -o /verify/result >/verify/verify.log 2>&1; echo $? >/verify/exit-code; cat /verify/verify.log; exit 0'

  if ! docker run --rm -v "$VERIFY_VOLUME:/verify" "$COPY_IMAGE" \
      sh -c 'test -s /verify/exit-code'; then
    echo "[ledger-guard] verificação inconclusiva (a ferramenta não gerou resultado); peer mantido ativo"
  else
    verify_status="$(docker run --rm -v "$VERIFY_VOLUME:/verify" "$COPY_IMAGE" sh -c 'cat /verify/exit-code')"
    hash_invalid=false
    if docker run --rm -v "$VERIFY_VOLUME:/verify" "$COPY_IMAGE" \
        sh -c "test -d /verify/result && grep -R -E -q '\"valid\"[[:space:]]*:[[:space:]]*false' /verify/result"; then
      hash_invalid=true
    fi
    if [ "$hash_invalid" = "true" ] || [ "$verify_status" != "0" ]; then
      echo "[ledger-guard] ALERTA: block store inconsistente ou não verificável (exit=$verify_status); isolando $PEER_CONTAINER"
      docker stop "$PEER_CONTAINER" >/dev/null 2>&1 || true
      echo "[ledger-guard] peer parado; os outros dois peers continuam disponíveis. Reconstrua este peer antes de reativá-lo."
      cleanup
      exit 0
    fi
    echo "[ledger-guard] integridade dos hashes aprovada"
  fi

  cleanup
  VERIFY_VOLUME=""; HELPER=""
  sleep "$INTERVAL"
done
