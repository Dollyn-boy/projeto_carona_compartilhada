package fabric

import (
	"context"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"time"

	domain "vaijunto/internal/ledger"
)

// FabricLedger implementa a fronteira financeira do VaiJunto utilizando
// um Client Fabric compartilhado pela aplicação.
//
// O Client é criado na inicialização do servidor e fechado pelo componente
// que o criou. FabricLedger não abre nem fecha conexões próprias.
type FabricLedger struct {
	client *Client
}

// NewFabricLedger recebe um Client já conectado ao Fabric.
func NewFabricLedger(client *Client) (*FabricLedger, error) {
	if client == nil {
		return nil, fmt.Errorf("cliente Fabric não informado")
	}

	return &FabricLedger{client: client}, nil
}

// Garante em tempo de compilação que FabricLedger implementa domain.Ledger.
var _ domain.Ledger = (*FabricLedger)(nil)

// RegistrarCarteira ainda não pode ser implementado com segurança pelo
// chaincode atual: CadastroCarteira exige AssinaturaPosse, mas CreateWallet
// recebe somente a chave pública e não valida prova de posse.
func (f *FabricLedger) RegistrarCarteira(
	ctx context.Context,
	req domain.CadastroCarteira,
) (domain.Carteira, domain.Recibo, error) {
	if err := contextError(ctx); err != nil {
		return domain.Carteira{}, domain.Recibo{}, err
	}
	if len(req.ChavePublica) == 0 || len(req.AssinaturaPosse) == 0 {
		return domain.Carteira{}, domain.Recibo{}, fmt.Errorf(
			"chave pública e assinatura de prova de posse são obrigatórias",
		)
	}

	return domain.Carteira{}, domain.Recibo{}, fmt.Errorf(
		"registro de carteira indisponível: o chaincode CreateWallet atual não recebe nem valida AssinaturaPosse",
	)
}

// ConsultarSaldo recupera Balance e Locked diretamente da carteira no ledger.
func (f *FabricLedger) ConsultarSaldo(
	ctx context.Context,
	endereco string,
) (domain.Saldo, error) {
	if err := contextError(ctx); err != nil {
		return domain.Saldo{}, err
	}
	if endereco == "" {
		return domain.Saldo{}, fmt.Errorf("endereço da carteira não informado")
	}

	wallet, err := f.client.GetWallet(endereco)
	if err != nil {
		return domain.Saldo{}, err
	}

	return domain.Saldo{
		Carteira:   wallet.Address,
		Disponivel: domain.Quantia(wallet.Balance),
		Bloqueado:  domain.Quantia(wallet.Locked),
	}, nil
}

// Transferir submete uma transferência assinada pelo proprietário da carteira
// de origem. A assinatura deve ter sido criada sobre o payload esperado pelo
// chaincode: id, from, to, amount e nonce.
func (f *FabricLedger) Transferir(
	ctx context.Context,
	req domain.Transferencia,
) (domain.Recibo, error) {
	if err := contextError(ctx); err != nil {
		return domain.Recibo{}, err
	}
	if req.IDOperacao == "" || req.Destino == "" || req.Valor <= 0 {
		return domain.Recibo{}, fmt.Errorf("dados de transferência inválidos")
	}
	if req.Autorizacao.Carteira == "" || len(req.Autorizacao.Assinatura) == 0 {
		return domain.Recibo{}, fmt.Errorf("autorização da carteira de origem inválida")
	}

	_, err := f.client.submit(
		"Transfer",
		req.IDOperacao,
		req.Autorizacao.Carteira,
		req.Destino,
		formatInt64(int64(req.Valor)),
		formatUint64(req.Autorizacao.Nonce),
		hex.EncodeToString(req.Autorizacao.Assinatura),
	)
	if err != nil {
		return domain.Recibo{}, err
	}

	// SubmitTransaction só retorna após o fluxo de submissão/commit do Gateway.
	// O chaincode atual não retorna um OperationRecord com TxID para Transfer,
	// portanto o recibo ainda não consegue preencher TxID.
	return domain.Recibo{
		IDOperacao: req.IDOperacao,
		Estado:     "CONFIRMADA",
	}, nil
}

// BloquearReserva cria o escrow e registra todas as pernas financeiras.
func (f *FabricLedger) BloquearReserva(
	ctx context.Context,
	req domain.BloqueioReserva,
) (domain.Recibo, error) {
	if err := contextError(ctx); err != nil {
		return domain.Recibo{}, err
	}

	operation, err := f.client.CreateEscrow(req)
	if err != nil {
		return domain.Recibo{}, err
	}

	return operationReceipt(operation, req.IDOperacao), nil
}

