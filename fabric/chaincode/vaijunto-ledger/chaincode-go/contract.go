package main

import (
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/hyperledger/fabric-contract-api-go/contractapi"
)

// adminMSP é uma configuração provisória para a test-network.
// Deve ser substituída pela política de autorização da rede VaiJunto.
const adminMSP = "Org1MSP"

const maxInt64 = int64(^uint64(0) >> 1)

func addCredits(current, amount int64) (int64, error) {
	if current < 0 || amount < 0 || current > maxInt64-amount {
		return 0, fmt.Errorf("saldo excede o limite suportado")
	}
	return current + amount, nil
}

type LedgerContract struct {
	contractapi.Contract
}

// TransferRecord mantém o formato dos registros antigos de transferência
// e emissão de créditos armazenados no namespace tx:.
type TransferRecord struct {
	ID     string `json:"id"`
	From   string `json:"from"`
	To     string `json:"to"`
	Amount int64  `json:"amount"`
	Nonce  uint64 `json:"nonce"`
	Type   string `json:"type"`
}

// EscrowLeg representa uma perna financeira do itinerário.
type EscrowLeg struct {
	IDTrecho          string `json:"idTrecho"`
	EmpresaID         string `json:"empresaId"`
	CarteiraMotorista string `json:"carteiraMotorista"`
	Valor             int64  `json:"valor"`
	Concluida         bool   `json:"concluida"`
}

// Payout registra um pagamento efetivamente realizado.
type Payout struct {
	IDTrecho string `json:"idTrecho"`
	Address  string `json:"address"`
	Amount   int64  `json:"amount"`
}

// Escrow mantém o compromisso financeiro de uma reserva.
// Amount é o valor originalmente bloqueado; Remaining é o valor ainda bloqueado.
type Escrow struct {
	ID        string      `json:"id"`
	Passenger string      `json:"passenger"`
	Amount    int64       `json:"amount"`
	Remaining int64       `json:"remaining"`
	Status    string      `json:"status"`
	Legs      []EscrowLeg `json:"legs"`
	Outputs   []Payout    `json:"outputs"`
}

// OperationRecord registra o resultado de uma operação.
type OperationRecord struct {
	IDOperacao   string `json:"idOperacao"`
	Tipo         string `json:"tipo"`
	IDReserva    string `json:"idReserva"`
	IDTrecho     string `json:"idTrecho"`
	HashIntencao string `json:"hashIntencao"`
	TxID         string `json:"txId"`
	Estado       string `json:"estado"`
	ConfirmadoEm string `json:"confirmadoEm"`
}

// signedPayload é o payload utilizado na transferência legada.
type signedPayload struct {
	ID     string `json:"id"`
	From   string `json:"from"`
	To     string `json:"to"`
	Amount int64  `json:"amount"`
	Nonce  uint64 `json:"nonce"`
}

// signedEscrowLeg é a representação exata de uma perna no payload assinado.
type signedEscrowLeg struct {
	IDTrecho          string `json:"idTrecho"`
	EmpresaID         string `json:"empresaId"`
	CarteiraMotorista string `json:"carteiraMotorista"`
	Valor             int64  `json:"valor"`
}

// signedEscrowPayload é assinado pelo passageiro na criação do escrow.
type signedEscrowPayload struct {
	IDOperacao string            `json:"idOperacao"`
	IDReserva  string            `json:"idReserva"`
	Passageiro string            `json:"passageiro"`
	ValorTotal int64             `json:"valorTotal"`
	Pernas     []signedEscrowLeg `json:"pernas"`
	Nonce      uint64            `json:"nonce"`
}

// signedSegmentPayload é assinado pelo passageiro ao confirmar um trecho.
type signedSegmentPayload struct {
	IDOperacao string `json:"idOperacao"`
	IDReserva  string `json:"idReserva"`
	IDTrecho   string `json:"idTrecho"`
	Carteira   string `json:"carteira"`
	Nonce      uint64 `json:"nonce"`
}

