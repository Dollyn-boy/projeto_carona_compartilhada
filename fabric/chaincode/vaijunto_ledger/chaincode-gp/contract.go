package main

import (
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"math"
	"strconv"
	"strings"
	"time"

	"github.com/hyperledger/fabric-contract-api-go/contractapi"
)

// Os três administradores de empresa podem provisionar créditos no ambiente
// acadêmico. A identidade precisa ter OU=admin no certificado X.509. Em
// produção, a emissão deve ser limitada a políticas de tesouraria aprovadas.
var adminMSPs = map[string]bool{"OrgAMSP": true, "OrgBMSP": true, "OrgCMSP": true}

type LedgerContract struct{ contractapi.Contract }

type Wallet struct {
	Address      string `json:"address"`
	PublicKeyHex string `json:"publicKeyHex"`
	Balance      int64  `json:"balance"`
	Locked       int64  `json:"locked"`
	NextNonce    uint64 `json:"nextNonce"`
	CreatedBy    string `json:"createdBy"`
	CreatedAt    string `json:"createdAt"`
}

type FinancialLeg struct {
	IDTrecho          string `json:"idTrecho"`
	EmpresaID         string `json:"empresaId"`
	CarteiraMotorista string `json:"carteiraMotorista"`
	Valor             int64  `json:"valor"`
	Concluida         bool   `json:"concluida"`
	TxID              string `json:"txId,omitempty"`
	Liquidada         bool   `json:"liquidada"`
	PagamentoTxID     string `json:"pagamentoTxId,omitempty"`
}

type Escrow struct {
	IDReserva    string         `json:"idReserva"`
	Pagador      string         `json:"pagador"`
	ValorTotal   int64          `json:"valorTotal"`
	Restante     int64          `json:"restante"`
	Reembolsado  int64          `json:"reembolsado"`
	Estado       string         `json:"estado"`
	Pernas       []FinancialLeg `json:"pernas"`
	CriadoEm     string         `json:"criadoEm"`
	AtualizadoEm string         `json:"atualizadoEm"`
}

type OperationRecord struct {
	IDOperacao   string         `json:"idOperacao"`
	Tipo         string         `json:"tipo"`
	IDReserva    string         `json:"idReserva,omitempty"`
	IDTrecho     string         `json:"idTrecho,omitempty"`
	Carteira     string         `json:"carteira,omitempty"`
	Valor        int64          `json:"valor,omitempty"`
	Estado       string         `json:"estado"`
	Fingerprint  string         `json:"fingerprint"`
	TxID         string         `json:"txId"`
	ConfirmadoEm string         `json:"confirmadoEm"`
	Pagamentos   []PayoutRecord `json:"pagamentos,omitempty"`
}

type PayoutRecord struct {
	IDTrecho string `json:"idTrecho"`
	Carteira string `json:"carteira"`
	Valor    int64  `json:"valor"`
}

type WalletHistoryEntry struct {
	TxID       string `json:"txId"`
	Timestamp  string `json:"timestamp"`
	Disponivel int64  `json:"disponivel"`
	Bloqueado  int64  `json:"bloqueado"`
	Excluido   bool   `json:"excluido"`
}

type registerWalletPayload struct {
	IDOperacao   string `json:"idOperacao"`
	PublicKeyHex string `json:"publicKeyHex"`
}
type transferPayload struct {
	ID     string `json:"id"`
	From   string `json:"from"`
	To     string `json:"to"`
	Amount int64  `json:"amount"`
	Nonce  uint64 `json:"nonce"`
}
type createEscrowPayload struct {
	IDOperacao string         `json:"idOperacao"`
	IDReserva  string         `json:"idReserva"`
	Pagador    string         `json:"pagador"`
	ValorTotal int64          `json:"valorTotal"`
	Pernas     []FinancialLeg `json:"pernas"`
	Nonce      uint64         `json:"nonce"`
}
type completeLegPayload struct {
	IDOperacao string `json:"idOperacao"`
	IDReserva  string `json:"idReserva"`
	IDTrecho   string `json:"idTrecho"`
	Passageiro string `json:"passageiro"`
	Nonce      uint64 `json:"nonce"`
}
type refundEscrowPayload struct {
	IDOperacao string `json:"idOperacao"`
	IDReserva  string `json:"idReserva"`
	Pagador    string `json:"pagador"`
	Nonce      uint64 `json:"nonce"`
}
type mintPayload struct {
	ID     string `json:"id"`
	To     string `json:"to"`
	Amount int64  `json:"amount"`
}