// ConfirmarTrechoConcluido liquida somente a perna identificada no pedido.
func (f *FabricLedger) ConfirmarTrechoConcluido(
	ctx context.Context,
	req domain.ConfirmacaoTrecho,
) (domain.Recibo, error) {
	if err := contextError(ctx); err != nil {
		return domain.Recibo{}, err
	}

	operation, err := f.client.SettleEscrowSegment(req)
	if err != nil {
		return domain.Recibo{}, err
	}

	return operationReceipt(operation, req.IDOperacao), nil
}

// CancelarReserva devolve ao passageiro o valor ainda bloqueado no escrow.
func (f *FabricLedger) CancelarReserva(
	ctx context.Context,
	req domain.CancelamentoReserva,
) (domain.Recibo, error) {
	if err := contextError(ctx); err != nil {
		return domain.Recibo{}, err
	}

	operation, err := f.client.RefundEscrow(req)
	if err != nil {
		return domain.Recibo{}, err
	}

	return operationReceipt(operation, req.IDOperacao), nil
}

// ConsultarOperacao recupera o OperationRecord armazenado pelo chaincode
// no namespace op:<IDOperacao>.
func (f *FabricLedger) ConsultarOperacao(
	ctx context.Context,
	idOperacao string,
) (domain.Recibo, error) {
	if err := contextError(ctx); err != nil {
		return domain.Recibo{}, err
	}
	if idOperacao == "" {
		return domain.Recibo{}, fmt.Errorf("ID da operação não informado")
	}

	result, err := f.client.evaluate("GetOperation", idOperacao)
	if err != nil {
		return domain.Recibo{}, err
	}

	var operation OperationResult
	if err := json.Unmarshal(result, &operation); err != nil {
		return domain.Recibo{}, fmt.Errorf(
			"falha ao interpretar operação %s: %w",
			idOperacao,
			err,
		)
	}

	return operationReceipt(operation, idOperacao), nil
}

// ConsultarEscrow converte a representação JSON do chaincode para os tipos
// independentes do Fabric definidos no pacote de domínio.
func (f *FabricLedger) ConsultarEscrow(
	ctx context.Context,
	idReserva string,
) (domain.Escrow, error) {
	if err := contextError(ctx); err != nil {
		return domain.Escrow{}, err
	}
	if idReserva == "" {
		return domain.Escrow{}, fmt.Errorf("ID da reserva não informado")
	}

	fabricEscrow, err := f.client.GetEscrow(idReserva)
	if err != nil {
		return domain.Escrow{}, err
	}

	legs := make([]domain.PernaEscrow, 0, len(fabricEscrow.Legs))
	for _, leg := range fabricEscrow.Legs {
		legs = append(legs, domain.PernaEscrow{
			IDTrecho:          leg.IDTrecho,
			EmpresaID:         leg.EmpresaID,
			CarteiraMotorista: leg.CarteiraMotorista,
			Valor:             domain.Quantia(leg.Valor),
			Concluida:         leg.Concluida,
		})
	}

	return domain.Escrow{
		IDReserva:     fabricEscrow.ID,
		Pagador:       fabricEscrow.Passenger,
		ValorTotal:    domain.Quantia(fabricEscrow.Amount),
		ValorRestante: domain.Quantia(fabricEscrow.Remaining),
		Estado:        fabricEscrow.Status,
		Pernas:        legs,
	}, nil
}

// ConsultarHistorico ainda não possui uma consulta equivalente no chaincode.
// Retorna erro explícito para não simular um histórico incompleto.
func (f *FabricLedger) ConsultarHistorico(
	ctx context.Context,
	req domain.ConsultaHistorico,
) ([]domain.EventoHistorico, error) {
	if err := contextError(ctx); err != nil {
		return nil, err
	}
	if req.Carteira == "" {
		return nil, fmt.Errorf("carteira não informada para consulta de histórico")
	}

	return nil, fmt.Errorf(
		"consulta de histórico ainda não implementada no chaincode Fabric",
	)
}

func operationReceipt(
	operation OperationResult,
	fallbackID string,
) domain.Recibo {
	id := operation.IDOperacao
	if id == "" {
		id = fallbackID
	}

	var confirmedAt time.Time
	if operation.ConfirmadoEm != "" {
		confirmedAt, _ = time.Parse(time.RFC3339Nano, operation.ConfirmadoEm)
	}

	return domain.Recibo{
		IDOperacao:   id,
		TxID:         operation.TxID,
		Estado:       operation.Estado,
		ConfirmadoEm: confirmedAt,
	}
}

func contextError(ctx context.Context) error {
	if ctx == nil {
		return nil
	}
	return ctx.Err()
}

func formatInt64(value int64) string {
	return fmt.Sprintf("%d", value)
}

func formatUint64(value uint64) string {
	return fmt.Sprintf("%d", value)
}