// signedRefundPayload é assinado pelo passageiro ao cancelar a reserva.
type signedRefundPayload struct {
	IDOperacao   string `json:"idOperacao"`
	IDReserva    string `json:"idReserva"`
	Carteira     string `json:"carteira"`
	CodigoMotivo string `json:"codigoMotivo"`
	Nonce        uint64 `json:"nonce"`
}

func putJSON(
	ctx contractapi.TransactionContextInterface,
	key string,
	value interface{},
) error {
	data, err := json.Marshal(value)
	if err != nil {
		return err
	}
	return ctx.GetStub().PutState(key, data)
}

func getJSON(
	ctx contractapi.TransactionContextInterface,
	key string,
	value interface{},
) error {
	data, err := ctx.GetStub().GetState(key)
	if err != nil {
		return err
	}
	if data == nil {
		return fmt.Errorf("registro %s não encontrado", key)
	}
	return json.Unmarshal(data, value)
}

// hashIntent calcula um hash da intenção financeira. O payload recebido
// não deve conter nonce nem assinatura, para que uma repetição da mesma
// intenção continue identificável mesmo quando o nonce for atualizado.
func hashIntent(payload interface{}) (string, error) {
	data, err := json.Marshal(payload)
	if err != nil {
		return "", err
	}

	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:]), nil
}

// getExistingOperation consulta o registro idempotente de uma operação.
// O namespace op: é separado do namespace tx: usado por Transfer e Mint.
func getExistingOperation(
	ctx contractapi.TransactionContextInterface,
	idOperacao string,
	tipo string,
	hashIntencao string,
) (*OperationRecord, error) {
	data, err := ctx.GetStub().GetState("op:" + idOperacao)
	if err != nil {
		return nil, err
	}
	if data == nil {
		return nil, nil
	}

	var operation OperationRecord
	if err := json.Unmarshal(data, &operation); err != nil {
		return nil, err
	}

	if operation.Tipo != tipo || operation.HashIntencao != hashIntencao {
		return nil, fmt.Errorf("ID de operação reutilizado com dados diferentes")
	}

	return &operation, nil
}

// saveOperation registra o resultado dentro da mesma transação do Fabric
// que atualiza as carteiras e o escrow.
func saveOperation(
	ctx contractapi.TransactionContextInterface,
	operation *OperationRecord,
) error {
	timestamp, err := ctx.GetStub().GetTxTimestamp()
	if err != nil {
		return err
	}

	operation.TxID = ctx.GetStub().GetTxID()
	operation.Estado = "CONFIRMADA"
	operation.ConfirmadoEm = time.Unix(
		timestamp.Seconds,
		int64(timestamp.Nanos),
	).UTC().Format(time.RFC3339Nano)

	return putJSON(ctx, "op:"+operation.IDOperacao, operation)
}

// verify valida uma assinatura Ed25519 sobre a serialização JSON do payload.
func verify(pubHex, sigHex string, payload interface{}) error {
	publicKey, err := hex.DecodeString(pubHex)
	if err != nil {
		return fmt.Errorf("chave pública inválida: %w", err)
	}

	signature, err := hex.DecodeString(sigHex)
	if err != nil {
		return fmt.Errorf("assinatura inválida: %w", err)
	}

	data, err := json.Marshal(payload)
	if err != nil {
		return err
	}

	if len(publicKey) != ed25519.PublicKeySize ||
		!ed25519.Verify(ed25519.PublicKey(publicKey), data, signature) {
		return fmt.Errorf("assinatura inválida")
	}

	return nil
}

// verifyAndConsumeNonce confere a sequência da carteira, valida a assinatura
// e incrementa o nonce no objeto em memória. A alteração só é persistida
// quando a operação grava a carteira com PutState.
func verifyAndConsumeNonce(
	wallet *Wallet,
	nonce uint64,
	signatureHex string,
	payload interface{},
) error {
	if wallet == nil {
		return fmt.Errorf("carteira não informada")
	}

	if nonce != wallet.NextNonce {
		return fmt.Errorf(
			"nonce incorreto: esperado %d, recebido %d",
			wallet.NextNonce,
			nonce,
		)
	}

	if err := verify(wallet.PublicKeyHex, signatureHex, payload); err != nil {
		return err
	}

	if nonce == ^uint64(0) {
		return fmt.Errorf("nonce esgotado")
	}

	wallet.NextNonce++
	return nil
}

