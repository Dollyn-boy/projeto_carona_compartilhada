# Decisões do ledger do VaiJunto

**Status:** arquitetura inicial definida para a Fase 3.  
**Implementação:** ainda não iniciada. Este documento orienta a implementação e deve ser atualizado quando as decisões marcadas como pendentes forem aprovadas.

## 1. Objetivo e escopo

O ledger será a camada compartilhada de confiança entre as empresas do VaiJunto. Ele deverá registrar saldos, transferências, valores bloqueados em reservas, pagamentos aos motoristas, reembolsos/retenções e eventos de reputação.

A implementação será baseada no **Hyperledger Fabric**, uma blockchain permissionada. O projeto não implementará sua própria rede P2P, estrutura de blocos, mineração, Prova de Trabalho ou mecanismo de consenso.

A Fase 2 continuará responsável por:

- cadastro e autenticação local dos usuários;
- publicação de caronas e disponibilidade de assentos;
- busca distribuída de trechos;
- preparação, confirmação e recuperação das reservas operacionais entre empresas;
- persistência local das caronas e reservas em JSON.

O Fabric será responsável somente pelo estado financeiro compartilhado e pelos registros de reputação. A capacidade dos veículos e os dados operacionais das caronas não serão migrados para a blockchain.

## 2. Tecnologia escolhida

| Decisão | Escolha inicial | Motivo |
|---|---|---|
| Plataforma | Hyperledger Fabric | Rede permissionada apropriada para um consórcio de empresas identificadas. |
| Contrato inteligente | Chaincode em Go | Mantém a linguagem principal do projeto. |
| Cliente da aplicação | Fabric Gateway para Go | Evita implementar manualmente o fluxo de propostas, endossos, submissão e confirmação. |
| Canal | Um canal compartilhado `vaijunto` | Todas as empresas participantes consultam o mesmo estado financeiro. |
| Consenso de ordenação | Raft com três orderers | Menor complexidade operacional que BFT e tolerância à falha de um orderer em um cluster de três nós. |
| Modelo de saldo | Contas (account-based) | Saldos e bloqueios por carteira são mais simples de integrar ao fluxo de pagamentos do VaiJunto. |
| Assinatura de usuário | Ed25519 | Mantém a decisão de identidade financeira já registrada em `docs/ledge-regras.md`. |

