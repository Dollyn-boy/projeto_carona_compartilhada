// Package fabric implementa a porta ledger.Ledger usando o protocolo do Fabric Gateway.
// A implementação é desacoplada do SDK por GatewayClient para permitir testes com fake.
package fabric

import (
	"context"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	ledgerdomain "vaijunto/internal/ledger"
)

type GatewayClient interface {
	SubmitTransaction(ctx context.Context, function string, args ...string) ([]byte, error)
	EvaluateTransaction(ctx context.Context, function string, args ...string) ([]byte, error)
}

type definitiveFailureClassifier interface {
	IsDefinitiveFailure(error) bool
}

type FabricLedger struct{ client GatewayClient }

var _ ledgerdomain.Ledger = (*FabricLedger)(nil)

func NewFabricLedger(client GatewayClient) (*FabricLedger, error) {
	if client == nil {
		return nil, errors.New("cliente Fabric não informado")
	}
	return &FabricLedger{client: client}, nil
}

type CommitDesconhecidoError struct {
	IDOperacao string
	Cause      error
}

func (e *CommitDesconhecidoError) Error() string {
	return fmt.Sprintf("resultado do commit da operação %s é desconhecido; consulte novamente pelo mesmo ID: %v", e.IDOperacao, e.Cause)
}
func (e *CommitDesconhecidoError) Unwrap() error { return e.Cause }

type operationWire struct {
	IDOperacao   string `json:"idOperacao"`
	Tipo         string `json:"tipo"`
	IDReserva    string `json:"idReserva"`
	IDTrecho     string `json:"idTrecho"`
	Carteira     string `json:"carteira"`
	Valor        int64  `json:"valor"`
	Estado       string `json:"estado"`
	Fingerprint  string `json:"fingerprint"`
	TxID         string `json:"txId"`
	ConfirmadoEm string `json:"confirmadoEm"`
}
type walletWire struct {
	Address      string `json:"address"`
	PublicKeyHex string `json:"publicKeyHex"`
	Balance      int64  `json:"balance"`
	Locked       int64  `json:"locked"`
	NextNonce    uint64 `json:"nextNonce"`
	CreatedAt    string `json:"createdAt"`
}
type escrowWire struct {
	IDReserva   string `json:"idReserva"`
	Pagador     string `json:"pagador"`
	ValorTotal  int64  `json:"valorTotal"`
	Restante    int64  `json:"restante"`
	Reembolsado int64  `json:"reembolsado"`
	Estado      string `json:"estado"`
	Pernas      []struct {
		IDTrecho          string `json:"idTrecho"`
		EmpresaID         string `json:"empresaId"`
		CarteiraMotorista string `json:"carteiraMotorista"`
		Valor             int64  `json:"valor"`
		Concluida         bool   `json:"concluida"`
		TxID              string `json:"txId"`
		Liquidada         bool   `json:"liquidada"`
		PagamentoTxID     string `json:"pagamentoTxId"`
	} `json:"pernas"`
	CriadoEm     string `json:"criadoEm"`
	AtualizadoEm string `json:"atualizadoEm"`
}
type historyWire struct {
	TxID      string `json:"txId"`
	Timestamp string `json:"timestamp"`
	Available int64  `json:"disponivel"`
	Locked    int64  `json:"bloqueado"`
}

func parseTime(value string) time.Time {
	if value == "" {
		return time.Time{}
	}
	parsed, _ := time.Parse(time.RFC3339Nano, value)
	return parsed
}
func receiptFromOperation(op operationWire) ledgerdomain.Recibo {
	return ledgerdomain.Recibo{IDOperacao: op.IDOperacao, TxID: op.TxID, Estado: op.Estado, ConfirmadoEm: parseTime(op.ConfirmadoEm)}
}
func (f *FabricLedger) ensureContext(ctx context.Context) error {
	if f == nil || f.client == nil {
		return errors.New("adaptador Fabric não inicializado")
	}
	if ctx == nil {
		return errors.New("contexto obrigatório")
	}
	return ctx.Err()
}
func (f *FabricLedger) getOperation(ctx context.Context, id string) (operationWire, error) {
	var op operationWire
	data, err := f.client.EvaluateTransaction(ctx, "GetOperation", id)
	if err != nil {
		message := strings.ToLower(err.Error())
		if strings.Contains(message, "op:") && (strings.Contains(message, "não encontrado") || strings.Contains(message, "nao encontrado") || strings.Contains(message, "not found")) {
			return op, fmt.Errorf("%w: operação %s", ledgerdomain.ErrRegistroNaoEncontrado, id)
		}
		return op, err
	}
	err = json.Unmarshal(data, &op)
	return op, err
}

