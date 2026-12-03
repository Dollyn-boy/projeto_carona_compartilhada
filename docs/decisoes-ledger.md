# Decisões do ledger do VaiJunto

**Status:** MVP financeiro integrado em código; validação com Fabric real e decisões de produção ainda pendentes.

Este documento registra o comportamento implementado no chaincode, no adaptador e no fluxo de reservas, além das limitações da demonstração local.

## 1. Objetivo e fronteira

O Hyperledger Fabric mantém o estado financeiro compartilhado entre as empresas: carteiras, saldos, transferências, valores bloqueados em reservas, pagamentos por trecho, reembolsos e histórico técnico das alterações de carteira.

A aplicação VaiJunto continua responsável por usuários, autenticação local, caronas, assentos, busca distribuída e coordenação operacional. O JSON local **não é a fonte oficial de saldo**. O saldo válido é o consultado no ledger.

O projeto usa uma blockchain permissionada do Fabric. Não implementa mineração, Proof of Work, rede P2P própria nem blockchain própria.

## 2. Tecnologias e pressupostos

| Item | Escolha do MVP |
|---|---|
| Plataforma | Hyperledger Fabric |
| Contrato | Chaincode Go (`vaijunto-ledger`) |
| Cliente | Fabric Gateway para Go |
| Canal de desenvolvimento | `mychannel` no test-network |
| Rede-alvo | Três organizações do consórcio, ainda não implantada neste pacote |
| Ordenação-alvo | Raft/CFT, sujeito à aprovação da hipótese de confiança |
| Assinatura dos usuários | Ed25519 |
| Unidade monetária no ledger | Inteiro `int64`, em unidades mínimas de VJC |
| Unidade | 1 VJC = 100 unidades mínimas |