O Fabric Gateway é disponibilizado pelos peers a partir do Fabric 2.4 e possui API cliente oficial em Go. O Gateway executa o fluxo de endosso, submissão e acompanhamento do commit, simplificando o cliente da aplicação. Consulte a [documentação do Fabric Gateway](https://hyperledger-fabric.readthedocs.io/en/latest/gateway.html) e o [cliente Gateway para Go](https://github.com/hyperledger/fabric-gateway).

### 2.1 Limite importante do Raft

Raft é **CFT** (*Crash Fault Tolerant*): trata falhas como queda ou indisponibilidade de nós, mas não garante tolerância a participantes que agem maliciosamente. Com três orderers, o cluster precisa de maioria de dois e pode continuar operando se um deles ficar indisponível.

Essa é uma hipótese de confiança adotada para manter a primeira implementação simples. Se o requisito do projeto exigir tolerância a empresas que tentem adulterar deliberadamente o consenso, será necessário reavaliar o serviço de ordenação BFT do Fabric (SmartBFT), disponível na linha 3.x, e sua topologia. Não se deve apresentar Raft como consenso bizantino.

A escolha de Fabric também substitui a antiga proposta de Prova de Trabalho registrada no documento legado. O projeto não reproduzirá o algoritmo de mineração do Bitcoin. Se a avaliação acadêmica exigir especificamente implementar PoW, essa decisão precisa ser revista antes de iniciar o código.

Referência: [serviço de ordenação do Fabric](https://hyperledger-fabric.readthedocs.io/en/latest/orderer/ordering_service.html).

## 3. Topologia da rede

A rede lógica terá:

- organizações `OrgA`, `OrgB` e `OrgC`, correspondentes às empresas A, B e C;
- um peer por organização, cada um mantendo uma cópia do ledger;
- um canal comum chamado `vaijunto`;
- três nós orderer em um serviço de ordenação Raft, distribuídos em máquinas/infraestrutura do consórcio;
- um chaincode chamado `vaijunto-ledger` instalado e aprovado pelas organizações participantes.

**Peer e orderer são serviços diferentes.** Um peer mantém o ledger, executa chaincode para endosso e valida blocos. Um orderer ordena transações e forma blocos. Eles podem estar em containers separados e não devem ser confundidos com os três servidores TCP/REST já existentes.

A topologia lógica pretendida é:

```text
Empresa A                         Empresa B                         Empresa C
Servidor Go                       Servidor Go                       Servidor Go
Peer OrgA                         Peer OrgB                         Peer OrgC
     \                                |                                /
      \________________ canal vaijunto _______________________________/
                                |
                     Serviço de ordenação Raft
                       Orderer 1 / 2 / 3
```

Para desenvolvimento inicial, será usado o `test-network` oficial do Fabric para validar o fluxo com o menor ambiente possível. Depois, a rede será adaptada para as três organizações do VaiJunto. O `test-network` é ambiente de desenvolvimento, não configuração de produção.

### 3.1 Endosso das transações

Como política inicial para operações que alteram saldos, escrow, pagamentos, cancelamentos e reputação, exigir endosso de **duas das três organizações**. A política será equivalente a:

```text
OutOf(2, 'OrgA.peer', 'OrgB.peer', 'OrgC.peer')
```

Os identificadores definitivos dependem dos MSP IDs usados na configuração da rede. Consultas de leitura não precisam alterar o ledger. O endosso 2-de-3 e o consenso Raft são mecanismos diferentes: o primeiro exige validação de organizações; o segundo ordena as transações.

Essa política aumenta a confiança entre empresas, mas exige que pelo menos dois peers estejam disponíveis para endossar uma escrita. Se isso prejudicar a disponibilidade dos testes, a política deve ser reavaliada conscientemente, não removida silenciosamente.

## 4. Moeda e representação dos valores

- Nome: **VJcoin**.
- Símbolo interno: `VJC`.
- Unidade mínima: um centésimo de VJC.
- Conversão: `1 VJC = 100 unidades mínimas`.
- Tipo numérico: inteiro de 64 bits (`int64`), nunca `float32` ou `float64` para armazenar ou calcular dinheiro.

Exemplo: `12,35 VJC` será armazenado como `1235` unidades mínimas.

O valor inicial de cada carteira será definido na inicialização do ledger. A emissão posterior de novos VJC ficará desabilitada na primeira versão. Não haverá função pública de cunhagem de moedas. A distribuição inicial será uma operação administrativa de inicialização do chaincode, executada uma única vez, registrada no ledger e protegida por identidade administrativa do consórcio.

**Atenção à terminologia Fabric:** essa distribuição de VJC não altera o bloco gênese do serviço de ordenação nem configura o canal. Ela será uma transação de inicialização do estado da aplicação (por exemplo, `InicializarLedger`) depois que o canal e o chaincode estiverem implantados.

**Pendente antes do teste financeiro:** aprovar a quantidade total inicial e a distribuição por carteira. Nenhum montante foi inventado neste documento.

### 4.1 Compatibilidade com os preços atuais

Decisão funcional adotada para a aplicação operacional:

- `dominio.Carona.Preco` é `float64` e representa o **preço total da carona inteira em reais (R$)**.
- O preço é normalizado para duas casas decimais quando a carona é publicada.
- Uma rota com `N` cidades possui `N - 1` trechos adjacentes. O preço total é dividido igualmente entre esses trechos.
- A divisão é feita em centavos inteiros para evitar frações de centavo. Os primeiros `n - 1` trechos recebem a divisão inteira; o último recebe o restante. Exemplo: R$ 100,00 em três trechos resulta em R$ 33,33, R$ 33,33 e R$ 33,34.
- O preço de um itinerário é a soma dos preços dos trechos efetivamente utilizados. Portanto, um itinerário que percorre apenas parte da rota paga apenas as parcelas correspondentes àquela parte.
- A confirmação da reserva recalcula o preço de cada trecho usando a carona armazenada no servidor. O preço informado pelo cliente não é considerado fonte oficial.

Essa representação com `float64` pertence ao domínio operacional e à interface da aplicação. **Ela não altera a decisão de armazenar dinheiro no ledger em unidades inteiras.** Na integração com Fabric, o valor em reais deverá ser convertido para a unidade mínima de VJC em um único ponto da aplicação, usando uma taxa de conversão explicitamente aprovada. A taxa entre R$ e VJC ainda não foi definida e não deve ser presumida como 1:1.

A interface proposta para o ledger já usa `ledger.Quantia` (unidade mínima). O adaptador de integração será responsável por receber o valor operacional já calculado, convertê-lo uma única vez para unidades mínimas de VJC e rejeitar valores com precisão inválida.

## 5. Carteiras e identidade dos usuários

Cada usuário terá uma carteira global, independente da empresa na qual realizou cadastro. O endereço financeiro será derivado da chave pública Ed25519:

```text
endereco = "vjc_" + hex(SHA-256(chave_publica_ed25519))
```

A chave privada permanece sob controle do usuário e nunca deve ser armazenada no servidor VaiJunto, no JSON local ou no chaincode. A chave pública e o endereço podem ser registrados no ledger.

O cadastro de carteira precisa comprovar posse da chave privada por uma assinatura Ed25519. Nas operações posteriores, o usuário assina os dados da operação. O chaincode verifica a assinatura usando a chave pública registrada para aquela carteira.

A identidade Fabric da empresa (certificado/MSP usado pelo servidor para acessar a rede) **não substitui** a carteira Ed25519 do usuário. São identidades com finalidades diferentes:

- MSP/certificado Fabric: identifica a organização e a aplicação que acessa a rede;
- carteira Ed25519: identifica o usuário que autoriza uma movimentação financeira ou evento de reputação.

O login atual por usuário e senha continuará existindo. O repositório local deverá relacionar a conta local à carteira global, sem usar o nome de usuário como endereço financeiro.

### 5.1 Autorização e prevenção de repetição

Cada carteira terá um contador `nonce` de transação. Cada operação assinada incluirá o endereço da carteira, o nonce esperado, o tipo da operação e seus campos relevantes.

O chaincode processará a operação nesta ordem:

1. procurar o ID idempotente; se já existir com o mesmo resumo do conteúdo, retornar o resultado anterior; se existir com conteúdo diferente, rejeitar;
2. confirmar que a carteira existe e está habilitada;
3. validar a assinatura Ed25519 para o conteúdo exato da operação;
4. confirmar que o nonce corresponde ao próximo valor esperado;
5. validar valores, saldos e estado da operação;
6. alterar o estado, incrementar o nonce e gravar o resultado idempotente.

O nonce da carteira evita reaproveitamento de uma autorização antiga. Ele **não é** o nonce de mineração da Prova de Trabalho: o VaiJunto não implementará mineração.

A serialização assinada deverá ter versão e formato determinísticos. Na primeira implementação, use estruturas Go com campos em ordem fixa, JSON compacto e sem campos do tipo mapa na mensagem assinada. Nunca assine uma representação que possa mudar entre chamadas.

## 6. Modelo de dados financeiro

O chaincode manterá somente os dados mínimos necessários:

| Registro | Campos essenciais | Finalidade |
|---|---|---|
| Carteira | endereço, chave pública, saldo disponível, saldo bloqueado, nonce | Identidade financeira e saldo. |
| Operação | ID de idempotência, tipo, resultado e TxID Fabric | Evitar execução duplicada e permitir recuperação. |
| Escrow | reserva, carteira pagadora, valor total, pernas, estado e política aplicada | Manter o pagamento bloqueado até conclusão ou cancelamento. |
| Perna financeira | ID do trecho, empresa, carteira do motorista, valor e conclusão | Distribuir o valor de um itinerário entre motoristas. |
| Evento de reputação | ID, reserva, autor, avaliado, tipo, nota e hash de evidência opcional | Histórico de avaliações e ocorrências. |

Não serão armazenados no ledger: senha, chave privada, nome civil, telefone, endereço residencial, texto livre de conversas ou documentos pessoais. A rede é permissionada, mas todos os membros do canal podem ter acesso ao estado compartilhado.

## 7. Operações do ledger

### 7.1 Cadastro de carteira

O usuário fornece sua chave pública e uma assinatura de prova de posse. O chaincode calcula o endereço, rejeita duplicidades incompatíveis e cria a conta com saldo zero. A distribuição inicial de créditos ocorre somente pela operação administrativa de genesis.

### 7.2 Transferência entre usuários

Uma transferência deve:

1. validar assinatura, nonce e ID idempotente;
2. verificar que o valor é positivo e que há saldo disponível;
3. debitar a carteira de origem;
4. creditar a carteira de destino;
5. incrementar o nonce da origem e registrar a operação.

Débito e crédito acontecem na mesma transação do Fabric. Uma repetição com o mesmo ID e mesmos dados retorna o resultado já registrado; o mesmo ID com conteúdo diferente é rejeitado.

### 7.3 Bloqueio de créditos na reserva

A reserva de itinerário pode conter trechos de várias empresas. Para não criar um escrow separado por empresa, a primeira versão usará **um escrow para a reserva completa**, no canal compartilhado.

O registro de bloqueio conterá:

- ID global da reserva;
- carteira do passageiro;
- valor total;
- lista de pernas do itinerário, cada uma com ID do trecho, empresa, carteira do motorista e valor;
- identificador da versão da política de cancelamento.

O chaincode verifica que a soma das pernas é igual ao total, que todas as carteiras de destino estão registradas e que o passageiro possui saldo disponível. Em seguida, move o total do saldo disponível para o saldo bloqueado e registra o escrow. O motorista ainda não recebe o crédito.

### 7.4 Conclusão e pagamento aos motoristas

Cada motorista confirma a conclusão da sua própria perna, assinando a confirmação com sua carteira. O chaincode valida que a carteira corresponde ao motorista registrado naquela perna.

Quando todas as pernas do itinerário estiverem concluídas, o chaincode libera os valores para todas as carteiras de motoristas em **uma única transação do Fabric**. A soma dos pagamentos deve ser igual ao valor bloqueado. Repetições de confirmações não podem pagar duas vezes.

A regra inicial é considerar concluído o itinerário inteiro somente após a confirmação de todas as pernas. Não haverá pagamento parcial por trecho na primeira versão. Um fluxo de contestação ou confirmação dupla passageiro/motorista poderá ser acrescentado depois, caso seja exigido pelo enunciado.

### 7.5 Cancelamento, reembolso e retenção

A primeira versão tratará o cancelamento como cancelamento do **itinerário inteiro**, não como remoção isolada de um trecho. A operação será validada pelo chaincode e terá uma política única compartilhada por todas as empresas.

A política deverá determinar, no mínimo:

- quem pode solicitar o cancelamento em cada situação;
- os intervalos de tempo em relação à partida;
- a porcentagem ou quantia devolvida ao passageiro;
- a quantia retida e quem a recebe (motoristas afetados ou carteira do consórcio);
- como tratar cancelamentos por motorista, passageiro ou indisponibilidade da empresa.

Os valores exatos e os intervalos ainda precisam de aprovação do grupo. Por isso, a política será versionada e registrada no escrow; não será implementada com percentuais arbitrários. Depois de validada, o chaincode executará reembolso e retenções de maneira atômica e idempotente.

Para que os peers calculem a mesma regra temporal, a operação deverá usar um único timestamp do cabeçalho da transação Fabric. Esse timestamp é fornecido pelo cliente que submete a proposta; a primeira versão assume aplicações/servidores com relógios sincronizados e confiáveis. Se a ameaça de usuários ou empresas falsificarem o horário fizer parte do escopo, será necessário adotar uma fonte de tempo confiável ou uma regra adicional de endosso.

### 7.6 Reputação e ocorrências

A reputação será um registro **append-only**: avaliações e ocorrências não serão apagadas nem sobrescritas. Uma correção será outro evento, referenciando o registro anterior.

A primeira versão terá:

- nota de 1 a 5 associada a uma reserva concluída;
- autor e usuário avaliado identificados por endereço de carteira;
- validação de que o autor participou da reserva e está avaliando um participante daquela reserva;
- ID de evento único e assinatura do autor;
- ocorrência tipificada, quando aplicável, com hash de evidência opcional.

Texto livre, fotos e documentos não serão colocados na blockchain. Um hash, por si só, não prova que a alegação é verdadeira; ele apenas permite verificar que uma evidência externa corresponde ao conteúdo comprometido. O tratamento de contestação deverá gerar novos eventos, sem apagar o histórico.

## 8. Integração com a Fase 2

O Fabric não substitui o protocolo de reserva já implementado. O fluxo proposto será:

1. o coordenador atual prepara os assentos em todas as empresas participantes;
2. depois de todas as preparações, o passageiro autoriza e o ledger bloqueia o valor integral;
3. com o bloqueio confirmado no Fabric, o coordenador confirma as reservas locais;
4. após todas as confirmações operacionais, a reserva é apresentada como confirmada ao cliente;
5. quando os motoristas concluírem as pernas, o chaincode efetua a distribuição dos créditos;
6. se a reserva precisar ser abortada ou cancelada, o coordenador operacional e o ledger executam as ações correspondentes, seguindo a política aprovada.

### 8.1 Sem transação ACID entre JSON e Fabric

A escrita no JSON local e a escrita no Fabric não formam uma única transação ACID. Portanto, uma falha pode acontecer entre as duas operações.

A integração deverá usar uma **saga persistida**:

- manter ID global de operação e estados explícitos no repositório local;
- registrar no JSON a intenção e a etapa concluída antes de avançar;
- usar IDs idempotentes ao chamar o Fabric;
- consultar o resultado pelo ID da operação/TxID quando a conexão cair após a submissão;
- repetir somente etapas idempotentes;
- manter estado pendente e rotina de recuperação quando algum participante estiver indisponível;
- executar compensação de escrow (desbloqueio/reembolso) somente quando houver decisão durável de aborto/cancelamento.

Nunca se deve supor que um timeout significa que a transação Fabric falhou: ela pode ter sido confirmada e a resposta ter se perdido.

## 9. Organização do código

A aplicação Go conversará com o Fabric por uma porta interna, sem espalhar chamadas do SDK pelos casos de uso:

```text
internal/
  ledger/
    ledger.go          # interface e DTOs independentes do Fabric
    fabric/            # adaptador Gateway Go a ser criado na implementação

fabric/
  network/             # configuração Docker, organizações, peers, orderers e canal
  chaincode/
    vaijunto-ledger/   # contrato inteligente em Go
```

O contrato da interface inicial está em `internal/ledger/ledger.go`. Ele compila sem importar o SDK do Fabric. O adaptador real será criado em `internal/ledger/fabric` quando a rede de desenvolvimento estiver funcionando.

## 10. Fora do escopo da primeira versão

Para manter a implementação mínima, não serão desenvolvidos inicialmente:

- mineração, Proof of Work, mineração de blocos ou algoritmo de consenso próprio;
- token negociável em exchanges ou integração com dinheiro real;
- contratos inteligentes genéricos ou múltiplos tokens;
- pagamento parcial por cada perna antes da conclusão de todo o itinerário;
- cancelamento parcial de apenas um trecho;
- armazenamento de documentos ou dados pessoais no ledger;
- interface web de carteira;
- provas Merkle independentes geradas pela aplicação;
- suporte a participantes maliciosos no consenso com Raft.

Se o enunciado exigir explicitamente prova Merkle verificável por cliente externo, ou consenso bizantino, isso precisa ser tratado como requisito adicional: não se deve afirmar que o uso do Fabric Gateway entrega automaticamente uma API genérica de prova Merkle ou que Raft oferece BFT.

## 11. Decisões pendentes para fechar antes da integração financeira

- [ ] Definir e documentar a taxa de conversão entre o preço operacional em R$ e os créditos VJC do ledger.
- [ ] Aprovar o total de VJC no genesis e a distribuição inicial por carteira.
- [ ] Aprovar os intervalos e percentuais/valores da política de cancelamento e o destinatário das retenções.
- [ ] Confirmar se a confirmação do motorista é suficiente para concluir uma perna ou se o passageiro também precisa confirmar.
- [ ] Confirmar os MSP IDs, responsáveis pela operação dos três orderers e a política de endosso 2-de-3.
- [ ] Confirmar a hipótese de confiança sobre o timestamp usado para a política de cancelamento.
- [ ] Confirmar se Raft atende ao requisito acadêmico de confiança ou se há exigência explícita de tolerância bizantina/PoW.

## 12. Referências técnicas

- [Hyperledger Fabric — documentação](https://hyperledger-fabric.readthedocs.io/en/latest/)
- [Fabric Gateway](https://hyperledger-fabric.readthedocs.io/en/latest/gateway.html)
- [Fabric Gateway — cliente Go](https://github.com/hyperledger/fabric-gateway)
- [Fabric — serviço de ordenação e Raft/BFT](https://hyperledger-fabric.readthedocs.io/en/latest/orderer/ordering_service.html)
- [Fabric — implantação de um serviço de ordenação Raft com três nós](https://hyperledger-fabric.readthedocs.io/en/latest/deployorderer/ordererdeploy.html)
- [Exemplos oficiais do Fabric](https://github.com/hyperledger/fabric-samples)
