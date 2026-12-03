# Infraestrutura Hyperledger Fabric

Esta pasta será responsável apenas pelos artefatos da rede Fabric. A aplicação Go principal permanece na raiz do projeto.

## Organização

- `network/`: arquivos de configuração, Docker Compose, organizações, peers, orderers, canal e políticas.
- `chaincode/vaijunto-ledger/`: contrato inteligente Go do VaiJunto.

## Caminho de implantação

1. Começar pelo `test-network` oficial de `hyperledger/fabric-samples`, sem alterar a aplicação VaiJunto.
2. Registrar a versão dos binários/imagens e reproduzir uma transação de exemplo.
3. Criar a topologia das três organizações (OrgA, OrgB e OrgC), um peer por organização, canal `vaijunto` e ordering service Raft com três nós para o ambiente-alvo.
4. Empacotar, instalar, aprovar e inicializar `vaijunto-ledger`.
5. Configurar os servidores VaiJunto para acessar um peer Gateway por empresa.

A topologia de desenvolvimento do `test-network` não deve ser confundida com a topologia final. Não copiar certificados de teste para produção e não versionar materiais criptográficos privados.

## Documentação do projeto

- Decisões: `../docs/decisoes-ledger.md`
- Checklist: `../docs/checklist-fase3.md`
- Testes locais e integração: `../docs/testes-fase3.md`
- Arquitetura e fluxos: `../docs/arquitetura-ledger-fabric.md`
- Preparação do ambiente Windows 11 + WSL2: `../docs/ambiente-fabric-wsl2.md`

## Referências

- https://hyperledger-fabric.readthedocs.io/en/latest/
- https://github.com/hyperledger/fabric-samples
- https://github.com/hyperledger/fabric-gateway

## Chaincode implementado

O contrato inteligente inicial está em `chaincode/vaijunto-ledger/chaincode-go/`.

Para compilar:

```bash
cd fabric/chaincode/vaijunto-ledger/chaincode-go
go mod tidy
go test ./...
go build ./...
```

Para implantá-lo na rede local de demonstração, consulte `chaincode/vaijunto-ledger/README.md`.