// CreateWallet cria uma carteira associada à chave pública fornecida.
// A prova de posse da chave ainda deverá ser adicionada para corresponder
// integralmente ao tipo CadastroCarteira da interface Go.
func (c *LedgerContract) CreateWallet(
	ctx contractapi.TransactionContextInterface,
	publicKeyHex string,
) (string, error) {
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

	creatorID, err := ctx.GetClientIdentity().GetID()
	if err != nil {
		return "", err
	}

	wallet := Wallet{
		Address:      address,
		PublicKeyHex: strings.ToLower(publicKeyHex),
		CreatedBy:    creatorID,
	}

	if err := putJSON(ctx, walletKey(address), &wallet); err != nil {
		return "", err
	}

	return address, nil
}

// GetWallet consulta uma carteira pelo endereço.
func (c *LedgerContract) GetWallet(
	ctx contractapi.TransactionContextInterface,
	address string,
) (*Wallet, error) {
	var wallet Wallet
	err := getJSON(ctx, walletKey(address), &wallet)
	return &wallet, err
}

// GetBalance preserva o formato textual utilizado pela integração atual.
func (c *LedgerContract) GetBalance(
	ctx contractapi.TransactionContextInterface,
	address string,
) (string, error) {
	wallet, err := c.GetWallet(ctx, address)
	if err != nil {
		return "", err
	}

	return fmt.Sprintf(
		"disponivel=%d bloqueado=%d",
		wallet.Balance,
		wallet.Locked,
	), nil
}

// Transfer transfere créditos entre carteiras usando assinatura e nonce.
// Mantém o namespace tx: e o formato TransferRecord já utilizados pelo projeto.
func (c *LedgerContract) Transfer(
	ctx contractapi.TransactionContextInterface,
	id string,
	from string,
	to string,
	amount int64,
	nonce uint64,
	signatureHex string,
) error {
	if id == "" || from == "" || to == "" || from == to || amount <= 0 {
		return fmt.Errorf("parâmetros inválidos")
	}

	existing, err := ctx.GetStub().GetState("tx:" + id)
	if err != nil {
		return err
	}
	if existing != nil {
		return fmt.Errorf("ID de transação já utilizado")
	}

	var source, destination Wallet
	if err := getJSON(ctx, walletKey(from), &source); err != nil {
		return err
	}
	if err := getJSON(ctx, walletKey(to), &destination); err != nil {
		return err
	}

	payload := signedPayload{
		ID:     id,
		From:   from,
		To:     to,
		Amount: amount,
		Nonce:  nonce,
	}

	if err := verifyAndConsumeNonce(
		&source,
		nonce,
		signatureHex,
		payload,
	); err != nil {
		return err
	}

	if source.Balance < amount {
		return fmt.Errorf("saldo insuficiente")
	}

	newDestinationBalance, err := addCredits(destination.Balance, amount)
	if err != nil {
		return err
	}

	source.Balance -= amount
	destination.Balance = newDestinationBalance

	record := TransferRecord{
		ID:     id,
		From:   from,
		To:     to,
		Amount: amount,
		Nonce:  nonce,
		Type:   "transfer",
	}

	if err := putJSON(ctx, walletKey(from), &source); err != nil {
		return err
	}
	if err := putJSON(ctx, walletKey(to), &destination); err != nil {
		return err
	}

	return putJSON(ctx, "tx:"+id, &record)
}

