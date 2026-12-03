# Chaincode `vaijunto-ledger`

Contrato Go para o ledger financeiro do VaiJunto. O chaincode guarda somente dados financeiros e identificadores técnicos; os dados operacionais das caronas continuam nos repositórios JSON da aplicação.

## Regras centrais

- Valores são `int64` em unidades mínimas: `1 VJC = 100` unidades mínimas.
- Endereço da carteira: `vjc_` + SHA-256 da chave pública Ed25519.
- O cadastro exige prova de posse da chave privada.
- Transferência, criação de escrow, confirmação de trecho e reembolso exigem assinatura Ed25519 e nonce da carteira autorizadora.
- Cada reserva possui um escrow; cada perna identifica o trecho, a empresa, a carteira do motorista e o valor.
- O passageiro confirma cada trecho com assinatura. A carteira do motorista vinculada àquela perna recebe somente o valor correspondente.
- Cancelamento reembolsa todo o saldo ainda bloqueado. Pernas já pagas permanecem pagas; não há multa nem retenção no MVP.
- IDs de operação são idempotentes: o mesmo ID e payload retorna a operação anterior; payload diferente é rejeitado.

## Funções expostas

| Função | Argumentos principais | Finalidade |
|---|---|---|
| `RegisterWallet` | operação, chave pública, prova de posse | Registrar carteira |
| `GetWallet` | endereço | Consultar registro da carteira |
| `GetBalance` | endereço | Consultar disponível/bloqueado |
| `GetNextNonce` | endereço | Consultar nonce |
| `Transfer` | ID, origem, destino, valor, nonce, assinatura | Transferência assinada |
| `Mint` | ID, destino, valor | Emissão administrativa de laboratório |
| `CreateEscrow` | operação, reserva, pagador, total, pernas JSON, nonce, assinatura | Bloquear o total |
| `CompleteEscrowLeg` | operação, reserva, trecho, passageiro, nonce, assinatura | Pagar uma perna após confirmação do passageiro |
| `RefundEscrow` | operação, reserva, pagador, nonce, assinatura | Reembolsar saldo restante |
| `GetEscrow` | reserva | Consultar escrow e pernas |
| `GetOperation` / `GetTransaction` | operação | Consultar recibo idempotente |
| `GetWalletHistory` | carteira, limite | Consultar versões do estado da carteira |

## Assinaturas

As mensagens assinadas são JSON compactos de estruturas com campos fixos definidos em `contract.go` e reproduzidas em `internal/ledger/signer.go`. Não substituir as estruturas por mapas nem mudar nomes/ordem dos campos sem atualizar os dois lados e os testes.

## Emissão `Mint`

`Mint` é apenas um instrumento de laboratório para dar saldo às carteiras no teste de integração. No pacote atual está restrita ao MSP `Org1MSP`, o que **não é uma governança adequada para produção**: qualquer identidade aceita com aquele MSP pode satisfazer a verificação simples. Não usar em rede real antes de definir política e controle administrativo de emissão.

## Compilar e testar

No WSL2, a partir desta pasta:

```bash
go mod tidy
go test ./... -count=1
go build ./...
```

As dependências precisam ser baixadas do proxy Go. Depois, implante na rede local conforme `docs/testes-fase3.md`.