// submitOperation aguarda o commit pelo SubmitTransaction. Em caso de erro,
// consulta o ID idempotente antes de classificar o resultado como desconhecido.
func (f *FabricLedger) submitOperation(ctx context.Context, id, function string, args ...string) (ledgerdomain.Recibo, error) {
	if err := f.ensureContext(ctx); err != nil {
		return ledgerdomain.Recibo{}, err
	}
	result, submitErr := f.client.SubmitTransaction(ctx, function, args...)
	if submitErr != nil {
		if classifier, ok := f.client.(definitiveFailureClassifier); ok && classifier.IsDefinitiveFailure(submitErr) {
			return ledgerdomain.Recibo{}, submitErr
		}
		reconcileCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		previous, queryErr := f.getOperation(reconcileCtx, id)
		if queryErr == nil && previous.IDOperacao == id && previous.TxID != "" {
			return receiptFromOperation(previous), nil
		}
		return ledgerdomain.Recibo{}, &CommitDesconhecidoError{IDOperacao: id, Cause: errors.Join(submitErr, queryErr)}
	}
	var op operationWire
	if err := json.Unmarshal(result, &op); err == nil && op.IDOperacao == id && op.TxID != "" {
		return receiptFromOperation(op), nil
	}
	stored, err := f.getOperation(ctx, id)
	if err != nil {
		return ledgerdomain.Recibo{}, fmt.Errorf("transação enviada, mas recibo %s não pôde ser consultado: %w", id, err)
	}
	if stored.IDOperacao != id || stored.TxID == "" {
		return ledgerdomain.Recibo{}, fmt.Errorf("resposta de operação inconsistente para %s", id)
	}
	return receiptFromOperation(stored), nil
}

func (f *FabricLedger) RegistrarCarteira(ctx context.Context, req ledgerdomain.CadastroCarteira) (ledgerdomain.Carteira, ledgerdomain.Recibo, error) {
	if err := f.ensureContext(ctx); err != nil {
		return ledgerdomain.Carteira{}, ledgerdomain.Recibo{}, err
	}
	if len(req.ChavePublica) != 32 || len(req.AssinaturaPosse) != 64 {
		return ledgerdomain.Carteira{}, ledgerdomain.Recibo{}, errors.New("chave pública ou prova de posse Ed25519 inválida")
	}
	publicHex := hex.EncodeToString(req.ChavePublica)
	address, err := ledgerdomain.DeriveWalletAddress(publicHex)
	if err != nil {
		return ledgerdomain.Carteira{}, ledgerdomain.Recibo{}, err
	}
	opID := "wallet-register:" + address
	_, err = f.submitOperation(ctx, opID, "RegisterWallet", opID, publicHex, hex.EncodeToString(req.AssinaturaPosse))
	if err != nil {
		return ledgerdomain.Carteira{}, ledgerdomain.Recibo{}, err
	}
	data, err := f.client.EvaluateTransaction(ctx, "GetWallet", address)
	if err != nil {
		return ledgerdomain.Carteira{}, ledgerdomain.Recibo{}, err
	}
	var wallet walletWire
	if err := json.Unmarshal(data, &wallet); err != nil {
		return ledgerdomain.Carteira{}, ledgerdomain.Recibo{}, err
	}
	op, err := f.getOperation(ctx, opID)
	if err != nil {
		return ledgerdomain.Carteira{}, ledgerdomain.Recibo{}, err
	}
	return ledgerdomain.Carteira{Endereco: address, ChavePublica: req.ChavePublica, CriadaEm: parseTime(wallet.CreatedAt)}, receiptFromOperation(op), nil
}

func (f *FabricLedger) ConsultarSaldo(ctx context.Context, address string) (ledgerdomain.Saldo, error) {
	if err := f.ensureContext(ctx); err != nil {
		return ledgerdomain.Saldo{}, err
	}
	data, err := f.client.EvaluateTransaction(ctx, "GetBalance", address)
	if err != nil {
		return ledgerdomain.Saldo{}, err
	}
	var available, locked int64
	n, err := fmt.Sscanf(strings.TrimSpace(string(data)), "disponivel=%d bloqueado=%d", &available, &locked)
	if err != nil || n != 2 {
		return ledgerdomain.Saldo{}, fmt.Errorf("resposta de saldo inválida: %s", data)
	}
	return ledgerdomain.Saldo{Carteira: address, Disponivel: ledgerdomain.Quantia(available), Bloqueado: ledgerdomain.Quantia(locked)}, nil
}