// Mint emite créditos. A autorização administrativa permanece obrigatória.
func (c *LedgerContract) Mint(
	ctx contractapi.TransactionContextInterface,
	id string,
	to string,
	amount int64,
) error {
	if err := requireAdmin(ctx); err != nil {
		return err
	}

	if id == "" || to == "" || amount <= 0 {
		return fmt.Errorf("parâmetros inválidos")
	}

	old, err := ctx.GetStub().GetState("tx:" + id)
	if err != nil {
		return err
	}
	if old != nil {
		return fmt.Errorf("ID já utilizado")
	}

	var wallet Wallet
	if err := getJSON(ctx, walletKey(to), &wallet); err != nil {
		return err
	}

	newBalance, err := addCredits(wallet.Balance, amount)
	if err != nil {
		return err
	}

	wallet.Balance = newBalance
	if err := putJSON(ctx, walletKey(to), &wallet); err != nil {
		return err
	}

	record := TransferRecord{
		ID:     id,
		From:   "GENESIS",
		To:     to,
		Amount: amount,
		Nonce:  0,
		Type:   "mint",
	}

	return putJSON(ctx, "tx:"+id, &record)
}

// CreateEscrow bloqueia o valor total e registra antecipadamente as pernas.
func (c *LedgerContract) CreateEscrow(
	ctx contractapi.TransactionContextInterface,
	idOperacao string,
	idReserva string,
	passenger string,
	amount int64,
	legsJSON string,
	nonce uint64,
	signatureHex string,
) (*OperationRecord, error) {
	if idOperacao == "" || idReserva == "" || passenger == "" || amount <= 0 {
		return nil, fmt.Errorf("parâmetros inválidos para escrow")
	}

	var signedLegs []signedEscrowLeg
	if err := json.Unmarshal([]byte(legsJSON), &signedLegs); err != nil {
		return nil, fmt.Errorf("lista de pernas inválida: %w", err)
	}
	if len(signedLegs) == 0 {
		return nil, fmt.Errorf("escrow precisa possuir ao menos uma perna")
	}

	payload := signedEscrowPayload{
		IDOperacao: idOperacao,
		IDReserva:  idReserva,
		Passageiro: passenger,
		ValorTotal: amount,
		Pernas:     signedLegs,
		Nonce:      nonce,
	}

	intent := struct {
		IDOperacao string            `json:"idOperacao"`
		IDReserva  string            `json:"idReserva"`
		Passageiro string            `json:"passageiro"`
		ValorTotal int64             `json:"valorTotal"`
		Pernas     []signedEscrowLeg `json:"pernas"`
	}{
		IDOperacao: idOperacao,
		IDReserva:  idReserva,
		Passageiro: passenger,
		ValorTotal: amount,
		Pernas:     signedLegs,
	}

	intentHash, err := hashIntent(intent)
	if err != nil {
		return nil, err
	}

	previous, err := getExistingOperation(
		ctx,
		idOperacao,
		"CREATE_ESCROW",
		intentHash,
	)
	if err != nil {
		return nil, err
	}
	if previous != nil {
		return previous, nil
	}

	existingEscrow, err := ctx.GetStub().GetState("escrow:" + idReserva)
	if err != nil {
		return nil, err
	}
	if existingEscrow != nil {
		return nil, fmt.Errorf("reserva já possui escrow")
	}

	var passengerWallet Wallet
	if err := getJSON(
		ctx,
		walletKey(passenger),
		&passengerWallet,
	); err != nil {
		return nil, err
	}

	if err := verifyAndConsumeNonce(
		&passengerWallet,
		nonce,
		signatureHex,
		payload,
	); err != nil {
		return nil, err
	}

	var total int64
	seenSegments := make(map[string]struct{}, len(signedLegs))
	escrowLegs := make([]EscrowLeg, 0, len(signedLegs))

	for _, leg := range signedLegs {
		if leg.IDTrecho == "" ||
			leg.EmpresaID == "" ||
			leg.CarteiraMotorista == "" ||
			leg.Valor <= 0 {
			return nil, fmt.Errorf("perna financeira inválida")
		}

		if leg.CarteiraMotorista == passenger {
			return nil, fmt.Errorf("passageiro não pode receber pagamento da própria reserva")
		}

		if _, exists := seenSegments[leg.IDTrecho]; exists {
			return nil, fmt.Errorf("trecho duplicado: %s", leg.IDTrecho)
		}
		seenSegments[leg.IDTrecho] = struct{}{}

		total, err = addCredits(total, leg.Valor)
		if err != nil {
			return nil, err
		}

		var driverWallet Wallet
		if err := getJSON(
			ctx,
			walletKey(leg.CarteiraMotorista),
			&driverWallet,
		); err != nil {
			return nil, fmt.Errorf(
				"carteira do motorista não encontrada (%s): %w",
				leg.CarteiraMotorista,
				err,
			)
		}

		escrowLegs = append(escrowLegs, EscrowLeg{
			IDTrecho:          leg.IDTrecho,
			EmpresaID:         leg.EmpresaID,
			CarteiraMotorista: leg.CarteiraMotorista,
			Valor:             leg.Valor,
			Concluida:         false,
		})
	}

	if total != amount {
		return nil, fmt.Errorf(
			"soma das pernas (%d) diferente do total (%d)",
			total,
			amount,
		)
	}

	if passengerWallet.Balance < amount {
		return nil, fmt.Errorf("saldo disponível insuficiente")
	}

	newLocked, err := addCredits(passengerWallet.Locked, amount)
	if err != nil {
		return nil, err
	}

	passengerWallet.Balance -= amount
	passengerWallet.Locked = newLocked

	escrow := &Escrow{
		ID:        idReserva,
		Passenger: passenger,
		Amount:    amount,
		Remaining: amount,
		Status:    "LOCKED",
		Legs:      escrowLegs,
		Outputs:   []Payout{},
	}

	if err := putJSON(
		ctx,
		walletKey(passenger),
		&passengerWallet,
	); err != nil {
		return nil, err
	}
	if err := putJSON(ctx, "escrow:"+idReserva, escrow); err != nil {
		return nil, err
	}

	operation := &OperationRecord{
		IDOperacao:   idOperacao,
		Tipo:         "CREATE_ESCROW",
		IDReserva:    idReserva,
		HashIntencao: intentHash,
	}
	if err := saveOperation(ctx, operation); err != nil {
		return nil, err
	}

	return operation, nil
}

