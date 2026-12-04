#!/usr/bin/env bash
set -euo pipefail
SCRIPT_DIR="$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")" && pwd)"
NETWORK_DIR="$(cd -- "$SCRIPT_DIR/.." && pwd)"
CHANNEL_ID="${VAIJUNTO_FABRIC_CHANNEL:-vaijunto}"
ORG_ROOT="$NETWORK_DIR/organizations"
BLOCK="$NETWORK_DIR/channel-artifacts/${CHANNEL_ID}.block"
[[ -d "$ORG_ROOT/peerOrganizations" && -d "$ORG_ROOT/ordererOrganizations" && -f "$BLOCK" ]] || {
  echo "Execute antes: scripts/prepare-network.sh" >&2; exit 1;
}
OUT="$NETWORK_DIR/company-bundles"
rm -rf "$OUT"
mkdir -p "$OUT"
for letter in a b c; do
  company="empresa-$letter"
  peer_domain="org-$letter.vaijunto.local"
  orderer_domain="orderer-$letter.vaijunto.local"
  orderer_node="orderer-$letter.$orderer_domain"
  dest="$OUT/$company/company-data/$company"
  mkdir -p "$dest/peerOrganizations" "$dest/ordererOrganizations" "$dest/peer-tls-roots" "$dest/orderer-tls-roots" "$dest/channel-artifacts"
  # A chave privada da organização fica apenas no pacote destinado à própria empresa.
  cp -a "$ORG_ROOT/peerOrganizations/$peer_domain" "$dest/peerOrganizations/"
  cp -a "$ORG_ROOT/ordererOrganizations/$orderer_domain" "$dest/ordererOrganizations/"
  # Para failover, cada pacote recebe somente os certificados públicos TLS dos peers parceiros.
  for peer_letter in a b c; do
    d="org-$peer_letter.vaijunto.local"
    mkdir -p "$dest/peer-tls-roots/$d/peers/peer0.$d/tls"
    cp "$ORG_ROOT/peerOrganizations/$d/peers/peer0.$d/tls/ca.crt" "$dest/peer-tls-roots/$d/peers/peer0.$d/tls/ca.crt"
    od="orderer-$peer_letter.vaijunto.local"
    on="orderer-$peer_letter.$od"
    cp "$ORG_ROOT/ordererOrganizations/$od/orderers/$on/tls/ca.crt" "$dest/orderer-tls-roots/orderer-$peer_letter-ca.crt"
  done
  cp "$BLOCK" "$dest/channel-artifacts/${CHANNEL_ID}.block"
  cp "$NETWORK_DIR/docker-compose-company.yaml" "$OUT/$company/"
  cp "$NETWORK_DIR/.env.${company}.example" "$OUT/$company/.env.company.example"
  mkdir -p "$OUT/$company/scripts"
  cp "$SCRIPT_DIR/start-company.sh" "$OUT/$company/scripts/"
  cp "$SCRIPT_DIR/stop-company.sh" "$OUT/$company/scripts/"
  cp "$SCRIPT_DIR/ledger-guard.sh" "$OUT/$company/scripts/"
  cp "$SCRIPT_DIR/install-approve-chaincode-company.sh" "$OUT/$company/scripts/"
  cp "$SCRIPT_DIR/commit-chaincode-company.sh" "$OUT/$company/scripts/"
  cp "$SCRIPT_DIR/verify-peer-ledger.sh" "$OUT/$company/scripts/"
  cp "$SCRIPT_DIR/tamper-peer-demo.sh" "$OUT/$company/scripts/"
  cat > "$OUT/$company/LEIA-ME.txt" <<INFO
Pacote de credenciais da $company.

ATENCAO: contem chaves privadas do peer e orderer da empresa. Entregue este
pacote SOMENTE ao responsavel por $company por canal seguro. Nunca o envie ao
GitHub, email aberto ou grupo publico.

Copie o conteudo deste pacote para fabric/network no clone do projeto da empresa.
Copie .env.company.example para .env.company, ajuste os IPs e chaves, e execute:
  ./scripts/start-company.sh

O bloco de canal deve ser identico nas tres empresas. Nao regenere crypto ou
channel block separadamente em cada computador.
INFO
done
cat > "$OUT/NAO-COMMITAR.txt" <<'INFO'
Estes diretórios contêm certificados administrativos e chaves privadas.
Distribua cada bundle somente à respectiva empresa. NÃO adicione ao GitHub.
INFO
echo "Bundles criados em: $OUT"
echo "Distribua empresa-a somente à máquina A, empresa-b à B e empresa-c à C."
