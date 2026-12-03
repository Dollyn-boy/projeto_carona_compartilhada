# Checklist da Fase 3 — Hyperledger Fabric

Legenda: `[x]` implementado e coberto por testes locais; `[~]` implementado no código, mas ainda sem validação com uma rede Fabric real ou com a topologia final; `[ ]` fora do MVP simples ou ainda necessário para produção/consórcio.

Este checklist descreve o pacote entregue. O procedimento reproduzível está em `docs/testes-fase3.md`.

## Etapa 0 — Decisões funcionais do MVP

- [x] Valores do ledger representados por `int64`, em unidades mínimas de VJC (100 unidades mínimas = 1 VJC).
- [x] Um escrow por reserva, com uma perna financeira por trecho.
- [x] O passageiro autoriza a conclusão de cada trecho.
- [x] Cada confirmação paga somente a carteira do motorista vinculada àquela perna.
- [x] Cancelamento devolve o saldo restante, sem multa ou retenção; pernas já pagas permanecem pagas.
- [x] Conversão provisória e configurável: `VAIJUNTO_BRL_POR_VJC_CENTAVOS=100`, isto é, 1 VJC = R$ 1,00 para demonstração local.
- [~] A taxa acima é uma hipótese técnica de teste, não uma decisão econômica aprovada para emissão/resgate real.
- [~] Raft/CFT é hipótese inicial para a rede do consórcio; requer aprovação de governança.

## Etapa 1 — Ambiente Fabric local

- [x] Instruções para usar `fabric-samples/test-network`.
- [~] Cliente Gateway real implementado sob a tag `fabric`.
- [ ] Compilar e executar o cliente Gateway real no ambiente do usuário.
- [ ] Compilar/testar o módulo independente do chaincode no ambiente do usuário.
- [ ] Implantar a versão atualizada do chaincode no `mychannel` e executar o teste de integração.

## Etapa 2 — Rede do consórcio

- [ ] Criar MSPs definitivos para as três organizações.
- [ ] Configurar peers e canal compartilhado para as três empresas.
- [ ] Definir ordering service, política de endosso e governança.
- [ ] Definir certificados, TLS, cópias de segurança e recuperação.
- [ ] Testar transações com peers de organizações distintas e indisponibilidade de nós.

O `test-network` é apenas ambiente de desenvolvimento, não a rede definitiva do consórcio.

## Etapa 3 — Chaincode `vaijunto-ledger`

- [x] Cadastro de carteira com prova de posse Ed25519.
- [x] Endereço derivado por SHA-256 da chave pública.
- [x] Consulta de carteira, saldo e nonce.
- [x] Transferência assinada, nonce e idempotência.
- [x] `Mint` restrito a `Org1MSP` para laboratório.
- [x] Escrow multi-perna e validação da soma dos valores.
- [x] Pagamento incremental após assinatura do passageiro.
- [x] Reembolso do saldo restante sem multa.
- [x] Consulta de operação, escrow e histórico de versões da carteira.
- [~] Compilação, testes e implantação contra Fabric real ainda precisam ser executados no WSL2.
- [ ] Substituir a permissão de `Mint` de laboratório por governança formal de emissão.

## Etapa 4 — Adaptador Fabric Go

- [x] `internal/ledger/fabric` implementa a interface `ledger.Ledger`.
- [x] Cliente Gateway real (tag `fabric`) e stub (tag `!fabric`) separados.
- [x] Consultas, submissões, recibos, IDs idempotentes e reconciliação de timeout implementados.
- [x] Testes do adaptador com Gateway falso.
- [x] Testes gerais da aplicação, detector de corrida, `go vet` e `go build` executados sem Fabric.
- [~] Compilação e integração do Gateway real dependem de baixar as dependências e conectar a uma rede.

## Etapa 5 — Carteiras dos usuários