// SettleEscrowSegment paga somente a perna identificada pelo passageiro.
// Destinatário e valor são recuperados do escrow, nunca da solicitação.
func (c *LedgerContract) SettleEscrowSegment(
	ctx contractapi.TransactionContextInterface,
	idOperacao string,
	idReserva string,
	idTrecho string,
	passenger string,
	nonce uint64,
	signatureHex string,
) (*OperationRecord, error) {
	if idOperacao == "" || idReserva == "" || idTrecho == "" || passenger == "" {
		return nil, fmt.Errorf("parâmetros inválidos")
	}

	payload := signedSegmentPayload{
		IDOperacao: idOperacao,
		IDReserva:  idReserva,
		IDTrecho:   idTrecho,
		Carteira:   passenger,
		Nonce:      nonce,
	}

	intent := struct {
		IDOperacao string `json:"idOperacao"`
		IDReserva  string `json:"idReserva"`
		IDTrecho   string `json:"idTrecho"`
		Passageiro string `json:"passageiro"`
	}{
		IDOperacao: idOperacao,
		IDReserva:  idReserva,
		IDTrecho:   idTrecho,
		Passageiro: passenger,
	}

	intentHash, err := hashIntent(intent)
	if err != nil {
		return nil, err
	}

	previous, err := getExistingOperation(
		ctx,
		idOperacao,
		"SETTLE_SEGMENT",
		intentHash,
	)
	if err != nil {
		return nil, err
	}
	if previous != nil {
		return previous, nil
	}

	var escrow Escrow
	if err := getJSON(ctx, "escrow:"+idReserva, &escrow); err != nil {
		return nil, err
	}

	if escrow.Status != "LOCKED" {
		return nil, fmt.Errorf("escrow não está aberto para liquidação")
	}
	if escrow.Passenger != passenger {
		return nil, fmt.Errorf("somente o passageiro da reserva pode confirmar o trecho")
	}

	var selected *EscrowLeg
	for i := range escrow.Legs {
		if escrow.Legs[i].IDTrecho == idTrecho {
			selected = &escrow.Legs[i]
			break
		}
	}
	if selected == nil {
		return nil, fmt.Errorf("trecho não pertence ao escrow")
	}
	if selected.Concluida {
		return nil, fmt.Errorf("trecho já foi liquidado")
	}
	if selected.Valor <= 0 || selected.Valor > escrow.Remaining {
		return nil, fmt.Errorf("valor da perna incompatível com o saldo restante")
	}

	var passengerWallet Wallet
	if err := getJSON(
		ctx,
		walletKey(passenger),
		&passengerWallet,
	); err != nil {
		return nil, err
	}
	if err := verifyAndConsumeNonce(
		&passengerWallet,
		nonce,
		signatureHex,
		payload,
	); err != nil {
		return nil, err
	}

	var driverWallet Wallet
	if err := getJSON(
		ctx,
		walletKey(selected.CarteiraMotorista),
		&driverWallet,
	); err != nil {
		return nil, err
	}

	if passengerWallet.Locked < selected.Valor {
		return nil, fmt.Errorf("saldo bloqueado inconsistente")
	}

	newDriverBalance, err := addCredits(
		driverWallet.Balance,
		selected.Valor,
	)
	if err != nil {
		return nil, err
	}

	passengerWallet.Locked -= selected.Valor
	driverWallet.Balance = newDriverBalance
	escrow.Remaining -= selected.Valor
	selected.Concluida = true

	escrow.Outputs = append(escrow.Outputs, Payout{
		IDTrecho: idTrecho,
		Address:  selected.CarteiraMotorista,
		Amount:   selected.Valor,
	})

	if escrow.Remaining == 0 {
		escrow.Status = "SETTLED"
	}

	if err := putJSON(
		ctx,
		walletKey(passenger),
		&passengerWallet,
	); err != nil {
		return nil, err
	}
	if err := putJSON(
		ctx,
		walletKey(selected.CarteiraMotorista),
		&driverWallet,
	); err != nil {
		return nil, err
	}
	if err := putJSON(ctx, "escrow:"+idReserva, &escrow); err != nil {
		return nil, err
	}

	operation := &OperationRecord{
		IDOperacao:   idOperacao,
		Tipo:         "SETTLE_SEGMENT",
		IDReserva:    idReserva,
		IDTrecho:     idTrecho,
		HashIntencao: intentHash,
	}
	if err := saveOperation(ctx, operation); err != nil {
		return nil, err
	}

	return operation, nil
}

