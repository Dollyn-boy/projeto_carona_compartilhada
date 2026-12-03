# Guia de testes locais — Fase 3

Este roteiro cobre três camadas: testes da aplicação sem Fabric, testes do chaincode e execução integrada com a rede Fabric local. Execute os comandos no Ubuntu/WSL2.

## 1. Preparar caminhos e ferramentas

Ajuste o caminho do projeto conforme o local em que o ZIP foi extraído:

```bash
export PROJECT="$HOME/UEFS/mi_redes/projeto_carona_compartilhada"
export FABRIC_SAMPLES="$HOME/fabric-dev/fabric-samples"
export TEST_NETWORK="$FABRIC_SAMPLES/test-network"

cd "$PROJECT"
go version
docker --version
docker compose version
```

O módulo principal requer Go 1.23 ou superior. O módulo do chaincode possui seu próprio `go.mod`.

## 2. Testar a aplicação sem iniciar Fabric

Na raiz do projeto:

```bash
go test ./... -count=1
go test -race ./... -count=1
go vet ./...
go build ./...
```

Todos os comandos devem terminar sem erro. Esses testes verificam o domínio, protocolo, persistência JSON, coordenação entre empresas, cofre criptografado, serviço financeiro, pagamentos por trecho, cancelamento e recuperação usando um ledger falso.

**Limite importante:** sem `-tags fabric`, o projeto usa `client_stub.go`. A aprovação desses comandos não comprova que os peers estão ativos nem que o Gateway real consegue executar transações.

## 3. Testar o chaincode

O chaincode está em módulo Go separado:

```bash
cd "$PROJECT/fabric/chaincode/vaijunto-ledger/chaincode-go"
go mod tidy
go test ./... -count=1
go build ./...
```

Não avance para o deploy se os testes ou o build falharem. Se `go mod tidy` falhar por DNS ou conexão com `proxy.golang.org`, resolva o acesso do WSL2 à Internet e repita. As dependências não estão vendorizadas neste ZIP.

## 4. Iniciar a rede local Fabric

Confira se a rede já está ativa:

```bash
cd "$TEST_NETWORK"
docker ps --format 'table {{.Names}}\t{{.Status}}\t{{.Ports}}'
```

Se ainda não existir rede ativa, crie a rede e o canal de teste:

```bash
./network.sh up createChannel -ca -c mychannel
```

Confirme o peer e o canal:

```bash
source scripts/envVar.sh
setGlobals 1
peer version
peer channel list
```

A rede `test-network` é para desenvolvimento e não representa a rede definitiva das três empresas. Não use `./network.sh down` sem querer encerrar o ambiente de teste.

## 5. Implantar o chaincode atualizado

Defina o caminho absoluto do chaincode:

```bash
export CHAINCODE_PATH="$PROJECT/fabric/chaincode/vaijunto-ledger/chaincode-go"
```

Na primeira implantação:

```bash
cd "$TEST_NETWORK"
./network.sh deployCC \
  -ccn vaijunto-ledger \
  -ccp "$CHAINCODE_PATH" \
  -ccl go \
  -c mychannel
```

Se `vaijunto-ledger` já estiver implantado, consulte antes o estado:

```bash
source scripts/envVar.sh
setGlobals 1
peer lifecycle chaincode querycommitted -C mychannel -n vaijunto-ledger
```

Para atualizar, escolha uma nova versão (`-ccv`) e a próxima sequência livre (`-ccs`) de acordo com o resultado da consulta. Não copie uma sequência fixa de exemplos.

## 6. Configurar o cliente Gateway

Para o `test-network` padrão com Org1:

