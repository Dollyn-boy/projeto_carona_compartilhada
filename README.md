# VaiJunto — Consórcio de Caronas com Hyperledger Fabric

Projeto acadêmico de caronas compartilhadas com três empresas independentes. Cada empresa mantém seu servidor Go, seus dados operacionais e sua reputação local. O estado financeiro compartilhado é registrado no Hyperledger Fabric.

## Arquitetura da Fase 3

```text
Computador A                         Computador B                         Computador C
┌────────────────────────┐          ┌────────────────────────┐          ┌────────────────────────┐
│ Servidor Go — A        │          │ Servidor Go — B        │          │ Servidor Go — C        │
│ Peer OrgA              │◄────────►│ Peer OrgB              │◄────────►│ Peer OrgC              │
│ Orderer A (Raft)       │◄────────►│ Orderer B (Raft)       │◄────────►│ Orderer C (Raft)       │
│ JSON + reputacao.json  │          │ JSON + reputacao.json  │          │ JSON + reputacao.json  │
└────────────────────────┘          └────────────────────────┘          └────────────────────────┘
                   └──────────────────── canal Fabric `vaijunto` ────────────────────┘
```

- **Três organizações de peers:** `OrgAMSP`, `OrgBMSP` e `OrgCMSP`, uma por empresa.
- **Três organizações de orderers:** `OrdererAMSP`, `OrdererBMSP` e `OrdererCMSP`, com um orderer por computador.
- **Consenso Raft:** três orderers exigem quorum de dois; uma falha de orderer é tolerada.
- **Política de endosso:** `OutOf(2, OrgAMSP.peer, OrgBMSP.peer, OrgCMSP.peer)`. Uma transação financeira pode ser endossada por quaisquer dois peers.
- **Failover Gateway:** o servidor tenta seu peer local e, se ele estiver indisponível, usa peers parceiros configurados como alternativos.
- **Ledger guard:** um contêiner auxiliar verifica periodicamente uma cópia do block store; se detectar hash de bloco inválido, interrompe o peer local para isolá-lo. O quorum dos outros dois peers/orderers pode manter a rede ativa.

O modo de três computadores é o alvo da apresentação. Há também um Compose local com seis containers Fabric (três peers e três orderers) para desenvolvimento rápido; esse modo não comprova o requisito de computadores distintos.

## Regras financeiras implementadas

1. A reserva distribuída é preparada nas empresas participantes.
2. O valor total do itinerário é bloqueado em **um único escrow** no Fabric, com uma perna financeira por trecho.
3. O passageiro confirma cada trecho. As confirmações intermediárias apenas marcam as pernas como concluídas; **nenhum motorista recebe antes da última confirmação**.
4. Na confirmação da última perna, o chaincode credita todas as carteiras de motoristas na **mesma transação Fabric**. A liquidação é conjunta e atômica: todas as escritas são confirmadas ou nenhuma é.
5. Se a reserva for cancelada antes da liquidação conjunta, o valor integral ainda bloqueado retorna ao passageiro. Não há multa nem retenção no MVP.
6. O crédito é direcionado diretamente à carteira de cada motorista, conforme a decisão funcional do grupo.

Valores financeiros usam `int64` em unidades mínimas de VJC. A taxa de demonstração `VAIJUNTO_BRL_POR_VJC_CENTAVOS=100` representa 1 VJC = R$ 1,00 e é configurável; não é uma taxa de conversão econômica real.

## Reputação fora da blockchain

Avaliações, ausências, cancelamentos tardios e denúncias são armazenados em arquivos JSON separados (`reputacao.json`) em cada empresa e replicados por HTTP entre os três servidores. Não existe banco de reputação central compartilhado e nenhum desses dados é gravado no chaincode.

A implementação é um registro append-only no nível da aplicação, com IDs idempotentes e encadeamento SHA-256 para detectar alterações simples. Como permanece fora da blockchain, o administrador de uma máquina ainda controla o próprio arquivo e poderia reescrevê-lo integralmente; portanto, não se deve afirmar que a reputação possui a mesma garantia de imutabilidade do ledger financeiro. A comunicação entre servidores também deve receber TLS/autenticação forte antes de uso fora de laboratório.

## Pré-requisitos

- Ubuntu 22.04/24.04 (WSL2 para desenvolvimento) ou Linux nos computadores do laboratório.
- Docker Engine e Docker Compose v2.
- Go 1.23 ou superior para executar os testes sem o Gateway real.
- Binários Fabric 2.5.16 (`cryptogen`, `configtxgen`, `peer`, `osnadmin`) ou imagem oficial `hyperledger/fabric-tools:2.5.16`.
- Rede IP entre os três computadores, com IPs fixos ou reservas DHCP.

