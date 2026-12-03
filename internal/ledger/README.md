# Porta de integração com o ledger

`ledger.go` define a interface `Ledger` e os DTOs financeiros sem importar o SDK do Fabric. `signer.go` fornece geração de chaves Ed25519, derivação de endereço e assinaturas determinísticas para as operações suportadas.

A implementação concreta fica em `internal/ledger/fabric` e implementa a interface `ledger.Ledger`. O cliente Gateway real é compilado com `-tags fabric`; sem a tag, um stub permite executar os testes gerais do projeto sem depender de uma rede Fabric.

## Regras para os chamadores

- usar unidades mínimas inteiras de VJC; nunca passar `float64` como dinheiro;
- manter IDs `IDOperacao` estáveis durante retries;
- obter o nonce atual da carteira e gerar uma assinatura nova antes de iniciar uma operação nova;
- para confirmar um trecho, receber a confirmação do passageiro autenticado e assinar pelo cofre custodial; o chaincode paga a carteira do motorista predefinida na perna;
- após timeout ou `CommitDesconhecidoError`, consultar a operação com o mesmo ID antes de tentar qualquer nova escrita;
- nunca armazenar a chave privada no JSON local; no MVP ela fica em um cofre AES-GCM com chave mestra de ambiente;
- manter o arquivo de cofre e a chave mestra protegidos e com backup;
- não chamar funções Gateway diretamente de `dominio`, `estado` ou `consorcio`.

**Integração:** `cmd/servidor` injeta o serviço financeiro no coordenador quando `VAIJUNTO_LEDGER_ENABLED=1`. O coordenador cria escrow entre preparação e confirmação, paga as pernas e executa reembolso no cancelamento. O teste automatizado usa um ledger falso; a rede Fabric real ainda precisa ser validada.

Veja `docs/decisoes-ledger.md` e `docs/testes-fase3.md`.