// RefundEscrow devolve ao passageiro somente o saldo ainda bloqueado.
// Os pagamentos das pernas já concluídas permanecem com os motoristas.
func (c *LedgerContract) RefundEscrow(
	ctx contractapi.TransactionContextInterface,
	idOperacao string,
	idReserva string,
	passenger string,
	motivo string,
	nonce uint64,
	signatureHex string,
) (*OperationRecord, error) {
	if idOperacao == "" || idReserva == "" || passenger == "" {
		return nil, fmt.Errorf("parâmetros inválidos")
	}

	payload := signedRefundPayload{
		IDOperacao:   idOperacao,
		IDReserva:    idReserva,
		Carteira:     passenger,
		CodigoMotivo: motivo,
		Nonce:        nonce,
	}

	intent := struct {
		IDOperacao   string `json:"idOperacao"`
		IDReserva    string `json:"idReserva"`
		Passageiro   string `json:"passageiro"`
		CodigoMotivo string `json:"codigoMotivo"`
	}{
		IDOperacao:   idOperacao,
		IDReserva:    idReserva,
		Passageiro:   passenger,
		CodigoMotivo: motivo,
	}

	intentHash, err := hashIntent(intent)
	if err != nil {
		return nil, err
	}

	previous, err := getExistingOperation(
		ctx,
		idOperacao,
		"REFUND_ESCROW",
		intentHash,
	)
	if err != nil {
		return nil, err
	}
	if previous != nil {
		return previous, nil
	}

	var escrow Escrow
	if err := getJSON(ctx, "escrow:"+idReserva, &escrow); err != nil {
		return nil, err
	}

	if escrow.Status != "LOCKED" {
		return nil, fmt.Errorf("escrow não está aberto para reembolso")
	}
	if escrow.Passenger != passenger {
		return nil, fmt.Errorf("somente o passageiro da reserva pode solicitar o reembolso")
	}
	if escrow.Remaining <= 0 {
		return nil, fmt.Errorf("não existe saldo restante para reembolsar")
	}

	var wallet Wallet
	if err := getJSON(ctx, walletKey(passenger), &wallet); err != nil {
		return nil, err
	}
	if err := verifyAndConsumeNonce(
		&wallet,
		nonce,
		signatureHex,
		payload,
	); err != nil {
		return nil, err
	}

	if wallet.Locked < escrow.Remaining {
		return nil, fmt.Errorf("saldo bloqueado inconsistente")
	}

	refundedAmount := escrow.Remaining
	newBalance, err := addCredits(wallet.Balance, refundedAmount)
	if err != nil {
		return nil, err
	}

	wallet.Locked -= refundedAmount
	wallet.Balance = newBalance

	escrow.Remaining = 0
	escrow.Status = "REFUNDED"
	if escrow.Outputs == nil {
		escrow.Outputs = []Payout{}
	}

	if err := putJSON(ctx, walletKey(passenger), &wallet); err != nil {
		return nil, err
	}
	if err := putJSON(ctx, "escrow:"+idReserva, &escrow); err != nil {
		return nil, err
	}

	operation := &OperationRecord{
		IDOperacao:   idOperacao,
		Tipo:         "REFUND_ESCROW",
		IDReserva:    idReserva,
		HashIntencao: intentHash,
	}
	if err := saveOperation(ctx, operation); err != nil {
		return nil, err
	}

	return operation, nil
}

