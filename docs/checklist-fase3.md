# Checklist de implementação — Fase 3 (ledger com Hyperledger Fabric)

Este checklist segue a arquitetura de `docs/decisoes-ledger.md`. A ordem é intencional: primeiro validar a infraestrutura, depois o contrato, em seguida o adaptador Go e, por último, integrar o fluxo de reserva. Não implementar blockchain própria.

## Etapa 0 — Fechar as decisões funcionais

- [x] Definir `Carona.Preco` como preço total da carona em R$, dividido igualmente entre todos os seus trechos; o itinerário soma apenas os trechos utilizados.
- [ ] Definir a taxa de conversão entre R$ e VJC e a conversão para unidade mínima (100 unidades mínimas por VJC).
- [ ] Definir o total inicial de VJC e a distribuição do genesis.
- [ ] Definir a matriz de cancelamento (prazo, percentual/valor de reembolso e destinatário da retenção).
- [ ] Definir a hipótese de confiança para o timestamp usado no cálculo dos prazos de cancelamento.
- [ ] Confirmar se a conclusão de cada perna depende apenas do motorista ou também do passageiro.
- [ ] Confirmar a hipótese de confiança: Raft/CFT ou requisito explícito de BFT/PoW.

**Critério de conclusão:** os itens que afetam saldos e cancelamentos estão aprovados e registrados em `docs/decisoes-ledger.md`.

## Etapa 1 — Preparar o ambiente Fabric local

- [ ] Instalar Docker e ferramentas exigidas pela versão escolhida do Fabric.
- [ ] Baixar uma versão compatível dos binários e imagens do Hyperledger Fabric.
- [ ] Clonar/baixar `hyperledger/fabric-samples` fora do diretório da aplicação ou registrar a versão utilizada.
- [ ] Executar o `test-network` oficial e criar um canal de teste.
- [ ] Implantar o chaincode de exemplo `asset-transfer-basic`.
- [ ] Executar uma consulta e uma transação de escrita a partir de uma aplicação de exemplo.
- [ ] Registrar versões de Fabric, imagens Docker e dependências no README de `fabric/`.

**Critério de conclusão:** a rede de exemplo inicia, confirma transações e permite consultar o estado. Ainda não integrar ao VaiJunto.

## Etapa 2 — Modelar a rede do consórcio

- [ ] Definir MSP IDs para OrgA, OrgB e OrgC.
- [ ] Criar um peer para cada organização.
- [ ] Criar/configurar o canal compartilhado `vaijunto`.
- [ ] Configurar o serviço de ordenação de três nós Raft para o ambiente-alvo.
- [ ] Definir certificados, TLS, volumes persistentes e política de backup.
- [ ] Configurar a política inicial de endosso 2-de-3 para o chaincode financeiro.
- [ ] Testar a consulta e a escrita usando peers de organizações diferentes.
- [ ] Testar a continuidade do serviço com um orderer indisponível.

**Critério de conclusão:** os três peers possuem a mesma altura/estado do canal e uma transação confirmada pode ser consultada pelas três empresas. A indisponibilidade isolada de um orderer não interrompe novas escritas, desde que haja quorum.

## Etapa 3 — Implementar o chaincode `vaijunto-ledger`

- [x] Criar o primeiro scaffold em Go em `fabric/chaincode/vaijunto-ledger/chaincode-go/`.
- [x] Incluir operações iniciais de carteira, consulta de saldo/nonce, transferência assinada, emissão administrativa de laboratório, criação de escrow, liquidação multi-destinatário e reembolso.
- [ ] Baixar dependências, compilar e executar testes do chaincode no WSL2/Fabric.

O código atual é uma primeira versão funcional em desenvolvimento, não a conclusão desta etapa. Ainda faltam as funções abaixo, com validação de entradas, autorização, idempotência conforme a política definitiva e testes unitários/integração:

