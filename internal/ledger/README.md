# Porta de integração com o ledger

`ledger.go` contém a interface `Ledger` e os DTOs usados pelos casos de uso. O pacote não importa o SDK do Fabric; isso mantém o restante do VaiJunto independente da infraestrutura escolhida.

A implementação concreta deve ser criada em `internal/ledger/fabric`, usando `github.com/hyperledger/fabric-gateway` e implementando a interface `ledger.Ledger`. O chaincode Go inicial já existe em `fabric/chaincode/vaijunto-ledger/chaincode-go/`; ele ainda não está conectado a esta interface.

## Regras para o adaptador

- não tratar timeout como confirmação de falha;
- devolver o TxID e o estado de commit;
- preservar o ID idempotente informado pelo caso de uso;
- aguardar o evento/status de commit em operações de escrita;
- diferenciar transação inválida de transação ainda não confirmada;
- consultar operação por ID idempotente e escrow por ID global de reserva;
- não armazenar chave privada Ed25519 do usuário;
- não importar chamadas Gateway nos pacotes `dominio`, `estado` ou `consorcio`.

A interface é um contrato inicial de integração, ainda sem implementação Fabric.