func walletKey(address string) string   { return "wallet:" + address }
func escrowKey(idReserva string) string { return "escrow:" + idReserva }
func operationKey(id string) string     { return "op:" + id }

func marshal(value interface{}) ([]byte, error) { return json.Marshal(value) }
func putJSON(ctx contractapi.TransactionContextInterface, key string, value interface{}) error {
	b, err := marshal(value)
	if err != nil {
		return err
	}
	return ctx.GetStub().PutState(key, b)
}
func getJSON(ctx contractapi.TransactionContextInterface, key string, value interface{}) error {
	b, err := ctx.GetStub().GetState(key)
	if err != nil {
		return err
	}
	if b == nil {
		return fmt.Errorf("registro %s não encontrado", key)
	}
	return json.Unmarshal(b, value)
}
func txTimestamp(ctx contractapi.TransactionContextInterface) (string, error) {
	ts, err := ctx.GetStub().GetTxTimestamp()
	if err != nil {
		return "", fmt.Errorf("timestamp da transação indisponível: %w", err)
	}
	if ts == nil {
		return "", fmt.Errorf("timestamp da transação ausente")
	}
	return time.Unix(ts.Seconds, int64(ts.Nanos)).UTC().Format(time.RFC3339Nano), nil
}
func fingerprint(value interface{}) (string, error) {
	b, err := marshal(value)
	if err != nil {
		return "", err
	}
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:]), nil
}
func checkIdempotency(ctx contractapi.TransactionContextInterface, id, kind, fp string) (string, bool, error) {
	if strings.TrimSpace(id) == "" {
		return "", false, fmt.Errorf("ID de operação obrigatório")
	}
	b, err := ctx.GetStub().GetState(operationKey(id))
	if err != nil {
		return "", false, err
	}
	if b == nil {
		return "", false, nil
	}
	var previous OperationRecord
	if err := json.Unmarshal(b, &previous); err != nil {
		return "", false, err
	}
	if previous.Tipo != kind || previous.Fingerprint != fp {
		return "", false, fmt.Errorf("ID de operação %s já utilizado com conteúdo diferente", id)
	}
	encoded, err := marshal(&previous)
	return string(encoded), true, err
}
func saveOperation(ctx contractapi.TransactionContextInterface, op OperationRecord) (string, error) {
	op.TxID = ctx.GetStub().GetTxID()
	confirmedAt, err := txTimestamp(ctx)
	if err != nil {
		return "", err
	}
	op.ConfirmadoEm = confirmedAt
	b, err := marshal(&op)
	if err != nil {
		return "", err
	}
	if err := ctx.GetStub().PutState(operationKey(op.IDOperacao), b); err != nil {
		return "", err
	}
	// Mantém a chave tx: por compatibilidade com ferramentas de diagnóstico.
	if err := ctx.GetStub().PutState("tx:"+op.IDOperacao, b); err != nil {
		return "", err
	}
	return string(b), nil
}
func addAmount(current, amount int64) (int64, error) {
	if current < 0 || amount < 0 || current > math.MaxInt64-amount {
		return 0, fmt.Errorf("saldo excede o limite suportado")
	}
	return current + amount, nil
}