```bash
export VAIJUNTO_FABRIC_MSP_ID=Org1MSP
export VAIJUNTO_FABRIC_PEER_ENDPOINT=dns:///localhost:7051
export VAIJUNTO_FABRIC_PEER_HOST_ALIAS=peer0.org1.example.com
export VAIJUNTO_FABRIC_CRYPTO_PATH="$TEST_NETWORK/organizations/peerOrganizations/org1.example.com"
export VAIJUNTO_FABRIC_TLS_CERT_PATH="$VAIJUNTO_FABRIC_CRYPTO_PATH/peers/peer0.org1.example.com/tls/ca.crt"
export VAIJUNTO_FABRIC_CERT_PATH="$VAIJUNTO_FABRIC_CRYPTO_PATH/users/User1@org1.example.com/msp/signcerts"
export VAIJUNTO_FABRIC_KEY_PATH="$VAIJUNTO_FABRIC_CRYPTO_PATH/users/User1@org1.example.com/msp/keystore"
export VAIJUNTO_FABRIC_CHANNEL=mychannel
export VAIJUNTO_FABRIC_CHAINCODE=vaijunto-ledger
```

Os diretórios `signcerts` e `keystore` devem conter os arquivos PEM da identidade. Esses certificados são apenas para desenvolvimento; não os distribua nem os versiona.

## 7. Testar o Gateway e o chaincode

Na raiz do projeto, confirme que o cliente com tag `fabric` compila:

```bash
cd "$PROJECT"
go test -tags fabric ./internal/ledger/fabric -run '^$'
```

Depois execute a integração contra a rede ativa:

```bash
VAIJUNTO_LEDGER_INTEGRATION=1 \
go test -tags fabric ./internal/ledger/fabric \
  -run '^TestFabricLedgerIntegration$' -v -count=1
```

O teste exercita cadastro de carteiras, crédito de laboratório, escrow multi-perna, pagamento parcial, idempotência, reembolso, transferência e histórico.

## 8. Executar o VaiJunto com Fabric habilitado

Gere uma chave mestra de 32 bytes e configure o cofre. Faça isso uma vez para cada ambiente/empresa. Em toda reinicialização, reutilize a mesma chave mestra e o mesmo arquivo do cofre. **Guarde ambos em local seguro**: perder qualquer um deles significa perder o acesso às carteiras custodiais de demonstração.

```bash
cd "$PROJECT"
mkdir -p dados
chmod 700 dados
export VAIJUNTO_LEDGER_ENABLED=1
export VAIJUNTO_WALLET_MASTER_KEY="$(openssl rand -hex 32)"
printf 'Guarde esta chave em um gerenciador seguro: %s\n' "$VAIJUNTO_WALLET_MASTER_KEY"
export VAIJUNTO_WALLET_VAULT="$PROJECT/dados/carteiras.enc"
export VAIJUNTO_BRL_POR_VJC_CENTAVOS=100
export VAIJUNTO_LEDGER_CREDITO_INICIAL=30000
```

Significado das variáveis:

| Variável | Significado |
|---|---|
| `VAIJUNTO_LEDGER_ENABLED=1` | Liga a integração financeira na inicialização do servidor. |
| `VAIJUNTO_WALLET_MASTER_KEY` | Chave hexadecimal de 32 bytes para criptografar o cofre. Gere com `openssl rand -hex 32`. |
| `VAIJUNTO_WALLET_VAULT` | Arquivo criptografado que guarda as chaves Ed25519 custodiais. |
| `VAIJUNTO_BRL_POR_VJC_CENTAVOS=100` | 100 centavos de real por VJC: hipótese local de 1 VJC = R$ 1,00. |
| `VAIJUNTO_LEDGER_CREDITO_INICIAL=30000` | Crédito de laboratório de 30.000 unidades mínimas = 300 VJC por usuário na primeira criação da carteira. Use `0` fora dos testes. |

A taxa é configurável e deve ser aprovada antes de qualquer uso econômico. `Mint` e o crédito inicial são apenas para laboratório e não representam emissão autorizada de moeda.

Inicie o servidor com o Gateway real (a tag `fabric` é obrigatória):

