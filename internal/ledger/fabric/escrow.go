package fabric

import (
	"encoding/hex"
	"encoding/json"
	"fmt"
	"strconv"

	domain "vaijunto/internal/ledger"
)

// FabricEscrow representa o estado financeiro de uma reserva no chaincode.
type FabricEscrow struct {
	ID        string            `json:"id"`
	Passenger string            `json:"passenger"`
	Amount    int64             `json:"amount"`
	Remaining int64             `json:"remaining"`
	Status    string            `json:"status"`
	Legs      []FabricEscrowLeg `json:"legs"`
	Outputs   []FabricPayout    `json:"outputs"`
}

// FabricEscrowLeg representa uma perna financeira registrada no escrow.
type FabricEscrowLeg struct {
	IDTrecho          string `json:"idTrecho"`
	EmpresaID         string `json:"empresaId"`
	CarteiraMotorista string `json:"carteiraMotorista"`
	Valor             int64  `json:"valor"`
	Concluida         bool   `json:"concluida"`
}

// FabricPayout registra um pagamento efetivamente realizado a partir de uma perna.
type FabricPayout struct {
	IDTrecho string `json:"idTrecho"`
	Address  string `json:"address"`
	Amount   int64  `json:"amount"`
}

// OperationResult representa o recibo retornado pelas novas transações do chaincode.
type OperationResult struct {
	IDOperacao   string `json:"idOperacao"`
	Tipo         string `json:"tipo"`
	IDReserva    string `json:"idReserva"`
	IDTrecho     string `json:"idTrecho,omitempty"`
	HashIntencao string `json:"hashIntencao"`
	TxID         string `json:"txId"`
	Estado       string `json:"estado"`
	ConfirmadoEm string `json:"confirmadoEm"`
}

// submitOperation submete uma transação e interpreta o OperationRecord retornado.
func (c *Client) submitOperation(
	function string,
	args ...string,
) (OperationResult, error) {
	result, err := c.submit(function, args...)
	if err != nil {
		return OperationResult{}, err
	}

	var operation OperationResult
	if err := json.Unmarshal(result, &operation); err != nil {
		return OperationResult{}, fmt.Errorf(
			"falha ao interpretar resultado de %s: %w",
			function,
			err,
		)
	}

	if operation.IDOperacao == "" || operation.TxID == "" {
		return OperationResult{}, fmt.Errorf(
			"resposta de %s não contém identificador da operação ou TxID",
			function,
		)
	}

	return operation, nil
}

// CreateEscrow bloqueia o valor total e registra todas as pernas financeiras.
// A assinatura deve ter sido criada sobre o mesmo BloqueioReserva recebido.
func (c *Client) CreateEscrow(
	req domain.BloqueioReserva,
) (OperationResult, error) {
	if req.IDOperacao == "" || req.IDReserva == "" || req.ValorTotal <= 0 {
		return OperationResult{}, fmt.Errorf("dados de bloqueio inválidos")
	}
	if len(req.Pernas) == 0 {
		return OperationResult{}, fmt.Errorf("o bloqueio precisa conter ao menos uma perna financeira")
	}
	if req.Autorizacao.Carteira == "" || len(req.Autorizacao.Assinatura) == 0 {
		return OperationResult{}, fmt.Errorf("autorização do passageiro inválida")
	}

	legs := make([]signedEscrowLeg, 0, len(req.Pernas))
	seen := make(map[string]struct{}, len(req.Pernas))
	var total int64
	const maxInt64 = int64(^uint64(0) >> 1)

	for _, leg := range req.Pernas {
		if leg.IDTrecho == "" ||
			leg.EmpresaID == "" ||
			leg.CarteiraMotorista == "" ||
			leg.Valor <= 0 {
			return OperationResult{}, fmt.Errorf("perna financeira inválida")
		}

		if _, exists := seen[leg.IDTrecho]; exists {
			return OperationResult{}, fmt.Errorf("trecho duplicado: %s", leg.IDTrecho)
		}
		seen[leg.IDTrecho] = struct{}{}

		value := int64(leg.Valor)
		if total > maxInt64-value {
			return OperationResult{}, fmt.Errorf("soma das pernas excede o limite suportado")
		}
		total += value

		legs = append(legs, signedEscrowLeg{
			IDTrecho:          leg.IDTrecho,
			EmpresaID:         leg.EmpresaID,
			CarteiraMotorista: leg.CarteiraMotorista,
			Valor:             value,
		})
	}

	if total != int64(req.ValorTotal) {
		return OperationResult{}, fmt.Errorf(
			"soma das pernas (%d) diferente do valor total (%d)",
			total,
			req.ValorTotal,
		)
	}

	legsJSON, err := json.Marshal(legs)
	if err != nil {
		return OperationResult{}, fmt.Errorf("falha ao serializar pernas financeiras: %w", err)
	}

	return c.submitOperation(
		"CreateEscrow",
		req.IDOperacao,
		req.IDReserva,
		req.Autorizacao.Carteira,
		strconv.FormatInt(int64(req.ValorTotal), 10),
		string(legsJSON),
		strconv.FormatUint(req.Autorizacao.Nonce, 10),
		hex.EncodeToString(req.Autorizacao.Assinatura),
	)
}

