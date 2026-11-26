package main

import (
	"crypto/ed25519"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"

	"github.com/hyperledger/fabric-contract-api-go/contractapi"
)

const adminMSP = "Org1MSP" // configuração provisória para a rede de demonstração; revisar na rede VaiJunto.

const maxInt64 = int64(^uint64(0) >> 1)

func addCredits(current, amount int64) (int64, error) {
	if current < 0 || amount < 0 || current > maxInt64-amount {
		return 0, fmt.Errorf("saldo excede o limite suportado")
	}
	return current + amount, nil
}

type LedgerContract struct{ contractapi.Contract }

type TransferRecord struct {
	ID     string `json:"id"`
	From   string `json:"from"`
	To     string `json:"to"`
	Amount int64  `json:"amount"`
	Nonce  uint64 `json:"nonce"`
	Type   string `json:"type"`
}
type Escrow struct {
	ID        string   `json:"id"`
	Passenger string   `json:"passenger"`
	Amount    int64    `json:"amount"`
	Status    string   `json:"status"`
	Outputs   []Payout `json:"outputs,omitempty"`
}
type Payout struct {
	Address string `json:"address"`
	Amount  int64  `json:"amount"`
}
type signedPayload struct {
	ID     string `json:"id"`
	From   string `json:"from"`
	To     string `json:"to"`
	Amount int64  `json:"amount"`
	Nonce  uint64 `json:"nonce"`
}
type signedEscrowPayload struct {
	ID        string `json:"id"`
	Passenger string `json:"passenger"`
	Amount    int64  `json:"amount"`
	Nonce     uint64 `json:"nonce"`
}
type signedCancelPayload struct {
	ID        string `json:"id"`
	Passenger string `json:"passenger"`
	Nonce     uint64 `json:"nonce"`
}