func (f *FabricLedger) Transferir(ctx context.Context, req ledgerdomain.Transferencia) (ledgerdomain.Recibo, error) {
	if strings.TrimSpace(req.IDOperacao) == "" || req.Autorizacao.Carteira == "" || req.Destino == "" || req.Valor <= 0 || len(req.Autorizacao.Assinatura) != 64 {
		return ledgerdomain.Recibo{}, errors.New("dados de transferência inválidos")
	}
	return f.submitOperation(ctx, req.IDOperacao, "Transfer", req.IDOperacao, req.Autorizacao.Carteira, req.Destino,
		fmt.Sprintf("%d", req.Valor), fmt.Sprintf("%d", req.Autorizacao.Nonce), hex.EncodeToString(req.Autorizacao.Assinatura))
}

func (f *FabricLedger) BloquearReserva(ctx context.Context, req ledgerdomain.BloqueioReserva) (ledgerdomain.Recibo, error) {
	if req.IDOperacao == "" || req.IDReserva == "" || req.Autorizacao.Carteira == "" || req.ValorTotal <= 0 || len(req.Pernas) == 0 || len(req.Autorizacao.Assinatura) != 64 {
		return ledgerdomain.Recibo{}, errors.New("dados de bloqueio de reserva inválidos")
	}
	var sum ledgerdomain.Quantia
	seen := make(map[string]bool, len(req.Pernas))
	for _, leg := range req.Pernas {
		if leg.IDTrecho == "" || leg.EmpresaID == "" || leg.CarteiraMotorista == "" || leg.Valor <= 0 || seen[leg.IDTrecho] {
			return ledgerdomain.Recibo{}, fmt.Errorf("perna financeira inválida ou repetida: %s", leg.IDTrecho)
		}
		seen[leg.IDTrecho] = true
		if sum > ledgerdomain.Quantia(^uint64(0)>>1)-leg.Valor {
			return ledgerdomain.Recibo{}, errors.New("soma das pernas excede int64")
		}
		sum += leg.Valor
	}
	if sum != req.ValorTotal {
		return ledgerdomain.Recibo{}, fmt.Errorf("soma das pernas (%d) difere do total (%d)", sum, req.ValorTotal)
	}
	legsJSON, err := json.Marshal(req.Pernas)
	if err != nil {
		return ledgerdomain.Recibo{}, err
	}
	return f.submitOperation(ctx, req.IDOperacao, "CreateEscrow", req.IDOperacao, req.IDReserva,
		req.Autorizacao.Carteira, fmt.Sprintf("%d", req.ValorTotal), string(legsJSON),
		fmt.Sprintf("%d", req.Autorizacao.Nonce), hex.EncodeToString(req.Autorizacao.Assinatura))
}

func (f *FabricLedger) ConfirmarTrechoConcluido(ctx context.Context, req ledgerdomain.ConfirmacaoTrecho) (ledgerdomain.Recibo, error) {
	if req.IDOperacao == "" || req.IDReserva == "" || req.IDTrecho == "" || req.Autorizacao.Carteira == "" || len(req.Autorizacao.Assinatura) != 64 {
		return ledgerdomain.Recibo{}, errors.New("dados de confirmação de trecho inválidos")
	}
	return f.submitOperation(ctx, req.IDOperacao, "CompleteEscrowLeg", req.IDOperacao, req.IDReserva,
		req.IDTrecho, req.Autorizacao.Carteira, fmt.Sprintf("%d", req.Autorizacao.Nonce), hex.EncodeToString(req.Autorizacao.Assinatura))
}

func (f *FabricLedger) CancelarReserva(ctx context.Context, req ledgerdomain.CancelamentoReserva) (ledgerdomain.Recibo, error) {
	if req.IDOperacao == "" || req.IDReserva == "" || req.Autorizacao.Carteira == "" || len(req.Autorizacao.Assinatura) != 64 {
		return ledgerdomain.Recibo{}, errors.New("dados de cancelamento inválidos")
	}
	return f.submitOperation(ctx, req.IDOperacao, "RefundEscrow", req.IDOperacao, req.IDReserva,
		req.Autorizacao.Carteira, fmt.Sprintf("%d", req.Autorizacao.Nonce), hex.EncodeToString(req.Autorizacao.Assinatura))
}

func (f *FabricLedger) ConsultarOperacao(ctx context.Context, id string) (ledgerdomain.Recibo, error) {
	if err := f.ensureContext(ctx); err != nil {
		return ledgerdomain.Recibo{}, err
	}
	op, err := f.getOperation(ctx, id)
	if err != nil {
		return ledgerdomain.Recibo{}, err
	}
	return receiptFromOperation(op), nil
}

