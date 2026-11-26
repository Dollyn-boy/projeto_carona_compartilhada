# Arquitetura de integração — VaiJunto + Hyperledger Fabric

## 1. Visão geral

A Fase 3 adiciona um ledger permissionado ao sistema existente. A regra principal é **não substituir a Fase 2**: o servidor Go continua gerenciando caronas, assentos, sessões e coordenação operacional. O Fabric passa a manter o estado financeiro compartilhado e os eventos de reputação.

```mermaid
flowchart LR
    C[Cliente VaiJunto] -->|TCP / JSON| R[internal/rede]
    R --> P[internal/protocolo]
    P --> U[internal/casosdeuso]
    U --> S[internal/consorcio + internal/estado]
    S -->|HTTP / REST| O[Outras empresas VaiJunto]
    U --> L[internal/ledger]
    L -->|Fabric Gateway / gRPC| G[Peer Gateway da organização]
    G --> E[Endosso dos peers exigidos]
    E --> Q[Ordering Service Raft]
    Q --> B[Blocos do canal vaijunto]
    B --> PA[Peer OrgA]
    B --> PB[Peer OrgB]
    B --> PC[Peer OrgC]
```

O caminho TCP/REST existente continua sendo usado para busca e disponibilidade. O caminho Gateway/Fabric é usado para saldo, transferência, escrow, pagamento, cancelamento e reputação.

## 2. Responsabilidade de cada componente

| Componente | Responsabilidade | Continua na Fase 3? |
|---|---|---|
| `internal/rede` | Entrada TCP dos clientes e despacho de requisições | Sim, sem mudança conceitual. |
| `internal/protocolo` | Mensagens TCP e DTOs REST | Sim; serão adicionadas mensagens financeiras quando necessário. |
| `internal/casosdeuso` | Fluxos de aplicação e sessão | Sim; passa a orquestrar chamadas ao ledger. |
| `internal/dominio` | Caronas, trechos, reservas e regras operacionais | Sim; não armazenará saldo financeiro. |
| `internal/estado` | Repositório JSON, assentos e estado de recuperação | Sim; receberá estados da saga de integração. |
| `internal/consorcio` | Busca e coordenação operacional entre empresas | Sim; será estendido para coordenar a reserva com o escrow. |
| `internal/ledger` | Interface neutra entre os casos de uso e o serviço de ledger | Novo. |
| `internal/ledger/fabric` | Implementação da interface usando Fabric Gateway Go | Novo, ainda não implementado. |
| `fabric/chaincode/vaijunto-ledger` | Regras financeiras e de reputação executadas no Fabric | Novo, ainda não implementado. |
| `fabric/network` | Configuração da rede, organizações, peers, orderers e canal | Novo, ainda não implementado. |

## 3. Fronteira de dados

### No JSON local de cada empresa

- usuários e autenticação local;
- caronas publicadas e rotas;
- assentos disponíveis;
- reservas operacionais;
- preparação/confirmacão/aborto dos participantes;
- log da coordenação e etapas pendentes da saga.

### No ledger Fabric compartilhado

- endereço e chave pública das carteiras;
- saldo disponível, saldo bloqueado e nonce;
- transferências;
- escrows associados às reservas;
- pernas e destinatários dos pagamentos;
- liquidações, reembolsos e retenções;
- eventos assinados de reputação e ocorrências.

Não duplicar o saldo no JSON. O JSON pode guardar cache/recibo para recuperação, mas o saldo válido é sempre consultado no ledger.

## 4. Fluxo de reserva com escrow

```mermaid
sequenceDiagram
    autonumber
    actor Passageiro
    participant A as Servidor coordenador
    participant B as Servidor empresa B
    participant C as Servidor empresa C
    participant F as Fabric / chaincode

    Passageiro->>A: confirmar reserva (itinerário + assinatura)
    A->>A: Persistir intenção e ID idempotente
    A->>A: Preparar assentos locais
    A->>B: POST /preparar
    B-->>A: PREPARADA
    A->>C: POST /preparar
    C-->>A: PREPARADA
    A->>F: BloquearReserva(total + pernas + assinatura)
    F->>F: Validar assinatura, nonce, saldo e soma das pernas
    F-->>A: Escrow confirmado + TxID
    A->>A: Persistir decisão de confirmar
    A->>B: POST /confirmar
    B-->>A: CONFIRMADA
    A->>C: POST /confirmar
    C-->>A: CONFIRMADA
    A->>A: Persistir coordenação concluída
    A-->>Passageiro: Reserva confirmada
```

Se o bloqueio de crédito falhar definitivamente, o coordenador aborta as preparações de assento. Se a chamada ao Fabric terminar em timeout, o servidor consulta a operação pelo ID idempotente: não pode presumir que a transação falhou. Se o escrow foi confirmado e um peer operacional ficou indisponível, a reserva fica pendente e a recuperação continua tentando confirmar os participantes; não se libera o valor apenas por timeout.

## 5. Fluxo de conclusão e pagamento

