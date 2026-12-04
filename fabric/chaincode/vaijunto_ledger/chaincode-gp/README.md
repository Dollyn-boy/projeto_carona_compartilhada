# Chaincode `vaijunto-ledger`

Contrato Go que registra somente o estado financeiro compartilhado. Usuários, viagens, assentos e reputação ficam fora do chaincode.

## Regras

- Valores `int64` em unidades mínimas; 100 unidades mínimas = 1 VJC.
- Carteiras Ed25519 com endereço derivado por SHA-256 e prova de posse no cadastro.
- Transferências, escrow, confirmações e reembolsos exigem assinatura e nonce.
- Um escrow por reserva, com uma perna financeira por trecho.
- As confirmações das pernas são registradas individualmente, mas não liberam dinheiro.
- Na confirmação da última perna, todos os motoristas são creditados no mesmo write set/transação Fabric. Cada perna registra o mesmo `PagamentoTxID`.
- Cancelamento antes da liquidação conjunta devolve todo o valor bloqueado. Depois de `SETTLED`, o escrow não pode ser reembolsado.
- IDs de operação são idempotentes e não podem ser reutilizados com payload diferente.

## Funções relevantes

| Função | Finalidade |
|---|---|
| `RegisterWallet` | Registrar carteira com prova de posse |
| `GetWallet`, `GetBalance`, `GetNextNonce` | Consultar carteira, saldo e nonce |
| `Transfer` | Transferência assinada |
| `Mint` | Crédito inicial de laboratório |
| `CreateEscrow` | Bloquear o total do itinerário e registrar todas as pernas |
| `CompleteEscrowLeg` | Registrar uma conclusão; a última conclusão paga todos os motoristas na mesma transação |
| `RefundEscrow` | Devolver todo o valor bloqueado se ainda não houve liquidação |
| `GetEscrow`, `GetOperation`, `GetTransaction` | Consultar estado e recibos |
| `GetWalletHistory` | Consultar versões do estado de uma carteira |

## Política administrativa provisória

`Mint` aceita identidade administrativa (`OU=admin`) dos MSPs `OrgAMSP`, `OrgBMSP` ou `OrgCMSP`. Isso serve apenas para provisionamento em laboratório. O consórcio ainda precisa formalizar a governança de emissão e os controles de tesouraria.

## Compilar

```bash
go mod tidy
go test ./... -count=1
go build ./...
```

O módulo do chaincode tem `go.mod` próprio e exige acesso ao proxy Go para baixar `fabric-contract-api-go`. A rede do consórcio usa três organizações de peers e três orderers Raft; implantação descrita em `fabric/network/README.md`.