func (f *FabricLedger) ConsultarEscrow(ctx context.Context, idReserva string) (ledgerdomain.Escrow, error) {
	if err := f.ensureContext(ctx); err != nil {
		return ledgerdomain.Escrow{}, err
	}
	data, err := f.client.EvaluateTransaction(ctx, "GetEscrow", idReserva)
	if err != nil {
		message := strings.ToLower(err.Error())
		if strings.Contains(message, "escrow:") && (strings.Contains(message, "não encontrado") || strings.Contains(message, "nao encontrado") || strings.Contains(message, "not found")) {
			return ledgerdomain.Escrow{}, fmt.Errorf("%w: %s", ledgerdomain.ErrRegistroNaoEncontrado, idReserva)
		}
		return ledgerdomain.Escrow{}, err
	}
	var escrow escrowWire
	if err := json.Unmarshal(data, &escrow); err != nil {
		return ledgerdomain.Escrow{}, err
	}
	result := ledgerdomain.Escrow{
		IDReserva: escrow.IDReserva, Pagador: escrow.Pagador, ValorTotal: ledgerdomain.Quantia(escrow.ValorTotal),
		Restante: ledgerdomain.Quantia(escrow.Restante), Reembolsado: ledgerdomain.Quantia(escrow.Reembolsado),
		Estado: escrow.Estado, CriadoEm: parseTime(escrow.CriadoEm), AtualizadoEm: parseTime(escrow.AtualizadoEm),
		Pernas: make([]ledgerdomain.PernaEscrow, 0, len(escrow.Pernas)),
	}
	for _, leg := range escrow.Pernas {
		result.Pernas = append(result.Pernas, ledgerdomain.PernaEscrow{IDTrecho: leg.IDTrecho, EmpresaID: leg.EmpresaID,
			CarteiraMotorista: leg.CarteiraMotorista, Valor: ledgerdomain.Quantia(leg.Valor),
			Concluida: leg.Concluida, TxID: leg.TxID, Liquidada: leg.Liquidada, PagamentoTxID: leg.PagamentoTxID})
	}
	return result, nil
}

func (f *FabricLedger) ConsultarHistorico(ctx context.Context, req ledgerdomain.ConsultaHistorico) ([]ledgerdomain.EventoHistorico, error) {
	if err := f.ensureContext(ctx); err != nil {
		return nil, err
	}
	limit := req.Limite
	if limit <= 0 {
		limit = 50
	}
	data, err := f.client.EvaluateTransaction(ctx, "GetWalletHistory", req.Carteira, fmt.Sprintf("%d", limit))
	if err != nil {
		return nil, err
	}
	var entries []historyWire
	if err := json.Unmarshal(data, &entries); err != nil {
		return nil, err
	}
	result := make([]ledgerdomain.EventoHistorico, 0, len(entries))
	for _, entry := range entries {
		result = append(result, ledgerdomain.EventoHistorico{ID: entry.TxID, Tipo: "wallet_state",
			Disponivel: ledgerdomain.Quantia(entry.Available), Bloqueado: ledgerdomain.Quantia(entry.Locked), CriadoEm: parseTime(entry.Timestamp)})
	}
	return result, nil
}

// ConsultarNonce consulta o próximo nonce que o chaincode espera para uma carteira.
func (f *FabricLedger) ConsultarNonce(ctx context.Context, endereco string) (uint64, error) {
	if err := f.ensureContext(ctx); err != nil {
		return 0, err
	}
	data, err := f.client.EvaluateTransaction(ctx, "GetNextNonce", endereco)
	if err != nil {
		return 0, err
	}
	var nonce uint64
	if _, err := fmt.Sscanf(strings.TrimSpace(string(data)), "%d", &nonce); err != nil {
		return 0, fmt.Errorf("nonce inválido retornado pelo chaincode: %q", data)
	}
	return nonce, nil
}

// Mint é exposto apenas para provisionamento/testes de laboratório. O próprio
// chaincode restringe a chamada ao MSP administrador configurado.
func (f *FabricLedger) Mint(ctx context.Context, idOperacao, destino string, valor ledgerdomain.Quantia) (ledgerdomain.Recibo, error) {
	if strings.TrimSpace(destino) == "" || valor <= 0 {
		return ledgerdomain.Recibo{}, errors.New("destino e valor de emissão devem ser positivos")
	}
	return f.submitOperation(ctx, idOperacao, "Mint", idOperacao, destino, fmt.Sprintf("%d", valor))
}
