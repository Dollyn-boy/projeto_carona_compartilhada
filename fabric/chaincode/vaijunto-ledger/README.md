# Chaincode vaijunto-ledger

A implementação Go do contrato inteligente está em `chaincode-go/`.

Consulte [`chaincode-go/README.md`](chaincode-go/README.md) para ver as funções disponíveis, os parâmetros e os comandos de compilação e implantação.

Implantação local, a partir de `fabric-samples/test-network`:

```bash
./network.sh deployCC \
  -ccn vaijunto-ledger \
  -ccp /caminho/absoluto/projeto_carona_compartilhada/fabric/chaincode/vaijunto-ledger/chaincode-go \
  -ccl go
```

A rede definitiva do projeto (três organizações) ainda precisa ser configurada. O comando acima serve para o laboratório atual com `Org1` e `Org2`.