func incrementNonce(current uint64) (uint64, error) {
	if current == math.MaxUint64 {
		return 0, fmt.Errorf("nonce excedeu o limite suportado")
	}
	return current + 1, nil
}
func verify(publicKeyHex, signatureHex string, payload interface{}) error {
	publicKey, err := hex.DecodeString(publicKeyHex)
	if err != nil {
		return fmt.Errorf("chave pública inválida: %w", err)
	}
	signature, err := hex.DecodeString(signatureHex)
	if err != nil {
		return fmt.Errorf("assinatura inválida: %w", err)
	}
	message, err := marshal(payload)
	if err != nil {
		return err
	}
	if len(publicKey) != ed25519.PublicKeySize || len(signature) != ed25519.SignatureSize ||
		!ed25519.Verify(ed25519.PublicKey(publicKey), message, signature) {
		return fmt.Errorf("assinatura inválida")
	}
	return nil
}
func requireAdmin(ctx contractapi.TransactionContextInterface) error {
	identity := ctx.GetClientIdentity()
	msp, err := identity.GetMSPID()
	if err != nil {
		return err
	}
	if !adminMSPs[msp] {
		return fmt.Errorf("MSP %s não participa da governança de emissão", msp)
	}
	certificate, err := identity.GetX509Certificate()
	if err != nil {
		return fmt.Errorf("não foi possível verificar o certificado administrativo: %w", err)
	}
	isAdmin := false
	for _, organizationalUnit := range certificate.Subject.OrganizationalUnit {
		if strings.EqualFold(organizationalUnit, "admin") {
			isAdmin = true
			break
		}
	}
	if !isAdmin {
		return fmt.Errorf("a emissão de créditos exige certificado com OU=admin")
	}
	return nil
}

// RegisterWallet registra uma chave pública somente após prova de posse.
// O endereço é vjc_ + SHA-256(chave pública Ed25519 em bytes).
func (c *LedgerContract) RegisterWallet(ctx contractapi.TransactionContextInterface, idOperacao, publicKeyHex, signatureHex string) (string, error) {
	publicKeyHex = strings.ToLower(strings.TrimSpace(publicKeyHex))
	address, err := addressFromPublicKey(publicKeyHex)
	if err != nil {
		return "", err
	}
	payload := registerWalletPayload{IDOperacao: idOperacao, PublicKeyHex: publicKeyHex}
	fp, err := fingerprint(payload)
	if err != nil {
		return "", err
	}
	if previous, found, err := checkIdempotency(ctx, idOperacao, "register_wallet", fp); err != nil || found {
		return previous, err
	}
	if err := verify(publicKeyHex, signatureHex, payload); err != nil {
		return "", err
	}
	var existing Wallet
	if err := getJSON(ctx, walletKey(address), &existing); err == nil {
		if existing.PublicKeyHex != publicKeyHex {
			return "", fmt.Errorf("endereço já associado a outra chave")
		}
	} else if !strings.Contains(err.Error(), "não encontrado") {
		return "", err
	} else {
		createdAt, err := txTimestamp(ctx)
		if err != nil {
			return "", err
		}
		createdBy, err := ctx.GetClientIdentity().GetID()
		if err != nil {
			return "", fmt.Errorf("identidade Fabric indisponível: %w", err)
		}
		wallet := Wallet{Address: address, PublicKeyHex: publicKeyHex, CreatedBy: createdBy, CreatedAt: createdAt}
		if err := putJSON(ctx, walletKey(address), &wallet); err != nil {
			return "", err
		}
	}
	return saveOperation(ctx, OperationRecord{IDOperacao: idOperacao, Tipo: "register_wallet", Carteira: address, Estado: "CONFIRMADA", Fingerprint: fp})
}

