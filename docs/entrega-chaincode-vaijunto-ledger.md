# Entrega técnica — chaincode `vaijunto-ledger`

## Arquivos

`fabric/chaincode/vaijunto-ledger/chaincode-go/` contém o contrato Go, a derivação de endereço, os testes puros do endereço e o módulo independente do chaincode.

## Operações

| Operação | Comportamento |
|---|---|
| `RegisterWallet` | Cadastro Ed25519 com prova de posse |
| `GetWallet`, `GetBalance`, `GetNextNonce` | Consultas da carteira |
| `Transfer` | Transferência assinada com nonce e idempotência |
| `Mint` | Emissão administrativa provisória para laboratório |
| `CreateEscrow` | Bloqueio de um escrow por reserva com várias pernas |
| `CompleteEscrowLeg` | Pagamento incremental depois da confirmação assinada pelo passageiro |
| `RefundEscrow` | Reembolso integral do restante ainda bloqueado, sem multas |
| `GetEscrow`, `GetOperation`, `GetTransaction` | Consultas de estado/recibo |
| `GetWalletHistory` | Histórico de versões da chave da carteira |

## Regra de pagamento

O passageiro autenticado confirma a conclusão de cada trecho; no MVP custodial, o serviço assina a operação com a chave guardada no cofre. O chaincode identifica a perna dentro do escrow e paga a carteira do motorista previamente associada a ela. A chamada não permite ao passageiro escolher outro destinatário. A repetição com o mesmo ID e payload retorna o recibo existente. Um trecho concluído não pode ser pago novamente com um novo ID.

No cancelamento, o passageiro autenticado solicita o reembolso e o serviço assina com a chave do cofre. O saldo ainda bloqueado retorna integralmente ao passageiro; os valores de trechos já pagos continuam com os motoristas.

## Valores

O ledger recebe inteiros em unidades mínimas de VJC (100 unidades mínimas = 1 VJC). Para o MVP local, a taxa configurável padrão é 100 centavos de real por VJC (`VAIJUNTO_BRL_POR_VJC_CENTAVOS=100`, equivalente a 1 VJC = R$ 1,00). É uma hipótese de demonstração, não uma regra econômica aprovada.

## Estado de validação

O código do chaincode e o teste de derivação de endereço estão presentes. Neste ambiente, não foi possível baixar `fabric-contract-api-go` de `proxy.golang.org` por falha de DNS, portanto o módulo do chaincode **ainda precisa ser compilado e testado no WSL2**. O roteiro está em `docs/testes-fase3.md`.

O cliente Fabric Gateway real usa a tag de build `fabric` no módulo principal. O teste de integração do adaptador também exige essa tag e uma rede local ativa.

## Limitações conhecidas

- `Mint` está restrita ao MSP Org1 apenas como controle provisório de laboratório.
- A taxa BRL/VJC usada no MVP é hipótese local; emissão inicial e resgate por reais não estão definidos.
- O cofre de chaves é custodial e local, adequado somente para demonstração.
- O fluxo de saga entre JSON operacional e Fabric está integrado em código, mas ainda precisa ser testado com Fabric real.
- A topologia definitiva de três organizações e sua política de endosso ainda não foram implantadas.
- Avaliações/reputação não fazem parte do ledger financeiro deste MVP.
