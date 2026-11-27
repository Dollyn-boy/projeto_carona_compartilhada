package ledger

import (
	"context"
	"time"
)

// Quantia representa unidades mínimas de VJcoin.
// Uma VJC equivale a 100 unidades mínimas.
type Quantia int64

// Ledger define as operações financeiras disponíveis para o VaiJunto.
type Ledger interface {
	RegistrarCarteira(
		ctx context.Context,
		req CadastroCarteira,
	) (Carteira, Recibo, error)

	ConsultarSaldo(
		ctx context.Context,
		endereco string,
	) (Saldo, error)

	Transferir(
		ctx context.Context,
		req Transferencia,
	) (Recibo, error)

	BloquearReserva(
		ctx context.Context,
		req BloqueioReserva,
	) (Recibo, error)

	ConfirmarTrechoConcluido(
		ctx context.Context,
		req ConfirmacaoTrecho,
	) (Recibo, error)

	CancelarReserva(
		ctx context.Context,
		req CancelamentoReserva,
	) (Recibo, error)

	ConsultarOperacao(
		ctx context.Context,
		idOperacao string,
	) (Recibo, error)

	ConsultarEscrow(
		ctx context.Context,
		idReserva string,
	) (Escrow, error)

	ConsultarHistorico(
		ctx context.Context,
		req ConsultaHistorico,
	) ([]EventoHistorico, error)
}

// CadastroCarteira contém os dados para provar a posse da chave privada.
type CadastroCarteira struct {
	ChavePublica    []byte
	AssinaturaPosse []byte
}

// Carteira representa publicamente uma conta financeira.
type Carteira struct {
	Endereco     string
	ChavePublica []byte
	CriadaEm     time.Time
}

// AutorizacaoUsuario acompanha uma operação assinada pelo proprietário
// da carteira. A assinatura cobre os dados da operação e o nonce.
type AutorizacaoUsuario struct {
	Carteira   string
	Nonce      uint64
	Assinatura []byte
}

// Transferencia move créditos entre duas carteiras.
type Transferencia struct {
	IDOperacao  string
	Destino     string
	Valor       Quantia
	Autorizacao AutorizacaoUsuario
}

// PernaFinanceira define antecipadamente o pagamento de um trecho.
type PernaFinanceira struct {
	IDTrecho          string
	EmpresaID         string
	CarteiraMotorista string
	Valor             Quantia
}

// BloqueioReserva registra o valor total e sua distribuição prevista.
type BloqueioReserva struct {
	IDOperacao  string
	IDReserva   string
	ValorTotal  Quantia
	Pernas      []PernaFinanceira
	Autorizacao AutorizacaoUsuario
}

// ConfirmacaoTrecho solicita a liquidação de uma perna já registrada.
type ConfirmacaoTrecho struct {
	IDOperacao  string
	IDReserva   string
	IDTrecho    string
	Autorizacao AutorizacaoUsuario
}

// CancelamentoReserva solicita a devolução de todo o valor restante.
// Pagamentos de trechos já concluídos não são revertidos.
type CancelamentoReserva struct {
	IDOperacao   string
	IDReserva    string
	CodigoMotivo string
	Autorizacao  AutorizacaoUsuario
}

// Saldo separa créditos disponíveis dos bloqueados.
type Saldo struct {
	Carteira   string
	Disponivel Quantia
	Bloqueado  Quantia
}

// Recibo identifica o resultado de uma operação persistida.
type Recibo struct {
	IDOperacao   string
	TxID         string
	Estado       string
	ConfirmadoEm time.Time
}

// Escrow representa o compromisso financeiro de uma reserva.
type Escrow struct {
	IDReserva     string
	Pagador       string
	ValorTotal    Quantia
	ValorRestante Quantia
	Estado        string
	Pernas        []PernaEscrow
	CriadoEm      time.Time
}

// PernaEscrow representa o estado financeiro de um trecho.
type PernaEscrow struct {
	IDTrecho          string
	EmpresaID         string
	CarteiraMotorista string
	Valor             Quantia
	Concluida         bool
}

// ConsultaHistorico limita a consulta ao histórico de uma carteira.
type ConsultaHistorico struct {
	Carteira string
	Limite   int
}

// EventoHistorico representa uma movimentação ou evento financeiro.
type EventoHistorico struct {
	ID        string
	Tipo      string
	Origem    string
	Destino   string
	ReservaID string
	Valor     Quantia
	CriadoEm  time.Time
}