func (c *LedgerContract) GetWallet(ctx contractapi.TransactionContextInterface, address string) (*Wallet, error) {
	var wallet Wallet
	if err := getJSON(ctx, walletKey(address), &wallet); err != nil {
		return nil, err
	}
	return &wallet, nil
}
func (c *LedgerContract) GetBalance(ctx contractapi.TransactionContextInterface, address string) (string, error) {
	wallet, err := c.GetWallet(ctx, address)
	if err != nil {
		return "", err
	}
	return fmt.Sprintf("disponivel=%d bloqueado=%d", wallet.Balance, wallet.Locked), nil
}
func (c *LedgerContract) GetNextNonce(ctx contractapi.TransactionContextInterface, address string) (string, error) {
	wallet, err := c.GetWallet(ctx, address)
	if err != nil {
		return "", err
	}
	return strconv.FormatUint(wallet.NextNonce, 10), nil
}

// Transfer movimenta créditos atomicamente. Reenvios com o mesmo ID e payload
// retornam o recibo original antes da validação do nonce.
func (c *LedgerContract) Transfer(ctx contractapi.TransactionContextInterface, id, from, to string, amount int64, nonce uint64, signatureHex string) (string, error) {
	payload := transferPayload{ID: id, From: from, To: to, Amount: amount, Nonce: nonce}
	fp, err := fingerprint(payload)
	if err != nil {
		return "", err
	}
	if previous, found, err := checkIdempotency(ctx, id, "transfer", fp); err != nil || found {
		return previous, err
	}
	if id == "" || from == "" || to == "" || from == to || amount <= 0 {
		return "", fmt.Errorf("parâmetros inválidos para transferência")
	}
	var source, destination Wallet
	if err := getJSON(ctx, walletKey(from), &source); err != nil {
		return "", err
	}
	if err := getJSON(ctx, walletKey(to), &destination); err != nil {
		return "", err
	}
	if nonce != source.NextNonce {
		return "", fmt.Errorf("nonce incorreto: esperado %d", source.NextNonce)
	}
	if err := verify(source.PublicKeyHex, signatureHex, payload); err != nil {
		return "", err
	}
	if source.Balance < amount {
		return "", fmt.Errorf("saldo insuficiente")
	}
	newDestination, err := addAmount(destination.Balance, amount)
	if err != nil {
		return "", err
	}
	nextNonce, err := incrementNonce(source.NextNonce)
	if err != nil {
		return "", err
	}
	source.Balance -= amount
	source.NextNonce = nextNonce
	destination.Balance = newDestination
	if err := putJSON(ctx, walletKey(from), &source); err != nil {
		return "", err
	}
	if err := putJSON(ctx, walletKey(to), &destination); err != nil {
		return "", err
	}
	return saveOperation(ctx, OperationRecord{IDOperacao: id, Tipo: "transfer", Carteira: from, Valor: amount, Estado: "CONFIRMADA", Fingerprint: fp})
}

// Mint é uma ferramenta administrativa para genesis e testes locais. Nunca
// deve ser autorizado para identidades comuns ou permanecer liberado na rede
// operacional sem uma política formal de emissão.
func (c *LedgerContract) Mint(ctx contractapi.TransactionContextInterface, id, to string, amount int64) (string, error) {
	if err := requireAdmin(ctx); err != nil {
		return "", err
	}
	payload := mintPayload{ID: id, To: to, Amount: amount}
	fp, err := fingerprint(payload)
	if err != nil {
		return "", err
	}
	if previous, found, err := checkIdempotency(ctx, id, "mint", fp); err != nil || found {
		return previous, err
	}
	if id == "" || to == "" || amount <= 0 {
		return "", fmt.Errorf("parâmetros inválidos para emissão")
	}
	var wallet Wallet
	if err := getJSON(ctx, walletKey(to), &wallet); err != nil {
		return "", err
	}
	newBalance, err := addAmount(wallet.Balance, amount)
	if err != nil {
		return "", err
	}
	wallet.Balance = newBalance
	if err := putJSON(ctx, walletKey(to), &wallet); err != nil {
		return "", err
	}
	return saveOperation(ctx, OperationRecord{IDOperacao: id, Tipo: "mint", Carteira: to, Valor: amount, Estado: "CONFIRMADA", Fingerprint: fp})
}