## Executar testes Go sem Fabric

Na raiz do projeto:

```bash
go test ./... -count=1
go test -race ./... -count=1
go vet ./...
go build ./...
```

Esses comandos validam a aplicação e testes com ledger/Gateway simulados. Eles não substituem a execução real da rede.

## Preparar a topologia distribuída (uma única máquina de preparação)

A geração de certificados deve ocorrer uma única vez. Não gere identidades ou bloco de canal separadamente em cada computador.

```bash
cd fabric/network
./scripts/prepare-network.sh
./scripts/export-company-bundles.sh
```

O resultado fica em `fabric/network/company-bundles/empresa-a`, `empresa-b` e `empresa-c`. Cada pacote contém as credenciais privadas somente da respectiva empresa, certificados TLS públicos dos parceiros, bloco do canal, Compose e scripts.

**Distribua cada bundle por canal seguro somente ao computador da empresa correspondente.** Não envie os três bundles juntos e não versione os bundles no Git. Em cada computador, copie o conteúdo de seu bundle para `fabric/network/` do clone do projeto. O bundle é sensível porque contém chaves privadas MSP e TLS.

### Configurar uma empresa

Em cada computador, copie o exemplo da empresa correspondente:

```bash
cd fabric/network
# O bundle recebido já contém .env.company.example específico da empresa.
cp .env.company.example .env.company
```

Edite `.env.company` e substitua os três IPs pelos IPs reais. Gere uma chave mestra custodial exclusiva para a empresa:

```bash
openssl rand -hex 32
```

Cole o resultado em `VAIJUNTO_WALLET_MASTER_KEY`. Guarde a chave: ela deve continuar igual enquanto o volume com `carteiras.enc` for reutilizado.

Libere no firewall da LAN:

| Porta | Componente | Direção |
|---:|---|---|
| 7050/TCP | Orderer | Entre os três computadores |
| 9443/TCP | API administrativa do orderer | Administração/ingresso inicial |
| 7051/TCP | Peer Gateway e Gossip | Entre os três computadores e clientes Gateway |
| 8080/TCP | Servidor TCP VaiJunto | Clientes |
| 8085/TCP | REST entre empresas e reputação | Entre empresas |

O peer também usa o socket Docker local para iniciar containers de chaincode. Não exponha o socket Docker pela rede.

### Subir os nós em cada computador

Execute em cada máquina depois que os bundles e o `.env.company` estiverem no lugar:

```bash
cd fabric/network
./scripts/start-company.sh
```

O script inicia exatamente um peer, um orderer, o servidor da empresa e o monitor de integridade. Os três orderers participam do canal `vaijunto`. Confira:

```bash
docker compose --env-file .env.company -f docker-compose-company.yaml ps
docker logs -f peer0.org-a.vaijunto.local
```

No segundo comando, troque o nome do peer conforme a empresa.

### Empacotar, instalar e aprovar o chaincode

Em uma máquina com o clone do projeto completo, gere um pacote idêntico para as três empresas:

```bash
cd fabric/network
./scripts/package-chaincode.sh
```

Copie o mesmo arquivo `channel-artifacts/vaijunto-ledger.tar.gz` para:

```text
company-data/empresa-a/channel-artifacts/vaijunto-ledger.tar.gz
company-data/empresa-b/channel-artifacts/vaijunto-ledger.tar.gz
company-data/empresa-c/channel-artifacts/vaijunto-ledger.tar.gz
```

Em cada computador, rode:

```bash
./scripts/install-approve-chaincode-company.sh
```

Depois que as três organizações tiverem aprovado, execute em um dos computadores:

```bash
./scripts/commit-chaincode-company.sh
```

Por padrão, o commit consulta os três peers, portanto os três devem estar acessíveis durante a primeira implantação. O script de instalação/aprovação pode apontar outro orderer saudável por meio de `ORDERER_TARGET=orderer-b.vaijunto.local`, por exemplo.

### Iniciar um cliente

Em qualquer computador com acesso ao servidor TCP:

```bash
go run ./cmd/cliente -servidor 192.168.1.10:8080
```

Substitua o IP pela máquina da empresa desejada. O cliente deve falar com a interface de sua própria empresa.

## Cenário de teste da liquidação conjunta