O Raft tolera falhas de parada, não participantes maliciosos no consenso. Não deve ser descrito como BFT. A rede `test-network` oficial serve para desenvolvimento; não representa a topologia final de três empresas. Veja a documentação oficial: [Fabric test network](https://hyperledger-fabric.readthedocs.io/en/latest/test_network.html) e [ordering service](https://hyperledger-fabric.readthedocs.io/en/latest/orderer/ordering_service.html).

O módulo principal usa Go 1.23.0 ou superior. A integração real com o SDK é compilada com a tag `fabric`; sem essa tag, o stub permite compilar e testar o restante do projeto sem iniciar uma rede Fabric.

## 3. Carteiras e identidade

O endereço é calculado de forma determinística:

```text
vjc_ + hex(SHA-256(chave pública Ed25519 de 32 bytes))
```

O cadastro exige prova de posse: o usuário assina o payload de registro com a chave privada correspondente. Transferências, bloqueio de reserva, confirmação de trecho e reembolso também exigem assinatura Ed25519 e nonce da carteira autorizadora.

Há duas identidades distintas:

- **Carteira Ed25519:** identifica o usuário e autoriza operações financeiras.
- **Identidade MSP do Fabric:** identifica a organização/aplicação que acessa a rede pelo Gateway.

O pacote `internal/ledger` gera chaves, deriva endereços e assina operações. No MVP local, a chave privada é custodial: fica em um arquivo protegido por AES-GCM (`WalletVault`), cuja chave mestra vem de `VAIJUNTO_WALLET_MASTER_KEY`. O servidor associa o endereço público ao usuário local e nunca envia a chave privada pelo protocolo TCP nem a grava no JSON operacional. Essa é uma solução simples para demonstração, não uma custódia pronta para produção: a empresa que executa o servidor controla as chaves e deve proteger a chave mestra e os backups. Para produção, aprovar um modelo de custódia (carteira do usuário, HSM ou serviço especializado).

## 4. Valores e conversão

O chaincode recebe somente inteiros. `ledger.Quantia` representa unidades mínimas de VJC; por exemplo, `1235` representa `12,35 VJC`.

O domínio operacional representa o preço em reais. Para permitir testes ponta a ponta, o MVP usa uma hipótese explícita e configurável: `VAIJUNTO_BRL_POR_VJC_CENTAVOS=100`, ou seja, 100 centavos de real por VJC (1 VJC = R$ 1,00). O serviço converte os preços para unidades inteiras com arredondamento controlado; não envia `float64` ao ledger. Essa taxa é apenas de demonstração, não uma decisão econômica aprovada nem uma promessa de resgate por reais. O crédito inicial padrão é zero; em laboratório, pode ser ativado por `VAIJUNTO_LEDGER_CREDITO_INICIAL`.

`Mint` existe apenas para testes locais e exige identidade do MSP `Org1MSP`. Essa restrição por MSP é provisória e não equivale a uma política de tesouraria de produção. Antes de usar numa rede de consórcio, definir a emissão inicial e sua governança formal, ou substituir `Mint` por uma inicialização única e protegida.

## 5. Modelo financeiro

Uma reserva possui **um único escrow** e uma lista de pernas financeiras. Cada perna identifica:

- `IDTrecho`;
- empresa responsável;
- carteira do motorista que receberá o pagamento;
- valor inteiro em unidades mínimas de VJC;
- estado de conclusão e TxID do pagamento.

O chaincode valida que a soma dos valores das pernas corresponde ao total do escrow, que os trechos não estão repetidos, que as carteiras dos motoristas existem e que o passageiro possui saldo disponível.

### 5.1 Bloqueio

`CreateEscrow` move o total do saldo disponível do passageiro para o saldo bloqueado. A aplicação monta a assinatura com a chave custodial após a solicitação autenticada. Nenhum motorista recebe nesse momento.

### 5.2 Pagamento incremental por trecho

Quando o passageiro autenticado confirma que um trecho foi concluído pelo cliente TCP, o serviço financeiro recupera a credencial no cofre local e assina `CompleteEscrowLeg` com a carteira do passageiro. A chave privada não sai do servidor. O chaincode:

1. confere que a carteira autorizadora é o passageiro que criou o escrow;
2. confere nonce e assinatura;
3. localiza a perna pelo `IDTrecho` dentro do escrow;
4. credita somente o valor daquela perna à carteira de motorista já registrada;
5. reduz o saldo bloqueado do passageiro e o restante do escrow;
6. registra a operação de forma idempotente.

O passageiro não escolhe o destinatário na chamada de conclusão. O destino é o motorista gravado na perna durante o bloqueio. Cada perna só pode ser paga uma vez. Ao concluir todas as pernas, o estado passa para `SETTLED`; antes disso fica `LOCKED` ou `PARTIALLY_SETTLED`.

O motorista não assina a confirmação no MVP atual. A confirmação financeira é uma autorização explícita do passageiro autenticado. O comando **Confirmar trecho concluído** no cliente já aciona o serviço financeiro, que assina e envia a operação ao ledger. A confirmação é manual pelo passageiro; não há detecção automática de chegada/geolocalização.

### 5.3 Cancelamento e reembolso

`RefundEscrow` só pode ser solicitado pelo passageiro autenticado que criou o escrow; o serviço assina com a chave custodial e devolve **todo o saldo que ainda estiver bloqueado**. Pernas já concluídas e pagas permanecem pagas. Não há multa, retenção ou penalidade financeira no MVP.

O reembolso não pode ser repetido para gerar crédito adicional. Um escrow totalmente liquidado não pode ser reembolsado. O coordenador registra a intenção de cancelamento, remove a reserva em cada participante, persiste os ACKs e, ao final, reembolsa o saldo restante. A recuperação repete somente as etapas pendentes.

## 6. Integridade, assinatura e idempotência

As operações assinadas usam JSON determinístico com estruturas de campos fixas. Os nonces são sequenciais por carteira e são incrementados nas operações autorizadas daquela carteira. O chaincode protege contra overflow de saldos e de nonce.

Cada operação de escrita recebe `IDOperacao` estável. O mesmo ID com o mesmo tipo e payload retorna o registro existente; o mesmo ID associado a conteúdo diferente é rejeitado. Em timeout, o adaptador consulta `GetOperation` antes de orientar uma nova tentativa. Se não consegue determinar o resultado, retorna `CommitDesconhecidoError`; o chamador deve preservar o mesmo ID e reconciliar o estado antes de tentar outra operação.

Os timestamps de histórico usam o timestamp da proposta Fabric. Se ele estiver ausente, o chaincode rejeita a operação em vez de usar relógio local, evitando resultados diferentes entre peers.

## 7. Operações implementadas no chaincode

| Função | Finalidade |
|---|---|
| `RegisterWallet` | Cadastro com prova de posse Ed25519 |
| `GetWallet` | Consulta da carteira |
| `GetBalance` | Consulta de saldo disponível e bloqueado |
| `GetNextNonce` | Consulta do próximo nonce |
| `Transfer` | Transferência assinada e idempotente |
| `Mint` | Emissão administrativa de laboratório/testes |
| `CreateEscrow` | Bloqueio de uma reserva com múltiplas pernas |
| `CompleteEscrowLeg` | Pagamento de uma perna após assinatura do passageiro |
| `RefundEscrow` | Reembolso do restante não pago |
| `GetEscrow` | Consulta de escrow e pernas |
| `GetOperation` / `GetTransaction` | Consulta do resultado idempotente |
| `GetWalletHistory` | Histórico de versões do estado de uma carteira |

`GetWalletHistory` é um histórico de versões do registro da carteira, não um extrato bancário completo com contrapartes e descrições de cada transação.

## 8. Integração com a Fase 2: situação atual

A integração completa deve usar uma saga persistida, pois o JSON operacional e o Fabric não compartilham uma transação ACID. O fluxo planejado é:

1. preparar os assentos nas empresas participantes;
2. após a confirmação do passageiro autenticado, o serviço financeiro assina o bloqueio usando a chave custodial do passageiro;
3. bloquear no Fabric o total e as pernas da reserva;
4. persistir o TxID e confirmar as reservas operacionais;
5. ao passageiro confirmar cada trecho, pagar a perna correspondente;
6. em cancelamento, cancelar a reserva operacional e devolver o saldo financeiro restante;
7. recuperar operações pendentes consultando os IDs idempotentes.

O fluxo está ligado ao coordenador da aplicação. Quando `VAIJUNTO_LEDGER_ENABLED=1`, `cmd/servidor` inicializa o cliente Gateway uma vez, cria o cofre e injeta o serviço financeiro no coordenador. No cadastro/login, o usuário recebe uma carteira registrada; o endereço público fica associado ao usuário no JSON. A reserva preparada obtém preço e carteiras dos motoristas nos repositórios participantes, converte os valores para unidades inteiras e bloqueia um escrow antes da confirmação operacional. O serviço assina as operações pelo cofre custodial após comandos de usuários autenticados. O teste automatizado dessa integração usa ledger falso; ainda é necessário validar com o Fabric real.

## 9. Arquitetura do código

```text
internal/ledger/
  ledger.go                 # interface e DTOs sem dependência Fabric
  signer.go                 # geração/derivação/assinatura Ed25519
  signer_test.go            # vetores/serialização das assinaturas
  fabric/
    fabric_ledger.go         # adapter que implementa ledger.Ledger
    fabric_ledger_test.go    # testes com Gateway falso
    client.go                # Gateway real; build tag fabric
    client_stub.go           # stub; build tag !fabric
    ledger_integration_test.go # teste de rede; build tag fabric

fabric/chaincode/vaijunto-ledger/chaincode-go/
  contract.go
  wallet.go
  wallet_test.go
  main.go
```

O Gateway deve ser criado uma vez no processo, reutilizado pelo adaptador e fechado no encerramento do servidor. Não abrir uma conexão por transação.

## 10. Hipóteses e limites do MVP

- reputação/avaliações on-chain: fora do ledger financeiro;
- resgate ou conversão de VJC por reais: não implementado;
- a taxa 1 VJC = R$ 1,00 é só hipótese configurável para teste;
- `Mint` e crédito inicial são restritos a laboratório;
- o cofre AES-GCM é custodial no servidor e não substitui uma carteira do usuário;
- a comunicação REST entre empresas ainda exige autenticação e TLS adequados antes de ser exposta fora de uma rede de desenvolvimento;
- a rede definitiva de três organizações, política de endosso e governança ainda não estão implantadas;
- não há consenso BFT nem Proof of Work.

## 11. Pendências para uma implantação de produção

1. Aprovar taxa, resgate, arredondamento e governança de emissão/distribuição de VJC.
2. Substituir ou formalizar a custódia de chaves e o procedimento de recuperação/backup.
3. Baixar dependências, compilar o chaincode e o Gateway real no WSL2 e executar os testes em `test-network`.
4. Validar a saga com Fabric real, múltiplos processos, falha de peer e reinício dos servidores.
5. Criar topologia de três organizações, identidades MSP, TLS, política de endosso e backup.
6. Autenticar e proteger criptograficamente as chamadas REST entre as empresas.

## 12. Referências

- [Hyperledger Fabric documentation](https://hyperledger-fabric.readthedocs.io/en/latest/)
- [Fabric Gateway](https://hyperledger-fabric.readthedocs.io/en/latest/gateway.html)
- [Fabric Gateway Go SDK](https://github.com/hyperledger/fabric-gateway)
- [Fabric test network](https://hyperledger-fabric.readthedocs.io/en/latest/test_network.html)
- [Fabric ordering service](https://hyperledger-fabric.readthedocs.io/en/latest/orderer/ordering_service.html)
