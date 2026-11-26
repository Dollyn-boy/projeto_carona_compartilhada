# vaijunto-ledger (chaincode starter)

Chaincode Go inicial para Hyperledger Fabric. Valores em unidades inteiras: 1 VJC = 100 unidades mínimas (convenção da aplicação; não convertida automaticamente).

## Funções
- CreateWallet(publicKeyHex): cria carteira vinculada a chave Ed25519 pública.
- GetWallet(address), GetBalance(address), GetNextNonce(address): consultas.
- Transfer(id, from, to, amount, nonce, signatureHex): transferência assinada.
- Mint(id, to, amount): emissão administrativa, provisoriamente restrita ao MSP Org1MSP.
- CreateEscrow(id, passenger, amount, nonce, signatureHex): bloqueio assinado.
- SettleEscrow(id, payoutsJSON): distribuição administrativa de valores a vários destinatários.
- RefundEscrow(id): reembolso administrativo.
- GetEscrow(id), GetTransaction(id): consultas.

## Assinatura
Transfer e CreateEscrow validam Ed25519 sobre JSON canônico (structs Go, campos na ordem declarada) contendo ID, origem, destino/valor e nonce. Clientes devem reproduzir exatamente a serialização JSON utilizada pelo chaincode. O projeto deve encapsular isso em uma biblioteca cliente compartilhada e incluir testes de vetores.

## Limitações para integração
- `adminMSP = Org1MSP` é apenas uma configuração de laboratório, não deve permanecer na rede VaiJunto. Substituir por política/identidade administrativa apropriada.
- Este starter não é auditoria de segurança. Testar, revisar overflow, controles de autorização, assinaturas, idempotência e atomicidade antes de uso real.
- `Mint` é uma função administrativa de laboratório, sem distribuição genesis definida.
- `SettleEscrow` e `RefundEscrow` exigem administrador; idealmente, vincular a autorização às regras de reserva e evidências do VaiJunto.
- A rede Fabric executa transações com MVCC; não é implementada uma ACID transação global entre o ledger e os JSON da aplicação.
- Os valores devem ser inteiros em unidades mínimas. A conversão BRL/VJC permanece decisão de negócio.

## Build local
Execute no Ubuntu/WSL2, dentro desta pasta:

```bash
go mod tidy
go test ./...
go build ./...
```

O módulo declara Go 1.22.2 ou superior. `go mod tidy` baixa a dependência
`fabric-contract-api-go` e gera/atualiza `go.sum`.

## Implantação de laboratório
Com a rede `test-network` ativa e o canal `mychannel` criado, execute no diretório
`fabric-samples/test-network`:

```bash
./network.sh deployCC \
  -ccn vaijunto-ledger \
  -ccp /caminho/absoluto/projeto_carona_compartilhada/fabric/chaincode/vaijunto-ledger/chaincode-go \
  -ccl go
```

Substitua o caminho pelo local real do projeto no WSL2. Para a rede definitiva,
revisar endorsement policy, MSPs e autorização administrativa.