1. Crie um passageiro e motoristas nas três empresas; publique três caronas que formem um itinerário A→B→C.
2. Confirme a reserva. Consulte o escrow e o saldo: o total deve ficar bloqueado, sem creditar os motoristas.
3. Confirme somente o primeiro trecho. O escrow deve aparecer como `PARTIALLY_CONFIRMED`, mas o saldo de todos os motoristas deve permanecer inalterado.
4. Confirme o segundo trecho. O mesmo comportamento deve ocorrer.
5. Confirme o último trecho. O escrow deve mudar para `SETTLED`, o saldo bloqueado do passageiro deve zerar e todos os motoristas devem receber os respectivos valores na mesma transação (`PagamentoTxID` igual nas pernas liquidadas).
6. Crie outra reserva e cancele antes da última confirmação. Todo o valor do escrow deve retornar ao passageiro; nenhum motorista deve ter recebido.
7. Tente repetir a última confirmação ou cancelar escrow liquidado. A operação deve ser rejeitada ou retornar o mesmo recibo idempotente, sem crédito duplicado.

## Testar tolerância a falhas

### Peer indisponível

```bash
docker stop peer0.org-a.vaijunto.local
```

Envie uma consulta/operação pela empresa A. O Gateway do servidor A deve tentar os peers alternativos e a política de endosso deve permitir a operação com B e C. Depois:

```bash
docker start peer0.org-a.vaijunto.local
```

O peer que ficou offline recupera os blocos pela rede Fabric/Gossip.

### Orderer indisponível

```bash
docker stop orderer-a
```

Com B e C ativos, o cluster Raft mantém quorum 2/3. Novas escritas devem continuar. Religue com `docker start orderer-a`.

### Adulteração do block store local

O serviço `ledger-guard` faz cópia consistente do block store e executa `ledgerutil verify` periodicamente. Quando encontra hashes incompatíveis, para o peer local para isolá-lo; os outros dois peers permanecem disponíveis. Consulte:

```bash
docker logs -f ledger-guard-a
```

O monitor pausa o peer brevemente durante a cópia. Ele usa o socket Docker do host para parar o container detectado como divergente; por isso é uma ferramenta de demonstração, com privilégio elevado, e deve ser removida/endurecida antes de produção. A verificação cobre a cadeia de blocos, não garante integridade de todos os bancos de estado ou de arquivos da aplicação.

Para conferir manualmente uma cópia do ledger:

```bash
./scripts/verify-peer-ledger.sh
```

O `ledgerutil verify` detecta divergências nos hashes de blocos; a documentação do Fabric recomenda executá-lo sobre uma cópia do block store. Veja [ledgerutil](https://hyperledger-fabric.readthedocs.io/en/release-2.5/commands/ledgerutil.html).

### Orderer quorum perdido

Pare dois orderers. Novas operações de escrita devem parar por falta de maioria. Isso é esperado; um cluster Raft com três nós tolera uma falha, não duas.

## Desenvolvimento local com seis containers

Para subir os três peers e três orderers numa única máquina, gere as identidades/bloco como acima e execute:

```bash
cd fabric/network
./scripts/network-up.sh
```

Esse Compose é útil para depuração, mas não comprova que os nós estão em computadores separados. Para desligar sem apagar dados:

```bash
./scripts/network-down.sh
```

`network-clean.sh` apaga ledger e identidades; use somente quando quiser recriar uma rede vazia.

## Reputação federada fora do Fabric

Cada servidor mantém `reputacao.json` em seu próprio volume. Eventos de avaliação, ausência no embarque, cancelamento tardio e denúncia são replicados pelos endpoints REST `/v1/reputacao`. Não existe banco central. O cliente só pode registrar um evento referente a outro participante da reserva; avaliações são liberadas depois que o escrow está liquidado. Ausências/denúncias são relatos enviados pelos usuários, não uma decisão automática de culpa.

## Limitações do MVP

- Raft tolera falhas por parada, não orderers bizantinos. A rede está preparada para falha de um dos três orderers.
- O monitor de integridade detecta alteração de hash no block store e isola o peer; não é um mecanismo geral de segurança contra administrador malicioso com controle total do host.
- O cofre de carteiras é custodial e a chave mestra pertence ao operador da empresa.
- A conversão BRL/VJC é apenas de demonstração; não existe integração bancária ou resgate em reais.
- A reputação é replicada por HTTP simples e arquivo local. Ela não possui imutabilidade equivalente ao Fabric; autenticação TLS/mTLS e política formal de contestação são evolução necessária.
- Os testes Go sem tag `fabric` usam Gateway falso. A validação de rede real exige executar os scripts em computadores com Docker, imagens Fabric e dependências Go disponíveis.

## Documentação

- `fabric/network/README.md`: topologia, bundles e comandos Fabric.
- `docs/testes-fase3.md`: roteiro de execução, liquidação conjunta e testes de falha.
- `docs/decisoes-ledger.md`: regras financeiras e decisões explícitas do MVP.
- `docs/arquitetura-ledger-fabric.md`: componentes, consenso e fluxo financeiro.
- `docs/checklist-fase3.md`: correspondência entre barema e implementação.
- `docs/guia-apresentacao-fase3.md`: roteiro de demonstração.
