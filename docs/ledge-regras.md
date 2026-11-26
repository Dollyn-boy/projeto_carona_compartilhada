# Ledge distribuído entre empresas

No VaiJunto, ele deverá registrar pelo menos:
- Criação e distribuição dos créditos.
- Transferências entre usuários.
- Bloqueios financeiros de reservas.
- Pagamentos aos motoristas.
- Reembolsos e retenções.
- Avaliações e ocorrências.

##  Moeda

O consórcio terá seu token próprio chamado VJcoin, ela só possui valores inteiros, e pode representar 100 unidades mínimas.
Quanto à emissão, a quantidade inicial é definida no bloco gênese, que será o primeiro bloco da blockchain e conterá a distribuição inicial dos créditos.

##  Identidade financera

Carteira de usuário associada à uma chave pública, a carteira poderá ser utilizada independentemente da empresa na qual o usuário está cadastrado. (Ed25519)

O funcionamento será:
- João possui a chave privada e utiliza-a para assinar operações.
- A rede recebe a operação acompanhada da assinatura.
- Os nós utilizam a chave pública para verificar a autorização.
- O endereço da carteira identifica a conta no ledger.

O endereço registrado na chave pública é o id financeiro global.

## Histórico	
Blockchain replicada e persistida em cada empresa. O modelo financeiro para saldos é o de contas.

Cada carteira deve possui um contador de sequência de transações, chamado NonceTransacao

## Consenso	

Prova de Trabalho, conforme a abordagem estudada no artigo do Bitcoin.
O projeto exige que os créditos sejam comprometidos no momento da confirmação da reserva e só sejam liberados aos motoristas após a conclusão da viagem.

## Cancelamentos	
Regras determinísticas compartilhadas e executadas durante a validação das transações.

## Reputação

Registros assinados, permanentes e vinculados à identidade pública do usuário.