// CreateEscrow bloqueia o valor total e grava a distribuição por trecho.
// Cada perna só poderá ser paga quando o passageiro confirmar sua conclusão.
func (c *LedgerContract) CreateEscrow(ctx contractapi.TransactionContextInterface, idOperacao, idReserva, pagador string, valorTotal int64, pernasJSON string, nonce uint64, signatureHex string) (string, error) {
	var legs []FinancialLeg
	if err := json.Unmarshal([]byte(pernasJSON), &legs); err != nil {
		return "", fmt.Errorf("pernas inválidas: %w", err)
	}
	for i := range legs {
		legs[i].Concluida = false
		legs[i].TxID = ""
		legs[i].Liquidada = false
		legs[i].PagamentoTxID = ""
	}
	payload := createEscrowPayload{IDOperacao: idOperacao, IDReserva: idReserva, Pagador: pagador, ValorTotal: valorTotal, Pernas: legs, Nonce: nonce}
	fp, err := fingerprint(payload)
	if err != nil {
		return "", err
	}
	if previous, found, err := checkIdempotency(ctx, idOperacao, "create_escrow", fp); err != nil || found {
		return previous, err
	}
	if idOperacao == "" || idReserva == "" || pagador == "" || valorTotal <= 0 || len(legs) == 0 {
		return "", fmt.Errorf("dados de escrow inválidos")
	}
	var sum int64
	seen := make(map[string]struct{}, len(legs))
	for _, leg := range legs {
		if strings.TrimSpace(leg.IDTrecho) == "" || strings.TrimSpace(leg.EmpresaID) == "" || strings.TrimSpace(leg.CarteiraMotorista) == "" || leg.Valor <= 0 {
			return "", fmt.Errorf("perna financeira contém campo vazio ou valor inválido")
		}
		if leg.CarteiraMotorista == pagador {
			return "", fmt.Errorf("passageiro não pode ser destinatário de uma perna")
		}
		if _, exists := seen[leg.IDTrecho]; exists {
			return "", fmt.Errorf("trecho repetido no escrow: %s", leg.IDTrecho)
		}
		seen[leg.IDTrecho] = struct{}{}
		sum, err = addAmount(sum, leg.Valor)
		if err != nil {
			return "", err
		}
		var driver Wallet
		if err := getJSON(ctx, walletKey(leg.CarteiraMotorista), &driver); err != nil {
			return "", fmt.Errorf("carteira do motorista %s: %w", leg.CarteiraMotorista, err)
		}
	}
	if sum != valorTotal {
		return "", fmt.Errorf("soma das pernas (%d) difere do total (%d)", sum, valorTotal)
	}
	if old, err := ctx.GetStub().GetState(escrowKey(idReserva)); err != nil {
		return "", err
	} else if old != nil {
		return "", fmt.Errorf("reserva %s já possui escrow", idReserva)
	}
	var passenger Wallet
	if err := getJSON(ctx, walletKey(pagador), &passenger); err != nil {
		return "", err
	}
	if nonce != passenger.NextNonce {
		return "", fmt.Errorf("nonce incorreto: esperado %d", passenger.NextNonce)
	}
	if err := verify(passenger.PublicKeyHex, signatureHex, payload); err != nil {
		return "", err
	}
	if passenger.Balance < valorTotal {
		return "", fmt.Errorf("saldo insuficiente")
	}
	newLocked, err := addAmount(passenger.Locked, valorTotal)
	if err != nil {
		return "", err
	}
	nextNonce, err := incrementNonce(passenger.NextNonce)
	if err != nil {
		return "", err
	}
	passenger.Balance -= valorTotal
	passenger.Locked = newLocked
	passenger.NextNonce = nextNonce
	if err := putJSON(ctx, walletKey(pagador), &passenger); err != nil {
		return "", err
	}
	now, err := txTimestamp(ctx)
	if err != nil {
		return "", err
	}
	escrow := Escrow{IDReserva: idReserva, Pagador: pagador, ValorTotal: valorTotal, Restante: valorTotal, Estado: "LOCKED", Pernas: legs, CriadoEm: now, AtualizadoEm: now}
	if err := putJSON(ctx, escrowKey(idReserva), &escrow); err != nil {
		return "", err
	}
	return saveOperation(ctx, OperationRecord{IDOperacao: idOperacao, Tipo: "create_escrow", IDReserva: idReserva, Carteira: pagador, Valor: valorTotal, Estado: "CONFIRMADA", Fingerprint: fp})
}

