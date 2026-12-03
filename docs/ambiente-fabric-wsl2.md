# Preparação do ambiente Hyperledger Fabric no Windows 11 + WSL2

Este guia prepara um ambiente local de desenvolvimento para o VaiJunto. Os comandos Fabric devem ser executados no Ubuntu do WSL2; o Docker Desktop do Windows fornece o mecanismo de containers.

> O objetivo inicial é executar o `test-network` oficial e um chaincode de exemplo. Essa rede é um laboratório de aprendizagem, não a topologia final de três empresas do VaiJunto.

## 1. Verificar o WSL2

No PowerShell do Windows:

```powershell
wsl --status
wsl -l -v
```

A distribuição Ubuntu utilizada deve aparecer com `VERSION 2`. Caso esteja na versão 1, use o nome exato mostrado por `wsl -l -v`:

```powershell
wsl --set-version Ubuntu 2
```

## 2. Configurar o Docker Desktop

No Docker Desktop:

1. Abra **Settings → General** e habilite **Use the WSL 2 based engine**.
2. Abra **Settings → Resources → WSL Integration**.
3. Habilite a integração para a distribuição Ubuntu utilizada.
4. Aplique as alterações e reinicie o Docker Desktop.

Não instale um segundo Docker Engine dentro do Ubuntu quando estiver utilizando o Docker Desktop integrado ao WSL2.

No terminal Ubuntu, teste:

```bash
docker --version
docker compose version
docker info
docker run --rm hello-world
```

O último comando deve baixar e executar a imagem de teste. `docker info` deve conseguir consultar o servidor Docker.

## 3. Instalar ferramentas auxiliares

No Ubuntu:

```bash
sudo apt update
sudo apt install -y git curl jq build-essential
```

Verifique as instalações:

```bash
git --version
curl --version
jq --version
```

`jq` é útil para os exemplos que manipulam configurações JSON. `build-essential` fornece ferramentas de compilação auxiliares.

## 4. Verificar Go

O chaincode do VaiJunto e o adaptador da aplicação serão escritos em Go. Verifique a instalação existente:

```bash
go version
go env GOPATH
go env GOMODCACHE
```

O módulo principal declara Go 1.23.0 e usa o SDK Fabric Gateway Go v1.8.0. Instale Go 1.23.0 ou superior antes de compilar a integração. O módulo do chaincode é separado e declara a Contract API Go v1.2.2. A rede de demonstração pode ser iniciada independentemente da aplicação VaiJunto.

## 5. Criar uma pasta de trabalho e instalar Fabric

Mantenha os arquivos de desenvolvimento dentro do sistema de arquivos Linux do WSL2, por exemplo em `~/fabric-dev`, em vez de `/mnt/c/...`.

```bash
mkdir -p ~/fabric-dev
cd ~/fabric-dev
```

Baixe o instalador oficial:

```bash
curl -sSLO https://raw.githubusercontent.com/hyperledger/fabric/main/scripts/install-fabric.sh
chmod +x install-fabric.sh
```

Consulte as opções disponíveis:

```bash
./install-fabric.sh -h
```

Instale os exemplos, binários e imagens Docker do Fabric. Para manter a instalação reproduzível com a linha 2.5 usada no planejamento inicial do VaiJunto, fixe a versão 2.5.16:

```bash
./install-fabric.sh --fabric-version 2.5.16 docker samples binary
```

O script baixa o repositório `fabric-samples`, as imagens dos componentes Fabric e os binários de linha de comando, incluindo `peer`, `orderer`, `configtxgen` e `osnadmin`.

Ao terminar, a estrutura deverá conter:

```text
~/fabric-dev/
├── install-fabric.sh
└── fabric-samples/
    ├── bin/
    ├── config/
    ├── test-network/
    └── asset-transfer-basic/
```

## 6. Configurar o PATH dos binários

Adicione os binários do Fabric ao PATH e configure a localização dos arquivos de configuração:

```bash
cat >> ~/.bashrc <<'BASHRC'
export PATH="$HOME/fabric-dev/fabric-samples/bin:$PATH"
export FABRIC_CFG_PATH="$HOME/fabric-dev/fabric-samples/config"
BASHRC

source ~/.bashrc
```

