# Adaptador Hyperledger Fabric

Esta pasta receberá a implementação concreta de `ledger.Ledger` usando o cliente oficial Fabric Gateway para Go.

Responsabilidades previstas:

- carregar endpoint gRPC, TLS e identidade MSP da organização;
- criar e encerrar conexões Gateway;
- invocar funções do chaincode `vaijunto-ledger`;
- converter DTOs do pacote `internal/ledger` para os argumentos do chaincode;
- aguardar e interpretar o resultado do commit;
- consultar operação/escrow para resolver resultados desconhecidos após timeout.

Não colocar aqui regras de negócio financeiras: elas devem permanecer no chaincode. Não guardar chaves privadas Ed25519 dos usuários neste adaptador. A identidade MSP usada pelo servidor é separada da autorização assinada pelo usuário.

A dependência `github.com/hyperledger/fabric-gateway` só deverá ser adicionada ao `go.mod` quando a rede Fabric local estiver configurada e a versão compatível tiver sido escolhida.


O chaincode-alvo está em `fabric/chaincode/vaijunto-ledger/chaincode-go/`. Consulte `docs/entrega-chaincode-vaijunto-ledger.md` antes de mapear os DTOs da interface para os argumentos das transações.