```bash
go run -tags fabric ./cmd/servidor
```

Em outro terminal, use o cliente TCP:

```bash
cd "$PROJECT"
go run ./cmd/cliente -servidor localhost:8080
```

Ao cadastrar ou autenticar um usuário, o servidor cria/recupera sua carteira, registra a chave pública no Fabric e armazena a chave privada somente no cofre AES-GCM. O JSON de usuários guarda apenas o endereço público.

## 9. Cenário manual de ponta a ponta em uma empresa

Com o servidor e o cliente em execução:

1. Cadastre um usuário com perfil motorista e publique uma carona com preço, por exemplo, `R$ 25,00`.
2. Encerre a sessão e cadastre um usuário passageiro.
3. Consulte o saldo: com `VAIJUNTO_LEDGER_CREDITO_INICIAL=30000`, o passageiro terá 300 VJC de crédito de laboratório, caso seja uma carteira nova.
4. Busque o itinerário e confirme a reserva.
5. Consulte o saldo novamente. O total da reserva deve sair do disponível e aparecer como bloqueado.
6. Consulte as reservas e copie o ID da transação e o ID do trecho no formato `empresa/carona/índice`.
7. Escolha **5. Confirmar trecho concluído** e informe os dois IDs.
8. Consulte o saldo do motorista: deve ter recebido somente o valor daquele trecho. O saldo bloqueado do passageiro deve diminuir no mesmo valor.
9. Para testar reembolso, crie outra reserva com dois trechos, confirme somente um e cancele pelo ID global da transação. O trecho já pago permanece pago e o restante bloqueado volta ao passageiro.

Ao confirmar todos os trechos, o escrow fica liquidado. Um escrow totalmente liquidado não pode ser cancelado.

## 10. Testar com duas ou três empresas

Para um ensaio com três processos na mesma máquina, mantenha os exports `VAIJUNTO_FABRIC_*` da seção 6 no ambiente de cada terminal. Inicie cada processo em um terminal separado, sempre na raiz do projeto. Gere uma chave mestra diferente para cada empresa e guarde-a; abaixo os caminhos são apenas exemplos.

Terminal A:

```bash
cd "$PROJECT"
export VAIJUNTO_EMPRESA_ID=empresa-a
export VAIJUNTO_ENDERECO=:8080
export VAIJUNTO_REST_ENDERECO=:8085
export VAIJUNTO_ARQUIVO_DADOS="$PROJECT/dados/empresa-a.json"
export VAIJUNTO_WALLET_VAULT="$PROJECT/dados/carteiras-a.enc"
export VAIJUNTO_WALLET_MASTER_KEY="$(openssl rand -hex 32)"
printf 'Guarde a chave da empresa-a em local seguro: %s\n' "$VAIJUNTO_WALLET_MASTER_KEY"
export VAIJUNTO_PEERS="empresa-b=http://localhost:8086,empresa-c=http://localhost:8087"
export VAIJUNTO_LEDGER_ENABLED=1
export VAIJUNTO_LEDGER_CREDITO_INICIAL=30000
go run -tags fabric ./cmd/servidor
```

Terminal B:

```bash
cd "$PROJECT"
export VAIJUNTO_EMPRESA_ID=empresa-b
export VAIJUNTO_ENDERECO=:8081
export VAIJUNTO_REST_ENDERECO=:8086
export VAIJUNTO_ARQUIVO_DADOS="$PROJECT/dados/empresa-b.json"
export VAIJUNTO_WALLET_VAULT="$PROJECT/dados/carteiras-b.enc"
export VAIJUNTO_WALLET_MASTER_KEY="$(openssl rand -hex 32)"
printf 'Guarde a chave da empresa-b em local seguro: %s\n' "$VAIJUNTO_WALLET_MASTER_KEY"
export VAIJUNTO_PEERS="empresa-a=http://localhost:8085,empresa-c=http://localhost:8087"
export VAIJUNTO_LEDGER_ENABLED=1
export VAIJUNTO_LEDGER_CREDITO_INICIAL=30000
go run -tags fabric ./cmd/servidor
```

