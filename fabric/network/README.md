# Rede Fabric do VaiJunto

A configuração define um canal `vaijunto` com três organizações de peers e três organizações de orderers. Cada empresa possui um peer e um orderer. O cluster usa Raft com três consenters (quorum 2/3) e o chaincode é configurado com política de endosso `OutOf(2, OrgAMSP.peer, OrgBMSP.peer, OrgCMSP.peer)`.

## Arquivos principais

| Arquivo | Função |
|---|---|
| `crypto-config.yaml` | Define identidades MSP/TLS das três organizações de peer e três de orderer |
| `configtx.yaml` | Define o canal, organizações, peers, consenters Raft e políticas |
| `docker-compose.yaml` | Ambiente local com os seis containers Fabric numa máquina |
| `docker-compose-company.yaml` | Compose genérico que inicia somente o peer, orderer, ledger guard e servidor de uma empresa por computador |
| `scripts/prepare-network.sh` | Gera certificados e bloco do canal uma única vez |
| `scripts/export-company-bundles.sh` | Cria um pacote de credenciais por empresa, sem compartilhar chaves privadas entre empresas |
| `scripts/start-company.sh` | Inicia os nós locais e ingressa peer/orderer no canal |
| `scripts/ledger-guard.sh` | Verifica cópia do block store e isola peer inconsistente |
| `scripts/tamper-peer-demo.sh` | Corrompe um byte do block store para demonstrar detecção (somente laboratório) |
| `scripts/package-chaincode.sh` | Empacota o chaincode uma única vez para as três organizações |
| `scripts/install-approve-chaincode-company.sh` | Instala e aprova chaincode na organização local |
| `scripts/commit-chaincode-company.sh` | Confirma a definição após as três aprovações |

## Implantar em três computadores

1. Em uma máquina de preparação com os binários `cryptogen` e `configtxgen` Fabric 2.5.16:

   ```bash
   ./scripts/prepare-network.sh
   ./scripts/export-company-bundles.sh
   ```

2. Distribua `company-bundles/empresa-a` apenas para o computador A, e o mesmo para B e C. Os pacotes contêm chaves privadas de peer/orderer e devem ser transferidos por meio seguro; nunca os coloque no Git.
3. Em cada clone, copie o conteúdo do bundle para `fabric/network/`, duplique `.env.company.example` como `.env.company` e configure IPs fixos e chave mestra exclusiva.
4. Abra firewall para 7050 (orderer) e 7051 (peer/Gateway e Gossip) entre os três computadores, e para 8080 (TCP) e 8085 (REST) conforme o tráfego do consórcio. A porta administrativa 9443 deve ser restrita à administração/local e não exposta à rede de clientes.
5. Em cada computador execute `./scripts/start-company.sh`.
6. Gere o pacote com `./scripts/package-chaincode.sh` em uma máquina e copie o mesmo `.tar.gz` para `company-data/empresa-{a,b,c}/channel-artifacts/`.
7. Em cada computador rode `./scripts/install-approve-chaincode-company.sh`.
8. Depois das aprovações das três organizações, rode `./scripts/commit-chaincode-company.sh` em uma máquina.

O bundle de cada empresa já inclui um `.env.company.example` específico. Copie esse arquivo para `.env.company`. Veja o roteiro completo no README principal e em `docs/testes-fase3.md`.

## Desenvolvimento local

Para executar os três peers e três orderers numa única máquina (útil para depuração, mas não comprova computadores diferentes):

```bash
./scripts/network-up.sh
./scripts/deploy-chaincode.sh
```

Para parar sem perder volumes: `./scripts/network-down.sh`. Para apagar identidades e ledgers, use `./scripts/network-clean.sh` após confirmar a operação.

## Limitações

- Raft tolera falhas por parada, não participantes bizantinos.
- `ledger-guard` usa o socket Docker do host para isolar automaticamente um peer após detectar inconsistência no block store; é um mecanismo de demonstração, privilegiado e deve ser endurecido para produção.
- O ledger guard verifica hashes da cadeia de blocos, não substitui auditoria completa de state database e dados de aplicação.