func putJSON(ctx contractapi.TransactionContextInterface, key string, value interface{}) error {
	b, e := json.Marshal(value)
	if e != nil {
		return e
	}
	return ctx.GetStub().PutState(key, b)
}
func getJSON(ctx contractapi.TransactionContextInterface, key string, value interface{}) error {
	b, e := ctx.GetStub().GetState(key)
	if e != nil {
		return e
	}
	if b == nil {
		return fmt.Errorf("registro %s não encontrado", key)
	}
	return json.Unmarshal(b, value)
}
func (c *LedgerContract) CreateWallet(ctx contractapi.TransactionContextInterface, publicKeyHex string) (string, error) {
	address, err := addressFromPublicKey(publicKeyHex)
	if err != nil {
		return "", err
	}
	exists, err := ctx.GetStub().GetState(walletKey(address))
	if err != nil {
		return "", err
	}
	if exists != nil {
		return "", fmt.Errorf("carteira já existe")
	}
	w := Wallet{Address: address, PublicKeyHex: strings.ToLower(publicKeyHex), CreatedBy: ctx.GetClientIdentity().GetID()}
	if err = putJSON(ctx, walletKey(address), &w); err != nil {
		return "", err
	}
	return address, nil
}
func (c *LedgerContract) GetWallet(ctx contractapi.TransactionContextInterface, address string) (*Wallet, error) {
	var w Wallet
	err := getJSON(ctx, walletKey(address), &w)
	return &w, err
}
func (c *LedgerContract) GetBalance(ctx contractapi.TransactionContextInterface, address string) (string, error) {
	w, e := c.GetWallet(ctx, address)
	if e != nil {
		return "", e
	}
	return fmt.Sprintf("disponivel=%d bloqueado=%d", w.Balance, w.Locked), nil
}
func verify(pubHex, sigHex string, payload interface{}) error {
	pub, e := hex.DecodeString(pubHex)
	if e != nil {
		return e
	}
	sig, e := hex.DecodeString(sigHex)
	if e != nil {
		return e
	}
	b, e := json.Marshal(payload)
	if e != nil {
		return e
	}
	if len(pub) != ed25519.PublicKeySize || !ed25519.Verify(ed25519.PublicKey(pub), b, sig) {
		return fmt.Errorf("assinatura inválida")
	}
	return nil
}
func (c *LedgerContract) Transfer(ctx contractapi.TransactionContextInterface, id, from, to string, amount int64, nonce uint64, signatureHex string) error {
	if id == "" || from == to || amount <= 0 {
		return fmt.Errorf("parâmetros inválidos")
	}
	existing, e := ctx.GetStub().GetState("tx:" + id)
	if e != nil {
		return e
	}
	if existing != nil {
		return fmt.Errorf("ID de transação já utilizado")
	}
	var a, b Wallet
	if e := getJSON(ctx, walletKey(from), &a); e != nil {
		return e
	}
	if e := getJSON(ctx, walletKey(to), &b); e != nil {
		return e
	}
	if nonce != a.NextNonce {
		return fmt.Errorf("nonce incorreto: esperado %d", a.NextNonce)
	}
	p := signedPayload{id, from, to, amount, nonce}
	if e := verify(a.PublicKeyHex, signatureHex, p); e != nil {
		return e
	}
	if a.Balance < amount {
		return fmt.Errorf("saldo insuficiente")
	}
	novoSaldoDestino, e := addCredits(b.Balance, amount)
	if e != nil {
		return e
	}
	a.Balance -= amount
	b.Balance = novoSaldoDestino
	a.NextNonce++
	r := TransferRecord{id, from, to, amount, nonce, "transfer"}
	if e := putJSON(ctx, walletKey(from), &a); e != nil {
		return e
	}
	if e := putJSON(ctx, walletKey(to), &b); e != nil {
		return e
	}
	return putJSON(ctx, "tx:"+id, &r)
}
func (c *LedgerContract) Mint(ctx contractapi.TransactionContextInterface, id, to string, amount int64) error {
	msp, e := ctx.GetClientIdentity().GetMSPID()
	if e != nil {
		return e
	}
	if msp != adminMSP {
		return fmt.Errorf("somente MSP administrativo %s pode emitir créditos", adminMSP)
	}
	if id == "" || amount <= 0 {
		return fmt.Errorf("parâmetros inválidos")
	}
	if old, e := ctx.GetStub().GetState("tx:" + id); e != nil {
		return e
	} else if old != nil {
		return fmt.Errorf("ID já utilizado")
	}
	var w Wallet
	if e = getJSON(ctx, walletKey(to), &w); e != nil {
		return e
	}
	novoSaldo, e := addCredits(w.Balance, amount)
	if e != nil {
		return e
	}
	w.Balance = novoSaldo
	if e = putJSON(ctx, walletKey(to), &w); e != nil {
		return e
	}
	return putJSON(ctx, "tx:"+id, &TransferRecord{id, "GENESIS", to, amount, 0, "mint"})
}
func (c *LedgerContract) CreateEscrow(ctx contractapi.TransactionContextInterface, id, passenger string, amount int64, nonce uint64, signatureHex string) error {
	if id == "" || amount <= 0 {
		return fmt.Errorf("parâmetros inválidos")
	}
	if old, e := ctx.GetStub().GetState("escrow:" + id); e != nil {
		return e
	} else if old != nil {
		return fmt.Errorf("escrow já existe")
	}
	var w Wallet
	if e := getJSON(ctx, walletKey(passenger), &w); e != nil {
		return e
	}
	if nonce != w.NextNonce {
		return fmt.Errorf("nonce incorreto: esperado %d", w.NextNonce)
	}
	p := signedEscrowPayload{id, passenger, amount, nonce}
	if e := verify(w.PublicKeyHex, signatureHex, p); e != nil {
		return e
	}
	if w.Balance < amount {
		return fmt.Errorf("saldo insuficiente")
	}
	novoBloqueado, e := addCredits(w.Locked, amount)
	if e != nil {
		return e
	}
	w.Balance -= amount
	w.Locked = novoBloqueado
	w.NextNonce++
	if e := putJSON(ctx, walletKey(passenger), &w); e != nil {
		return e
	}
	return putJSON(ctx, "escrow:"+id, &Escrow{id, passenger, amount, "LOCKED", nil})
}
func (c *LedgerContract) SettleEscrow(ctx contractapi.TransactionContextInterface, id string, payoutsJSON string) error {
	if e := requireAdmin(ctx); e != nil {
		return e
	}
	var es Escrow
	if e := getJSON(ctx, "escrow:"+id, &es); e != nil {
		return e
	}
	if es.Status != "LOCKED" {
		return fmt.Errorf("escrow não está bloqueado")
	}
	var payouts []Payout
	if e := json.Unmarshal([]byte(payoutsJSON), &payouts); e != nil {
		return e
	}
	if len(payouts) == 0 {
		return fmt.Errorf("a distribuição precisa conter ao menos um destinatário")
	}
	var total int64
	seen := make(map[string]struct{}, len(payouts))
	for _, p := range payouts {
		if p.Amount <= 0 || p.Address == "" || p.Address == es.Passenger {
			return fmt.Errorf("destinatário ou valor de payout inválido")
		}
		if _, exists := seen[p.Address]; exists {
			return fmt.Errorf("destinatário repetido na distribuição: %s", p.Address)
		}
		seen[p.Address] = struct{}{}
		var addErr error
		total, addErr = addCredits(total, p.Amount)
		if addErr != nil {
			return addErr
		}
	}
	if total != es.Amount {
		return fmt.Errorf("distribuição (%d) deve ser igual ao escrow (%d)", total, es.Amount)
	}
	for _, p := range payouts {
		var w Wallet
		if e := getJSON(ctx, walletKey(p.Address), &w); e != nil {
			return e
		}
		novoSaldo, e := addCredits(w.Balance, p.Amount)
		if e != nil {
			return e
		}
		w.Balance = novoSaldo
		if e := putJSON(ctx, walletKey(p.Address), &w); e != nil {
			return e
		}
	}
	var passenger Wallet
	if e := getJSON(ctx, walletKey(es.Passenger), &passenger); e != nil {
		return e
	}
	if passenger.Locked < es.Amount {
		return fmt.Errorf("saldo bloqueado inconsistente para o escrow")
	}
	passenger.Locked -= es.Amount
	if e := putJSON(ctx, walletKey(es.Passenger), &passenger); e != nil {
		return e
	}
	es.Status = "SETTLED"
	es.Outputs = payouts
	return putJSON(ctx, "escrow:"+id, &es)
}
func (c *LedgerContract) RefundEscrow(ctx contractapi.TransactionContextInterface, id string) error {
	if e := requireAdmin(ctx); e != nil {
		return e
	}
	var es Escrow
	if e := getJSON(ctx, "escrow:"+id, &es); e != nil {
		return e
	}
	if es.Status != "LOCKED" {
		return fmt.Errorf("escrow não está bloqueado")
	}
	var w Wallet
	if e := getJSON(ctx, walletKey(es.Passenger), &w); e != nil {
		return e
	}
	if w.Locked < es.Amount {
		return fmt.Errorf("saldo bloqueado inconsistente para o escrow")
	}
	novoSaldo, e := addCredits(w.Balance, es.Amount)
	if e != nil {
		return e
	}
	w.Locked -= es.Amount
	w.Balance = novoSaldo
	if e := putJSON(ctx, walletKey(es.Passenger), &w); e != nil {
		return e
	}
	es.Status = "REFUNDED"
	return putJSON(ctx, "escrow:"+id, &es)
}
func (c *LedgerContract) GetEscrow(ctx contractapi.TransactionContextInterface, id string) (*Escrow, error) {
	var e Escrow
	err := getJSON(ctx, "escrow:"+id, &e)
	return &e, err
}
func (c *LedgerContract) GetTransaction(ctx contractapi.TransactionContextInterface, id string) (string, error) {
	b, e := ctx.GetStub().GetState("tx:" + id)
	if e != nil {
		return "", e
	}
	if b == nil {
		return "", fmt.Errorf("transação não encontrada")
	}
	return string(b), nil
}
func requireAdmin(ctx contractapi.TransactionContextInterface) error {
	msp, e := ctx.GetClientIdentity().GetMSPID()
	if e != nil {
		return e
	}
	if msp != adminMSP {
		return fmt.Errorf("somente MSP administrativo %s", adminMSP)
	}
	return nil
}
func (c *LedgerContract) GetNextNonce(ctx contractapi.TransactionContextInterface, address string) (string, error) {
	w, e := c.GetWallet(ctx, address)
	if e != nil {
		return "", e
	}
	return strconv.FormatUint(w.NextNonce, 10), nil
}
