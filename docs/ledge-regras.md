# Ledger distribuído entre empresas — documento legado

> **Status:** substituído pela arquitetura de integração com Hyperledger Fabric.
> Use [`decisoes-ledger.md`](decisoes-ledger.md) como fonte atual das decisões e
> [`arquitetura-ledger-fabric.md`](arquitetura-ledger-fabric.md) para os fluxos.

Este arquivo registrava a proposta inicial do ledger do VaiJunto: token VJcoin,
carteiras Ed25519, modelo de contas, nonce por carteira, genesis, escrow,
cancelamentos e reputação. A proposta original previa Prova de Trabalho.

A decisão atual é utilizar **Hyperledger Fabric**: o consenso e a ordenação
serão responsabilidade do serviço de ordenação Fabric (Raft na primeira
configuração), e não haverá mineração/Proof of Work implementada pela aplicação.

Os conceitos de VJcoin, unidades mínimas, carteira global Ed25519, bloqueio de
créditos na reserva e registro append-only de reputação foram mantidos, mas
detalhados e ajustados no documento de decisões atual.