// SettleEscrowSegment paga somente a perna identificada em ConfirmacaoTrecho.
// O chaincode recupera o motorista e o valor do escrow; o cliente não os escolhe.
func (c *Client) SettleEscrowSegment(
	req domain.ConfirmacaoTrecho,
) (OperationResult, error) {
	if req.IDOperacao == "" ||
		req.IDReserva == "" ||
		req.IDTrecho == "" ||
		req.Autorizacao.Carteira == "" ||
		len(req.Autorizacao.Assinatura) == 0 {
		return OperationResult{}, fmt.Errorf("confirmação de trecho inválida")
	}

	return c.submitOperation(
		"SettleEscrowSegment",
		req.IDOperacao,
		req.IDReserva,
		req.IDTrecho,
		req.Autorizacao.Carteira,
		strconv.FormatUint(req.Autorizacao.Nonce, 10),
		hex.EncodeToString(req.Autorizacao.Assinatura),
	)
}

// RefundEscrow devolve ao passageiro somente o valor que ainda está bloqueado.
func (c *Client) RefundEscrow(
	req domain.CancelamentoReserva,
) (OperationResult, error) {
	if req.IDOperacao == "" ||
		req.IDReserva == "" ||
		req.Autorizacao.Carteira == "" ||
		len(req.Autorizacao.Assinatura) == 0 {
		return OperationResult{}, fmt.Errorf("solicitação de cancelamento inválida")
	}

	return c.submitOperation(
		"RefundEscrow",
		req.IDOperacao,
		req.IDReserva,
		req.Autorizacao.Carteira,
		req.CodigoMotivo,
		strconv.FormatUint(req.Autorizacao.Nonce, 10),
		hex.EncodeToString(req.Autorizacao.Assinatura),
	)
}

// GetEscrow consulta o estado financeiro completo de uma reserva.
func (c *Client) GetEscrow(idReserva string) (*FabricEscrow, error) {
	if idReserva == "" {
		return nil, fmt.Errorf("ID da reserva não informado")
	}

	result, err := c.evaluate("GetEscrow", idReserva)
	if err != nil {
		return nil, err
	}

	var escrow FabricEscrow
	if err := json.Unmarshal(result, &escrow); err != nil {
		return nil, fmt.Errorf("falha ao interpretar escrow: %w", err)
	}

	return &escrow, nil
}

// GetOperation consulta o recibo idempotente armazenado em op:<IDOperacao>.
func (c *Client) GetOperation(idOperacao string) (*OperationResult, error) {
	if idOperacao == "" {
		return nil, fmt.Errorf("ID da operação não informado")
	}

	result, err := c.evaluate("GetOperation", idOperacao)
	if err != nil {
		return nil, err
	}

	var operation OperationResult
	if err := json.Unmarshal(result, &operation); err != nil {
		return nil, fmt.Errorf("falha ao interpretar operação: %w", err)
	}

	return &operation, nil
}