// GetEscrow consulta o estado financeiro de uma reserva.
func (c *LedgerContract) GetEscrow(
	ctx contractapi.TransactionContextInterface,
	id string,
) (*Escrow, error) {
	var escrow Escrow
	err := getJSON(ctx, "escrow:"+id, &escrow)
	return &escrow, err
}

// GetOperation consulta um recibo das operações financeiras novas (op:).
func (c *LedgerContract) GetOperation(
	ctx contractapi.TransactionContextInterface,
	idOperacao string,
) (*OperationRecord, error) {
	if idOperacao == "" {
		return nil, fmt.Errorf("ID da operação não informado")
	}

	var operation OperationRecord
	if err := getJSON(ctx, "op:"+idOperacao, &operation); err != nil {
		return nil, err
	}

	return &operation, nil
}

// GetTransaction preserva a consulta dos registros legados armazenados em tx:.
func (c *LedgerContract) GetTransaction(
	ctx contractapi.TransactionContextInterface,
	id string,
) (string, error) {
	data, err := ctx.GetStub().GetState("tx:" + id)
	if err != nil {
		return "", err
	}
	if data == nil {
		return "", fmt.Errorf("transação não encontrada")
	}
	return string(data), nil
}

// requireAdmin restringe operações administrativas, como Mint.
func requireAdmin(ctx contractapi.TransactionContextInterface) error {
	msp, err := ctx.GetClientIdentity().GetMSPID()
	if err != nil {
		return err
	}
	if msp != adminMSP {
		return fmt.Errorf(
			"somente MSP administrativo %s pode executar esta operação",
			adminMSP,
		)
	}
	return nil
}

// GetNextNonce retorna o próximo nonce esperado pela carteira.
func (c *LedgerContract) GetNextNonce(
	ctx contractapi.TransactionContextInterface,
	address string,
) (string, error) {
	wallet, err := c.GetWallet(ctx, address)
	if err != nil {
		return "", err
	}
	return strconv.FormatUint(wallet.NextNonce, 10), nil
}