- [ ] `RegistrarCarteira`: registrar chave pública Ed25519 e validar prova de posse.
- [ ] `ConsultarSaldo`: retornar saldo disponível e bloqueado.
- [ ] `Transferir`: debitar/creditar duas carteiras atomicamente.
- [ ] `BloquearReserva`: criar um único escrow para todo o itinerário e validar a soma das pernas.
- [ ] `ConfirmarTrechoConcluido`: validar a carteira do motorista e marcar a perna como concluída.
- [ ] Liquidar automaticamente o escrow quando todas as pernas estiverem concluídas.
- [ ] `CancelarReserva`: aplicar a política versionada, realizar reembolso e retenção atomicamente.
- [ ] `RegistrarAvaliacao`: registrar nota/ocorrência assinada e append-only.
- [ ] `ConsultarHistorico`: consultar operações e eventos por carteira/reserva.
- [ ] Criar função administrativa de genesis, sem emissão pública posterior.
- [ ] Garantir nonce sequencial por carteira.
- [ ] Garantir que ID repetido com o mesmo conteúdo seja idempotente e ID repetido com conteúdo diferente seja rejeitado (consultar idempotência antes de validar o nonce para permitir reenvio após timeout).

**Critério de conclusão:** testes demonstram que nenhuma carteira gasta mais do que possui, que o escrow não paga antes da conclusão, que a soma dos pagamentos corresponde ao valor bloqueado e que reenvios não duplicam operações.

## Etapa 4 — Criar o adaptador Fabric em Go

- [ ] Criar `internal/ledger/fabric` como implementação da interface `internal/ledger.Ledger`.
- [ ] Adicionar a dependência oficial `github.com/hyperledger/fabric-gateway` em versão compatível com a rede escolhida.
- [ ] Carregar endpoint, TLS e identidade MSP do servidor por configuração/variáveis de ambiente.
- [ ] Implementar conexão, consulta, submissão e espera pelo commit.
- [ ] Diferenciar transação confirmada, inválida e resultado desconhecido por timeout.
- [ ] Reutilizar o ID idempotente ao recuperar operações com resultado incerto.
- [ ] Criar testes unitários com um fake da interface e testes de integração contra o test-network.

**Critério de conclusão:** o restante da aplicação depende somente de `internal/ledger.Ledger`; não importa o SDK diretamente em `casosdeuso`, `estado` ou `consorcio`.

## Etapa 5 — Ligar usuários às carteiras

- [ ] Criar geração/importação local de chaves Ed25519 no lado do cliente ou em ferramenta segura do usuário.
- [ ] Derivar o endereço a partir da chave pública conforme `decisoes-ledger.md`.
- [ ] Implementar registro da carteira no Fabric com prova de posse.
- [ ] Relacionar usuário local à carteira global no cadastro do VaiJunto.
- [ ] Implementar assinatura dos comandos financeiros no cliente.
- [ ] Validar assinatura e nonce no chaincode.
- [ ] Garantir que chave privada não seja enviada ao servidor nem persistida no JSON.

**Critério de conclusão:** um usuário consegue consultar sua carteira e autorizar transferência; assinatura inválida, nonce repetido ou endereço adulterado são rejeitados.

## Etapa 6 — Implementar transferências e histórico

- [ ] Criar testes com duas carteiras e saldos de genesis controlados.
- [ ] Testar transferência válida e insuficiência de saldo.
- [ ] Testar destino inexistente, valor zero/negativo e nonce incorreto.
- [ ] Testar repetição da mesma operação.
- [ ] Testar duas transferências concorrentes tentando consumir o mesmo saldo.
- [ ] Expor operações ao cliente VaiJunto somente após o commit ser confirmado.

**Critério de conclusão:** saldos consultados em OrgA, OrgB e OrgC são iguais após as operações confirmadas.

## Etapa 7 — Integrar escrow à reserva distribuída