// CompleteEscrowLeg registra a conclusão de um trecho. O valor permanece
// integralmente bloqueado até que TODOS os trechos sejam confirmados. A
// confirmação do último trecho credita todos os motoristas em uma única
// transação Fabric, de forma atômica.
func (c *LedgerContract) CompleteEscrowLeg(ctx contractapi.TransactionContextInterface, idOperacao, idReserva, idTrecho, passageiro string, nonce uint64, signatureHex string) (string, error) {
	payload := completeLegPayload{IDOperacao: idOperacao, IDReserva: idReserva, IDTrecho: idTrecho, Passageiro: passageiro, Nonce: nonce}
	fp, err := fingerprint(payload)
	if err != nil {
		return "", err
	}
	if previous, found, err := checkIdempotency(ctx, idOperacao, "complete_leg", fp); err != nil || found {
		return previous, err
	}
	if idOperacao == "" || idReserva == "" || idTrecho == "" || passageiro == "" {
		return "", fmt.Errorf("dados de conclusão inválidos")
	}
	var escrow Escrow
	if err := getJSON(ctx, escrowKey(idReserva), &escrow); err != nil {
		return "", err
	}
	if escrow.Estado != "LOCKED" && escrow.Estado != "PARTIALLY_CONFIRMED" {
		return "", fmt.Errorf("escrow não aceita novas conclusões: %s", escrow.Estado)
	}
	if escrow.Pagador != passageiro {
		return "", fmt.Errorf("somente o passageiro da reserva pode confirmar a conclusão")
	}
	legIndex := -1
	for i := range escrow.Pernas {
		if escrow.Pernas[i].IDTrecho == idTrecho {
			legIndex = i
			break
		}
	}
	if legIndex < 0 {
		return "", fmt.Errorf("trecho %s não pertence à reserva", idTrecho)
	}
	if escrow.Pernas[legIndex].Concluida {
		return "", fmt.Errorf("trecho já concluído")
	}

	var passenger Wallet
	if err := getJSON(ctx, walletKey(passageiro), &passenger); err != nil {
		return "", err
	}
	if nonce != passenger.NextNonce {
		return "", fmt.Errorf("nonce incorreto: esperado %d", passenger.NextNonce)
	}
	if err := verify(passenger.PublicKeyHex, signatureHex, payload); err != nil {
		return "", err
	}
	nextNonce, err := incrementNonce(passenger.NextNonce)
	if err != nil {
		return "", err
	}

	confirmationTxID := ctx.GetStub().GetTxID()
	escrow.Pernas[legIndex].Concluida = true
	escrow.Pernas[legIndex].TxID = confirmationTxID
	passenger.NextNonce = nextNonce

	allDone := true
	for _, current := range escrow.Pernas {
		if !current.Concluida {
			allDone = false
			break
		}
	}

	var payouts []PayoutRecord
	operationState := "AGUARDANDO_DEMAIS_TRECHOS"
	if allDone {
		// O total continua bloqueado durante todas as confirmações. O pagamento
		// conjunto é aplicado apenas agora e dentro da mesma transação do ledger.
		if passenger.Locked < escrow.ValorTotal || escrow.Restante != escrow.ValorTotal {
			return "", fmt.Errorf("saldo bloqueado inconsistente antes da liquidação conjunta")
		}
		driverUpdates := make(map[string]*Wallet)
		payouts = make([]PayoutRecord, 0, len(escrow.Pernas))
		for i := range escrow.Pernas {
			current := &escrow.Pernas[i]
			driver, exists := driverUpdates[current.CarteiraMotorista]
			if !exists {
				loaded := Wallet{}
				if err := getJSON(ctx, walletKey(current.CarteiraMotorista), &loaded); err != nil {
					return "", fmt.Errorf("carteira do motorista %s: %w", current.CarteiraMotorista, err)
				}
				driver = &loaded
				driverUpdates[current.CarteiraMotorista] = driver
			}
			newBalance, err := addAmount(driver.Balance, current.Valor)
			if err != nil {
				return "", fmt.Errorf("crédito da carteira %s: %w", current.CarteiraMotorista, err)
			}
			driver.Balance = newBalance
			current.Liquidada = true
			current.PagamentoTxID = confirmationTxID
			payouts = append(payouts, PayoutRecord{IDTrecho: current.IDTrecho, Carteira: current.CarteiraMotorista, Valor: current.Valor})
		}
		for address, driver := range driverUpdates {
			if err := putJSON(ctx, walletKey(address), driver); err != nil {
				return "", err
			}
		}
		passenger.Locked -= escrow.ValorTotal
		escrow.Restante = 0
		escrow.Estado = "SETTLED"
		operationState = "LIQUIDACAO_CONJUNTA_CONFIRMADA"
	} else {
		escrow.Estado = "PARTIALLY_CONFIRMED"
	}

	escrow.AtualizadoEm, err = txTimestamp(ctx)
	if err != nil {
		return "", err
	}
	if err := putJSON(ctx, walletKey(escrow.Pagador), &passenger); err != nil {
		return "", err
	}
	if err := putJSON(ctx, escrowKey(idReserva), &escrow); err != nil {
		return "", err
	}
	return saveOperation(ctx, OperationRecord{
		IDOperacao: idOperacao, Tipo: "complete_leg", IDReserva: idReserva,
		IDTrecho: idTrecho, Carteira: passageiro, Valor: escrow.Pernas[legIndex].Valor,
		Estado: operationState, Fingerprint: fp, Pagamentos: payouts,
	})
}