Terminal C:

```bash
cd "$PROJECT"
export VAIJUNTO_EMPRESA_ID=empresa-c
export VAIJUNTO_ENDERECO=:8082
export VAIJUNTO_REST_ENDERECO=:8087
export VAIJUNTO_ARQUIVO_DADOS="$PROJECT/dados/empresa-c.json"
export VAIJUNTO_WALLET_VAULT="$PROJECT/dados/carteiras-c.enc"
export VAIJUNTO_WALLET_MASTER_KEY="$(openssl rand -hex 32)"
printf 'Guarde a chave da empresa-c em local seguro: %s\n' "$VAIJUNTO_WALLET_MASTER_KEY"
export VAIJUNTO_PEERS="empresa-a=http://localhost:8085,empresa-b=http://localhost:8086"
export VAIJUNTO_LEDGER_ENABLED=1
export VAIJUNTO_LEDGER_CREDITO_INICIAL=30000
go run -tags fabric ./cmd/servidor
```

Nesse cenário de laboratório, os três processos podem acessar o mesmo peer Org1 do `test-network`. É apenas uma forma simples de testar o protocolo e não representa três organizações Fabric independentes. Para conectar um cliente à empresa B ou C, execute em outro terminal:

```bash
go run ./cmd/cliente -servidor localhost:8081
# ou
go run ./cmd/cliente -servidor localhost:8082
```

Cadastre um motorista em cada empresa e publique trechos consecutivos. O passageiro deve conectar-se à empresa coordenadora. Depois da confirmação da reserva, o valor total deve aparecer bloqueado num único escrow; a confirmação de cada trecho paga a carteira do motorista daquele trecho. O cancelamento pelo ID global deve remover os trechos em todos os participantes e reembolsar somente o restante.

Derrube temporariamente uma empresa participante e tente cancelar. O resultado pode aparecer como `CANCELAMENTO_PENDENTE`. Reative a empresa: o coordenador tenta recuperar o estado automaticamente a cada cinco segundos. Preserve o JSON da coordenadora, os arquivos dos cofres e as mesmas chaves mestras para que a recuperação sobreviva a reinícios.

## 11. Diagnóstico

| Erro | Verificação |
|---|---|
| `connection refused` em `localhost:7051` | Verifique containers, rede e porta do peer. |
| Falha em `ca.crt`, `signcerts` ou `keystore` | Confira caminho de crypto material e variáveis Fabric. |
| `chaincode definition not found` | Confira canal, nome e sequência confirmada do chaincode. |
| `go: missing go.sum entry` | Rode `go mod tidy` no módulo correspondente. |
| DNS para `proxy.golang.org` | Corrija a conectividade/DNS do WSL2; não há vendor no ZIP. |
| `nonce incorreto` | Reconsulte nonce/saldo; não crie novo ID sem reconciliar a operação anterior. |
| Resultado desconhecido após timeout | Consulte `GetOperation`/escrow com o mesmo ID idempotente antes de tentar novamente. |
| Carteira do motorista ausente | O motorista precisa autenticar-se no servidor da própria empresa com o ledger habilitado. |
| `VAIJUNTO_WALLET_MASTER_KEY` inválida | Use exatamente 64 caracteres hexadecimais (32 bytes). |

## 12. O que ainda precisa de validação externa

Os testes gerais não comprovam a integração com os serviços Hyperledger. A validação final depende de: baixar as dependências oficiais, compilar o módulo do chaincode, compilar o Gateway real, implantar o chaincode atualizado e executar o teste de integração em uma rede ativa.

A topologia final de três organizações, certificados definitivos, política de endosso, governança de emissão, custódia de produção e decisão econômica sobre a taxa BRL/VJC continuam fora deste MVP local.