- [ ] Definir um ID global de reserva reutilizado no JSON e no Fabric.
- [ ] Estender a máquina de estados da coordenação para registrar preparação, bloqueio financeiro e confirmação operacional.
- [ ] Preparar assentos em todos os participantes usando o protocolo atual.
- [ ] Depois da preparação de todos, solicitar bloqueio do valor integral no Fabric.
- [ ] Só confirmar as reservas locais depois de o escrow estar confirmado.
- [ ] Persistir cada transição antes de iniciar a próxima etapa.
- [ ] Se o bloqueio falhar definitivamente, abortar as preparações locais.
- [ ] Se houver timeout após submissão ao Fabric, consultar pelo ID idempotente antes de decidir abortar.
- [ ] Se a confirmação operacional ficar pendente após o escrow, manter estado pendente e recuperar; não liberar o escrow por timeout.
- [ ] Testar falha de processo entre cada par de etapas e reinicialização dos servidores.

**Critério de conclusão:** uma reserva com trechos de A, B e C gera um único escrow com todas as pernas, não duplica bloqueios e pode ser recuperada após queda de um servidor.

## Etapa 8 — Pagamento após conclusão

- [ ] Associar cada perna do escrow à carteira do motorista correto.
- [ ] Permitir que somente o motorista daquela perna confirme sua conclusão.
- [ ] Impedir confirmação de trecho que não pertence à reserva.
- [ ] Após a última confirmação, pagar todas as pernas em uma única transação Fabric.
- [ ] Testar motorista duplicando confirmação, motorista incorreto e perna pendente.
- [ ] Conferir que a soma dos créditos recebidos corresponde ao escrow liquidado.

**Critério de conclusão:** nenhum motorista recebe antes da conclusão de todas as pernas e cada motorista recebe exatamente o valor associado à sua perna.

## Etapa 9 — Cancelamentos e recuperação

- [ ] Implementar cancelamento distribuído da reserva operacional entre as empresas participantes.
- [ ] Implementar a política única de cancelamento no chaincode.
- [ ] Registrar a versão da política aplicada em cada escrow.
- [ ] Executar reembolso e retenções em uma transação atômica do Fabric.
- [ ] Garantir que escrow liquidado não possa ser cancelado/reembolsado novamente.
- [ ] Implementar recuperação de cancelamentos interrompidos com IDs idempotentes.
- [ ] Testar cancelamento antes da partida, perto da partida, após início e por falha de motorista/empresa conforme a matriz aprovada.

**Critério de conclusão:** cancelamento operacional e financeiro terminam no mesmo resultado lógico, mesmo após repetição ou queda de processo; não há reembolso duplicado.

## Etapa 10 — Reputação e ocorrências

- [ ] Permitir avaliação somente entre participantes de uma reserva elegível.
- [ ] Validar nota no intervalo de 1 a 5.
- [ ] Exigir assinatura do autor e ID de evento único.
- [ ] Registrar ocorrências tipificadas e hash de evidência opcional.
- [ ] Impedir exclusão/alteração de eventos anteriores.
- [ ] Implementar evento de contestação/correção que referencie o registro original.
- [ ] Não gravar dados pessoais ou documentos no ledger.

**Critério de conclusão:** qualquer empresa consulta o mesmo histórico de eventos e uma correção mantém o evento original auditável.

## Etapa 11 — Testes finais e documentação

- [ ] Executar `go test ./... -count=1`.
- [ ] Executar `go test -race ./... -count=1`.
- [ ] Executar `go vet ./...` e `go build ./...`.
- [ ] Testar todos os peers e a recuperação após reinício.
- [ ] Testar perda temporária de um peer e de um orderer separadamente.
- [ ] Conferir persistência de volumes do Fabric após reinício de containers.
- [ ] Documentar variáveis de ambiente, certificados e inicialização sem incluir chaves privadas.
- [ ] Atualizar os diagramas e registrar limitações (Raft/CFT, ausência de ACID entre JSON e Fabric).
- [ ] Preparar uma demonstração com duas carteiras, transferência, reserva multiempresa, escrow, conclusão, pagamento e reputação.

**Critério de conclusão:** fluxo completo reproduzível a partir de instruções documentadas, com testes mostrando idempotência, prevenção de gasto duplicado, pagamento posterior à conclusão, cancelamento e histórico compartilhado.