- [x] Geração de chaves Ed25519, derivação do endereço e assinaturas.
- [x] Cofre local AES-GCM para chaves privadas, com arquivo restrito e chave mestra de ambiente.
- [x] Associação do endereço público ao usuário no repositório local.
- [x] Criação/registro automático da carteira no cadastro/login quando o ledger está habilitado.
- [x] A chave privada não é enviada pelo protocolo TCP nem gravada no JSON de usuários.
- [~] O cofre é custodial no servidor no MVP local; não é custódia distribuída nem solução de produção.
- [ ] Para produção, migrar chaves para dispositivo do usuário, HSM ou serviço de custódia aprovado e planejar recuperação.

## Etapa 6 — Transferências e saldo

- [x] Transferência assinada, saldo disponível/bloqueado e nonce.
- [x] Serialização de operações por carteira no serviço para evitar disputa de nonce.
- [x] Consulta de saldo no menu do passageiro e motorista.
- [~] Transferências e histórico ainda precisam ser validados contra peers Fabric reais.

## Etapa 7 — Escrow integrado à reserva distribuída

- [x] ID global e estável da transação coordenada usado como ID da reserva financeira.
- [x] Dados de preço e carteira do motorista recuperados dos repositórios participantes, não confiados ao cliente.
- [x] Preparação de assentos antes do bloqueio financeiro; confirmação operacional somente após o bloqueio.
- [x] Falha no bloqueio inicia compensação/aborto e consulta por ID estável.
- [x] Estado da coordenação persistido no JSON da empresa coordenadora.
- [x] Recuperação periódica de transações pendentes a cada cinco segundos.
- [~] O fluxo financeiro está integrado por código e testes com ledger falso; falta executar com Fabric real.

## Etapa 8 — Pagamento por trecho

- [x] O menu do passageiro apresenta ID da transação e identificador `empresa/carona/índice` de cada trecho.
- [x] Confirmação autorizada somente pelo passageiro dono da reserva.
- [x] Cada confirmação libera apenas o valor da perna correspondente.
- [x] Repetição usa ID de operação estável e é idempotente.
- [~] Pagamento com Fabric real ainda precisa ser exercitado no test-network.

## Etapa 9 — Cancelamento e recuperação

- [x] O cancelamento global remove os participantes da reserva em todas as empresas.
- [x] Cancelamento é registrado em etapas e cada participante confirma sua remoção.
- [x] O escrow reembolsa apenas o restante bloqueado.
- [x] Cancelamento é idempotente e pode ser retomado após reinício do coordenador.
- [x] Cancelamento bloqueado quando o escrow já foi totalmente liquidado.
- [x] Teste automatizado de falha no reembolso e retomada da saga com serviço financeiro falso.
- [~] Ainda falta validar a recuperação com vários processos reais e rede Fabric real.

## Etapa 10 — Reputação

- [x] Avaliações ficam fora do ledger financeiro do MVP.
- [ ] Implementar módulo de reputação operacional somente se permanecer como exigência acadêmica.

## Etapa 11 — Validação e entrega

- [x] `go test ./... -count=1`.
- [x] `go test -race ./... -count=1`.
- [x] `go vet ./...`.
- [x] `go build ./...`.
- [x] `gofmt` nos arquivos Go alterados.
- [~] `go test -tags fabric`/chaincode e integração real precisam ser executados após baixar dependências e iniciar o test-network.
- [ ] Teste de implantação e recuperação com três processos/organizações reais.

## Critério de conclusão

O pacote entrega um **MVP de aplicação integrado em código**: cadastro de carteira, bloqueio por reserva, pagamento incremental por trecho, cancelamento distribuído com reembolso e recuperação persistente estão ligados ao fluxo da aplicação. Os testes locais aprovados utilizam doubles para não depender de uma rede Fabric.

A **validação do MVP com Hyperledger Fabric real** continua pendente até compilar o cliente/chaincode com as dependências, implantar o chaincode atualizado e executar o teste de integração no `test-network`. A topologia definitiva do consórcio, custódia de produção, governança de emissão e definição econômica de BRL/VJC também não fazem parte desta entrega.