Verifique:

```bash
peer version
orderer version
configtxgen --version
```

As versões exibidas devem corresponder à versão instalada.

## 7. Iniciar a rede oficial de teste

Entre na pasta `test-network`:

```bash
cd ~/fabric-dev/fabric-samples/test-network
```

Na primeira execução, suba a rede e crie o canal padrão:

```bash
./network.sh up createChannel -ca
```

A opção `-ca` utiliza Certificate Authorities para emitir as identidades/certificados de teste. O canal padrão é `mychannel` e a rede de demonstração contém as organizações Org1 e Org2, com peers e serviço de ordenação.

Confira os containers ativos:

```bash
docker ps --format 'table {{.Names}}\t{{.Status}}\t{{.Ports}}'
```

Para uma rede de teste já iniciada, não execute `up` novamente sem verificar o estado. Se precisar reiniciar do zero, primeiro encerre a rede conforme a seção 10.

## 8. Implantar um chaincode de exemplo escrito em Go

Ainda em `fabric-samples/test-network`, execute:

```bash
./network.sh deployCC \
  -ccn basic \
  -ccp ../asset-transfer-basic/chaincode-go \
  -ccl go
```

O script automatiza o empacotamento, a instalação nos peers, as aprovações das organizações e a confirmação da definição do chaincode no canal.

O nome `basic` identifica o chaincode no canal. O contrato de exemplo implementa operações de criação, consulta, atualização e transferência de ativos; ele não é ainda o contrato financeiro do VaiJunto.

## 9. Testar o Fabric Gateway com a aplicação Go de exemplo

Em outro terminal Ubuntu:

```bash
cd ~/fabric-dev/fabric-samples/asset-transfer-basic/application-gateway-go
go run .
```

A aplicação de exemplo utiliza o cliente oficial Fabric Gateway em Go para consultar e submeter transações ao chaincode `basic`. Ela demonstra a comunicação entre uma aplicação Go e o ledger sem que a aplicação implemente manualmente o protocolo de ordenação.

## 10. Encerrar a rede de teste

Quando terminar os testes:

```bash
cd ~/fabric-dev/fabric-samples/test-network
./network.sh down
```

**Atenção:** `network.sh down` encerra os containers e remove artefatos gerados pela rede de teste. Não o utilize enquanto quiser preservar o estado do laboratório.

## 11. O que deve estar funcionando antes de integrar ao VaiJunto

- [ ] Docker Desktop está ativo e integrado ao Ubuntu WSL2.
- [ ] `docker run --rm hello-world` funciona no Ubuntu.
- [ ] `peer version` e `orderer version` funcionam.
- [ ] `./network.sh up createChannel -ca` inicia a rede e cria `mychannel`.
- [ ] `./network.sh deployCC ...` instala e confirma o chaincode `basic`.
- [ ] `go run .` na aplicação `application-gateway-go` executa consultas e transações de exemplo.
- [ ] Versões de Fabric, imagens Docker e Go foram anotadas para reprodução do ambiente.

O exemplo `basic` é apenas uma etapa de aprendizagem opcional. Para validar o MVP atual, use o `test-network` com `mychannel`, compile e implante o chaincode `vaijunto-ledger` e siga `docs/testes-fase3.md`. A topologia OrgA/OrgB/OrgC, o canal compartilhado, as políticas de endosso e a governança do ordering service são trabalho posterior para a rede definitiva do consórcio.

## Referências oficiais

- Pré-requisitos: <https://hyperledger-fabric.readthedocs.io/en/latest/prereqs.html>
- Instalação de samples, binários e imagens: <https://hyperledger-fabric.readthedocs.io/en/latest/install.html>
- Rede de teste: <https://hyperledger-fabric.readthedocs.io/en/latest/test_network.html>
- Implantação de chaincode: <https://hyperledger-fabric.readthedocs.io/en/latest/deploy_chaincode.html>
- Aplicação Gateway: <https://hyperledger-fabric.readthedocs.io/en/latest/write_first_app.html>
