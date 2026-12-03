# Adaptador Hyperledger Fabric

Este pacote implementa a interface `internal/ledger.Ledger` usando operações do chaincode `vaijunto-ledger`.

## Responsabilidades

- converter os DTOs de `internal/ledger` em argumentos do chaincode;
- submeter transações e aguardar o resultado do Gateway;
- consultar saldos, escrows, operações e histórico da carteira;
- quando a submissão falhar ou expirar, consultar `GetOperation` pelo mesmo ID idempotente;
- retornar `CommitDesconhecidoError` quando não for possível determinar se a operação foi confirmada.

As regras financeiras continuam no chaincode. O adaptador não recebe nem armazena a chave privada Ed25519 do usuário; recebe uma autorização já assinada. A identidade MSP do Gateway é distinta da carteira do usuário.

## Compilação condicional

O projeto possui dois clientes:

- `client.go` (`//go:build fabric`): cliente real com `github.com/hyperledger/fabric-gateway`;
- `client_stub.go` (`//go:build !fabric`): stub que deixa os pacotes padrão compilarem sem rede/SDK.

Para habilitar o cliente real, instale as dependências e compile com `-tags fabric`:

```bash
go mod tidy
go test -tags fabric ./internal/ledger/fabric
```

## Ciclo de vida

Criar **uma** instância de `Client` quando o processo subir, passá-la ao `NewFabricLedger` e fechar o cliente somente no encerramento do processo. Não abrir Gateway por operação financeira.

```go
cfg, err := fabric.ConfigFromEnv()
if err != nil { return err }
client, err := fabric.NewClient(cfg)
if err != nil { return err }
defer client.Close()
ledger, err := fabric.NewFabricLedger(client)
if err != nil { return err }
_ = ledger // injetar nos casos de uso que precisarem do ledger
```

O mesmo ciclo é utilizado em `cmd/servidor`: quando `VAIJUNTO_LEDGER_ENABLED=1`, o cliente é criado uma vez e o serviço financeiro é injetado em `busca.Coordenador`.

## Variáveis de ambiente

| Variável | Padrão de laboratório |
|---|---|
| `VAIJUNTO_FABRIC_MSP_ID` | `Org1MSP` |
| `VAIJUNTO_FABRIC_PEER_ENDPOINT` | `dns:///localhost:7051` |
| `VAIJUNTO_FABRIC_PEER_HOST_ALIAS` | `peer0.org1.example.com` |
| `VAIJUNTO_FABRIC_CRYPTO_PATH` | `~/fabric-dev/fabric-samples/test-network/organizations/peerOrganizations/org1.example.com` |
| `VAIJUNTO_FABRIC_TLS_CERT_PATH` | `peers/peer0.org1.example.com/tls/ca.crt` sob crypto path |
| `VAIJUNTO_FABRIC_CERT_PATH` | `users/User1@org1.example.com/msp/signcerts` sob crypto path |
| `VAIJUNTO_FABRIC_KEY_PATH` | `users/User1@org1.example.com/msp/keystore` sob crypto path |
| `VAIJUNTO_FABRIC_CHANNEL` | `mychannel` |
| `VAIJUNTO_FABRIC_CHAINCODE` | `vaijunto-ledger` |

Os certificados acima são apenas os artefatos de teste. Não copiar para produção nem versionar chaves privadas.

## Testes

```bash
# Testes unitários com Gateway falso (sem rede Fabric)
go test ./internal/ledger/fabric -count=1

# Teste real - requer dependências do SDK, rede ativa e chaincode implantado
VAIJUNTO_LEDGER_INTEGRATION=1 go test -tags fabric ./internal/ledger/fabric -run '^TestFabricLedgerIntegration$' -v -count=1
```

Consulte `docs/testes-fase3.md` para os passos de configuração do test-network e os comportamentos que o teste real valida.