```mermaid
sequenceDiagram
    autonumber
    actor MotoristaA as Motorista da perna A
    actor MotoristaB as Motorista da perna B
    participant FA as Aplicação VaiJunto
    participant F as Chaincode Fabric

    MotoristaA->>FA: confirmar conclusão da perna A
    FA->>F: ConfirmarTrechoConcluido(A, assinatura A)
    F->>F: Validar carteira e registrar conclusão A
    F-->>FA: Perna A concluída; escrow permanece bloqueado
    MotoristaB->>FA: confirmar conclusão da perna B
    FA->>F: ConfirmarTrechoConcluido(B, assinatura B)
    F->>F: Validar carteira e registrar conclusão B
    F->>F: Todas as pernas concluídas: liquidar escrow
    F->>F: Creditar todos os motoristas atomicamente
    F-->>FA: Escrow liquidado + TxID
```

A última confirmação dispara a liquidação de todas as pernas em uma transação Fabric. A soma dos créditos deve ser igual ao escrow. A operação é idempotente: repetir uma confirmação não efetua um segundo pagamento.

## 6. Fluxo de cancelamento

O cancelamento terá duas partes coordenadas:

1. a camada operacional cancela a reserva em todas as empresas envolvidas;
2. o chaincode aplica a política única, liberando o reembolso e as retenções a partir do escrow.

Como essas operações não compartilham uma transação ACID, a aplicação persiste a decisão, os participantes, o ID da operação Fabric e as etapas concluídas. A recuperação repete chamadas idempotentes até alcançar um resultado estável. O cancelamento de itinerário distribuído ainda precisa ser implementado na Fase 3.

A fórmula de reembolso/retensão será definida em `docs/decisoes-ledger.md` quando o grupo aprovar os percentuais e prazos; este documento não estabelece valores arbitrários.

## 7. Política de identidade

Há dois níveis de identidade:

| Identidade | Quem representa | Onde é usada |
|---|---|---|
| Conta local VaiJunto | Login e permissões da aplicação numa empresa | JSON local e sessão TCP. |
| Carteira Ed25519 | Usuário global no consórcio | Assinatura de transferência, bloqueio, conclusão, cancelamento e reputação. |
| Certificado MSP Fabric | Empresa/aplicação que acessa a rede | Conexão Gateway, endosso e autorização organizacional. |

A aplicação não deve receber ou armazenar a chave privada de usuário. O servidor usa sua identidade MSP para conectar ao Fabric; a autorização do usuário é comprovada separadamente pela assinatura Ed25519 enviada com a operação.

## 8. Estratégia de recuperação

O ledger Fabric e o JSON local são sistemas separados. A aplicação usará estados persistidos e IDs idempotentes, por exemplo:

```text
PREPARANDO_ASSENTOS
    -> ASSENTOS_PREPARADOS
    -> ESCROW_SOLICITADO
    -> ESCROW_CONFIRMADO
    -> CONFIRMANDO_RESERVAS
    -> CONCLUIDA
```

Estados de erro/retomada devem distinguir pelo menos:

- operação não submetida;
- submissão com resultado desconhecido;
- transação Fabric confirmada e válida;
- transação Fabric confirmada, mas inválida;
- participantes operacionais pendentes;
- compensação financeira pendente.

Não criar uma segunda transação financeira se a primeira pode ter sido confirmada. Consultar o estado pelo ID idempotente ou TxID e continuar a partir do ponto persistido.

## 9. Estrutura de diretórios proposta

```text
projeto_carona_compartilhada/
├── cmd/
│   ├── cliente/
│   └── servidor/
├── internal/
│   ├── api/
│   ├── casosdeuso/
│   ├── clientenet/
│   ├── concorrencia/
│   ├── consorcio/
│   ├── dominio/
│   ├── estado/
│   ├── ledger/
│   │   ├── ledger.go
│   │   └── fabric/              # adaptador Gateway a implementar
│   ├── protocolo/
│   └── rede/
├── fabric/
│   ├── network/                 # configuração da rede Fabric
│   └── chaincode/
│       └── vaijunto-ledger/     # contrato inteligente Go
├── docs/
│   ├── decisoes-ledger.md
│   ├── checklist-fase3.md
│   └── arquitetura-ledger-fabric.md
├── docker/
└── docker-compose.yml
```

## 10. Desenvolvimento mínimo por incrementos

1. Rodar a rede oficial de exemplo sem integrar o VaiJunto.
2. Implantar um chaincode mínimo de carteiras e transferências.
3. Criar o adaptador Gateway Go e fazer uma consulta/transferência a partir da aplicação.
4. Acrescentar escrow e pagamentos após conclusão.
5. Integrar a saga da reserva distribuída e o cancelamento.
6. Acrescentar reputação e testes de recuperação.

Não adicionar Kafka, Ethereum, um blockchain próprio ou um segundo serviço de consenso. Não persistir saldos no JSON como fonte de verdade. Não espalhar chamadas Fabric pelos pacotes de domínio.
