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
| `VAIJUNTO_FABRIC_MSP_ID` | `OrgAMSP` (padrão); configure `Org1MSP` só no test-network |
| `VAIJUNTO_FABRIC_PEER_ENDPOINT` | `dns:///peer0.org-a.vaijunto.local:7051` na rede distribuída |
| `VAIJUNTO_FABRIC_PEER_HOST_ALIAS` | `peer0.org-a.vaijunto.local` |
| `VAIJUNTO_FABRIC_CRYPTO_PATH` | `/fabric-crypto` montado com o bundle privado da empresa |
| `VAIJUNTO_FABRIC_TLS_CERT_PATH` | Certificado TLS do peer local |
| `VAIJUNTO_FABRIC_CERT_PATH` | Certificado `Admin@org-X.../msp/signcerts` da própria empresa |
| `VAIJUNTO_FABRIC_KEY_PATH` | Chave da identidade administrativa da própria empresa |
| `VAIJUNTO_FABRIC_FALLBACK_PEERS` | Dois peers alternativos, no formato `endpoint|hostname|certificado-ca`, separados por `;` |
| `VAIJUNTO_FABRIC_CHANNEL` | `vaijunto` na rede do consórcio |
| `VAIJUNTO_FABRIC_CHAINCODE` | `vaijunto-ledger` |

Para executar isoladamente com o `test-network` oficial, configure explicitamente `Org1MSP`, `mychannel` e os caminhos de `User1@org1.example.com`. Essa rede de aprendizado não é a topologia definitiva do VaiJunto. Nunca versionar chaves privadas.

## Testes

```bash
# Testes unitários com Gateway falso (sem rede Fabric)
go test ./internal/ledger/fabric -count=1

# Teste real - requer dependências do SDK, rede ativa e chaincode implantado
VAIJUNTO_LEDGER_INTEGRATION=1 go test -tags fabric ./internal/ledger/fabric -run '^TestFabricLedgerIntegration$' -v -count=1
```

Consulte `fabric/network/README.md` para a topologia de três empresas e `docs/testes-fase3.md` para execução e testes. O failover abre um Gateway por peer alternativo; a identidade X.509 continua sendo da empresa que originou a requisição.