// RefundEscrow devolve integralmente o valor ainda bloqueado. Como a liquidação
// é conjunta, nenhuma perna foi paga antes da conclusão de todas elas.
func (c *LedgerContract) RefundEscrow(ctx contractapi.TransactionContextInterface, idOperacao, idReserva, pagador string, nonce uint64, signatureHex string) (string, error) {
	payload := refundEscrowPayload{IDOperacao: idOperacao, IDReserva: idReserva, Pagador: pagador, Nonce: nonce}
	fp, err := fingerprint(payload)
	if err != nil {
		return "", err
	}
	if previous, found, err := checkIdempotency(ctx, idOperacao, "refund_escrow", fp); err != nil || found {
		return previous, err
	}
	if idOperacao == "" || idReserva == "" || pagador == "" {
		return "", fmt.Errorf("dados de reembolso inválidos")
	}
	var escrow Escrow
	if err := getJSON(ctx, escrowKey(idReserva), &escrow); err != nil {
		return "", err
	}
	if escrow.Pagador != pagador {
		return "", fmt.Errorf("somente o passageiro que bloqueou o valor pode cancelar")
	}
	if escrow.Estado != "LOCKED" && escrow.Estado != "PARTIALLY_CONFIRMED" {
		return "", fmt.Errorf("escrow não pode ser reembolsado: %s", escrow.Estado)
	}
	var passenger Wallet
	if err := getJSON(ctx, walletKey(pagador), &passenger); err != nil {
		return "", err
	}
	if nonce != passenger.NextNonce {
		return "", fmt.Errorf("nonce incorreto: esperado %d", passenger.NextNonce)
	}
	if err := verify(passenger.PublicKeyHex, signatureHex, payload); err != nil {
		return "", err
	}
	refund := escrow.Restante
	if refund != escrow.ValorTotal || passenger.Locked < escrow.ValorTotal {
		return "", fmt.Errorf("saldo bloqueado inconsistente: liquidação é conjunta e ainda não houve pagamentos parciais")
	}
	newBalance, err := addAmount(passenger.Balance, refund)
	if err != nil {
		return "", err
	}
	nextNonce, err := incrementNonce(passenger.NextNonce)
	if err != nil {
		return "", err
	}
	passenger.Locked -= refund
	passenger.Balance = newBalance
	passenger.NextNonce = nextNonce
	escrow.Reembolsado = refund
	escrow.Restante = 0
	escrow.Estado = "CANCELLED"
	escrow.AtualizadoEm, err = txTimestamp(ctx)
	if err != nil {
		return "", err
	}
	if err := putJSON(ctx, walletKey(pagador), &passenger); err != nil {
		return "", err
	}
	if err := putJSON(ctx, escrowKey(idReserva), &escrow); err != nil {
		return "", err
	}
	return saveOperation(ctx, OperationRecord{IDOperacao: idOperacao, Tipo: "refund_escrow", IDReserva: idReserva, Carteira: pagador, Valor: refund, Estado: "CONFIRMADA", Fingerprint: fp})
}

