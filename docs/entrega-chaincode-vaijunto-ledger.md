# Entrega: primeira versão do chaincode `vaijunto-ledger`

## Conteúdo

O contrato inteligente em Go está em:

`fabric/chaincode/vaijunto-ledger/chaincode-go/`

Arquivos principais:

- `main.go`: registra e inicia o chaincode.
- `contract.go`: operações de carteira, transferências, emissão administrativa, escrow, liquidação, reembolso e consultas.
- `wallet.go`: estrutura da carteira e derivação de endereço a partir da chave pública Ed25519.
- `go.mod`: módulo Go e dependência da Fabric Contract API.
- `README.md`: operações, regras de assinatura, comandos e limitações.

## Operações disponíveis

| Operação | Finalidade |
|---|---|
| `CreateWallet` | Cria carteira vinculada à chave pública Ed25519. |
| `GetWallet` / `GetBalance` | Consulta carteira e saldos disponível/bloqueado. |
| `GetNextNonce` | Consulta o próximo nonce esperado. |
| `Transfer` | Transfere unidades inteiras de VJC com assinatura e nonce. |
| `Mint` | Emissão administrativa provisória para testes. |
| `CreateEscrow` | Bloqueia saldo do passageiro associado a uma reserva. |
| `SettleEscrow` | Distribui o escrow em uma única transação para vários motoristas. |
| `RefundEscrow` | Reembolsa o passageiro. |
| `GetEscrow` / `GetTransaction` | Consulta escrow e transação. |

Valores do ledger são inteiros: 1 VJC = 100 unidades mínimas. O preço da
carona continua representado em reais no sistema operacional; a taxa de
conversão BRL/VJC ainda precisa ser definida.

## Relação com a alteração de preço por trecho

A alteração `Carona.Preco` (`float64`) e a distribuição em centavos entre os
trechos permanece no módulo principal. O chaincode não recebe diretamente
`float64` nem faz conversão automática de reais para VJC. Essa conversão deve
ser definida e validada na camada de integração antes da criação do escrow.

## Implantação de laboratório

No Ubuntu/WSL2, com a rede `test-network` ativa:

```bash
cd ~/caminho/do/projeto_carona_compartilhada/fabric/chaincode/vaijunto-ledger/chaincode-go
go mod tidy
go test ./...
go build ./...

cd ~/fabric-dev/fabric-samples/test-network
./network.sh deployCC \
  -ccn vaijunto-ledger \
  -ccp ~/caminho/do/projeto_carona_compartilhada/fabric/chaincode/vaijunto-ledger/chaincode-go \
  -ccl go
```

O ambiente de criação deste pacote não conseguiu acessar `proxy.golang.org`
para baixar `fabric-contract-api-go`; portanto, a compilação do chaincode não
foi validada aqui. Execute `go mod tidy`, `go test ./...` e `go build ./...`
no WSL2 antes de implantá-lo.

## Limitações conhecidas

- `Org1MSP` é administrador provisório do laboratório. Alterar antes da rede
  final de três empresas.
- `Mint` é uma operação de emissão administrativa para inicialização/teste;
  falta definir e implementar a distribuição gênese definitiva.
- O chaincode ainda não tem operações de reputação.
- O Gateway ainda não foi ligado a `internal/ledger/fabric/` nem ao fluxo de
  reserva da Fase 2.
- A assinatura Ed25519 é validada no chaincode; falta implementar e testar
  no cliente VaiJunto a serialização canônica e a geração das assinaturas.
- A proteção contra repetição rejeita um ID de transação já utilizado; o
  chamador precisa consultar `GetTransaction` para recuperar o resultado
  anterior após timeout.
- Não há transação ACID global entre o JSON da Fase 2 e o ledger Fabric.
  A integração deve usar estados persistidos, idempotência e compensações.
- O código ainda precisa de testes de contrato com `shimtest` ou ambiente
  Fabric, revisão de segurança e políticas definitivas de endosso/autorização.
