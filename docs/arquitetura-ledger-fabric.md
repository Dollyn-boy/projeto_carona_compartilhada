# Arquitetura — VaiJunto e Hyperledger Fabric

## 1. Visão geral

A Fase 3 adiciona um ledger permissionado para registrar estado financeiro compartilhado. A Fase 2 continua responsável por caronas, assentos, busca distribuída e coordenação operacional.

```mermaid
flowchart LR
    C[Cliente VaiJunto] --> R[Servidor Go TCP/JSON]
    R --> U[Casos de uso]
    U --> S[Consórcio e repositórios JSON]
    S <-->|HTTP/REST| P[Servidores das empresas]
    U --> C[Coordenador de reservas] --> L[ledger.Ledger]
    L --> A[Adaptador Fabric]
    A --> G[Fabric Gateway]
    G --> E[Peers / endosso]
    E --> O[Ordering Service]
    O --> B[Blocos do canal]
```

**Estado atual:** o servidor pode criar o Gateway, cofre e serviço financeiro na inicialização. O coordenador usa a interface `ledger.Ledger` para bloquear o escrow entre a preparação e a confirmação operacional, pagar pernas e reembolsar o restante no cancelamento. Os testes automatizados dessa integração usam um ledger falso; a execução com uma rede Fabric real permanece como validação pendente.

## 2. Responsabilidades

| Componente | Responsabilidade atual |
|---|---|
| `internal/rede` | Entrada TCP e despacho de requisições |
| `internal/protocolo` | Mensagens TCP/JSON |
| `internal/casosdeuso` | Fluxos de aplicação e sessão |
| `internal/dominio` | Usuários, caronas, trechos e reservas operacionais |
| `internal/estado` | Persistência local e estados operacionais em JSON |
| `internal/api` | Endpoints REST entre as empresas |
| `internal/consorcio` | Busca distribuída e coordenação operacional |
| `internal/ledger` | Contrato de domínio, valores e assinaturas Ed25519 |
| `internal/ledger/fabric` | Adaptador para o Gateway, consultas e submissões |
| `fabric/chaincode/vaijunto-ledger` | Regras de carteira, transferência e escrow |

O JSON local não deve ser fonte de verdade do saldo. O Fabric não armazena senhas, chaves privadas, informações pessoais ou dados completos das caronas.

## 3. Fluxo financeiro implementado no chaincode

```mermaid
sequenceDiagram
    autonumber
    actor Passageiro
    participant A as Adaptador Go
    participant F as Chaincode Fabric
    participant D as Carteira do motorista

    Passageiro->>A: Solicitar reserva autenticado
    A->>A: Assinar bloqueio com chave no cofre
    A->>F: CreateEscrow(total + pernas + nonce + assinatura)
    F->>F: Validar soma, saldo, assinatura e nonce
    F->>F: Bloquear total no escrow único
    F-->>A: Recibo + TxID
    Passageiro->>A: Confirmar trecho A autenticado
    A->>A: Assinar com chave do passageiro no cofre
    A->>F: CompleteEscrowLeg(reserva, trecho A)
    F->>F: Validar passageiro, nonce e perna
    F->>D: Creditar somente o valor da perna A
    F-->>A: Recibo + saldo restante no escrow
    Passageiro->>A: Confirmar trecho B ou cancelar
    A->>A: Assinar com chave do cofre
    A->>F: CompleteEscrowLeg(...) ou RefundEscrow(...)
```

### Bloqueio

Uma reserva usa um único escrow. Após a solicitação autenticada do passageiro, o serviço assina o total e a lista de pernas usando a chave custodial no cofre. O chaincode valida soma, IDs, carteiras, saldo e nonce antes de bloquear o valor.

### Pagamento por trecho

O passageiro autenticado confirma cada trecho no cliente; o serviço usa a chave custodial correspondente para assinar a operação. A carteira do motorista não é informada como destino livre na requisição: o chaincode obtém o destinatário da perna previamente armazenada. Só aquela perna é paga, e a mesma perna não pode ser paga duas vezes.

### Cancelamento

O passageiro que criou o escrow assina `RefundEscrow`. O restante ainda bloqueado é devolvido integralmente; valores de pernas anteriormente concluídas continuam pagos. Não há multa ou retenção no MVP.

## 4. IDs e recuperação

`IDReserva` é a chave global do escrow. Cada ação financeira tem seu próprio `IDOperacao`, que deve permanecer estável em retries.

O adaptador aguarda o commit do Gateway. Quando a submissão retorna erro/timeout, consulta `GetOperation` pelo mesmo ID. Se não conseguir determinar o resultado, retorna `CommitDesconhecidoError`; o chamador deve reconciliar a operação e não criar um novo ID por tentativa.

## 5. Saga entre JSON e Fabric

A reserva operacional e o escrow são persistidos em sistemas diferentes e não compartilham uma transação ACID. O coordenador implementa uma saga persistida:

1. prepara os assentos nos participantes;
2. obtém preço e carteiras dos motoristas diretamente dos repositórios das empresas;
3. bloqueia o escrow usando o ID global da reserva;
4. confirma as reservas operacionais;
5. paga cada perna após confirmação do passageiro;
6. ao cancelar, registra a intenção, cancela cada participante e reembolsa o saldo restante;
7. retoma etapas pendentes consultando o estado/IDs idempotentes.

O estado da coordenação e os ACKs de cancelamento são armazenados no JSON da empresa coordenadora. O servidor tenta recuperar pendências na inicialização e a cada cinco segundos. Essa recuperação depende da preservação do arquivo da coordenadora e do retorno dos participantes. Os testes locais usam um serviço financeiro falso; o mesmo fluxo ainda precisa ser testado com o Fabric real.

## 6. Identidades

- **Conta local:** login e autorização na empresa.
- **Carteira Ed25519:** endereço global e assinatura financeira do usuário.
- **Certificado MSP:** identidade da organização/aplicação no acesso ao Fabric Gateway.

No MVP local, a carteira é custodial: a chave privada Ed25519 fica em um arquivo AES-GCM protegido por uma chave mestra fornecida no ambiente do servidor. O protocolo TCP nunca recebe a chave privada e o JSON do usuário guarda somente o endereço público. Essa solução simplifica a demonstração, mas coloca a custódia sob responsabilidade da empresa; para produção, deve ser substituída por carteira do usuário, HSM ou serviço de custódia aprovado.

## 7. Topologia de desenvolvimento e alvo

O teste local pode usar `fabric-samples/test-network`. O cliente Gateway real é ativado com `go run -tags fabric ./cmd/servidor`. A rede-alvo do consórcio exige três organizações, peers, canal, políticas de endosso e ordenação distribuída definidos separadamente. Não considerar certificados do test-network ou a sua topologia como configuração de produção.

A hipótese inicial é Raft/CFT. Se o requisito for tolerar participantes maliciosos no consenso, a escolha precisa ser revista; Raft não oferece BFT.