func (c *LedgerContract) GetEscrow(ctx contractapi.TransactionContextInterface, idReserva string) (*Escrow, error) {
	var escrow Escrow
	if err := getJSON(ctx, escrowKey(idReserva), &escrow); err != nil {
		return nil, err
	}
	return &escrow, nil
}
func (c *LedgerContract) GetOperation(ctx contractapi.TransactionContextInterface, idOperacao string) (*OperationRecord, error) {
	var op OperationRecord
	if err := getJSON(ctx, operationKey(idOperacao), &op); err != nil {
		return nil, err
	}
	return &op, nil
}
func (c *LedgerContract) GetTransaction(ctx contractapi.TransactionContextInterface, idOperacao string) (string, error) {
	op, err := c.GetOperation(ctx, idOperacao)
	if err != nil {
		return "", err
	}
	b, err := marshal(op)
	return string(b), err
}

// GetWalletHistory usa o histórico imutável de versões da chave da carteira.
// Os eventos de avaliação/reputação permanecem fora do ledger neste MVP.
func (c *LedgerContract) GetWalletHistory(ctx contractapi.TransactionContextInterface, address string, limit int32) ([]WalletHistoryEntry, error) {
	if _, err := c.GetWallet(ctx, address); err != nil {
		return nil, err
	}
	if limit <= 0 || limit > 100 {
		limit = 50
	}
	iterator, err := ctx.GetStub().GetHistoryForKey(walletKey(address))
	if err != nil {
		return nil, err
	}
	defer iterator.Close()
	entries := make([]WalletHistoryEntry, 0, limit)
	for iterator.HasNext() && int32(len(entries)) < limit {
		modification, err := iterator.Next()
		if err != nil {
			return nil, err
		}
		entry := WalletHistoryEntry{TxID: modification.TxId, Excluido: modification.IsDelete}
		if modification.Timestamp != nil {
			entry.Timestamp = time.Unix(modification.Timestamp.Seconds, int64(modification.Timestamp.Nanos)).UTC().Format(time.RFC3339Nano)
		}
		if !modification.IsDelete {
			var wallet Wallet
			if err := json.Unmarshal(modification.Value, &wallet); err != nil {
				return nil, err
			}
			entry.Disponivel = wallet.Balance
			entry.Bloqueado = wallet.Locked
		}
		entries = append(entries, entry)
	}
	return entries, nil
}
