// Package ledger define a fronteira entre os casos de uso do VaiJunto e o
// ledger financeiro compartilhado. Os tipos não dependem do SDK do Fabric.
package ledger

import (
	"context"
	"errors"
	"time"
)

var ErrRegistroNaoEncontrado = errors.New("registro do ledger não encontrado")

// Quantia representa unidades mínimas de VJcoin. 1 VJC = 100 unidades mínimas.
// Valores financeiros nunca devem usar ponto flutuante nesta camada.
type Quantia int64

type Ledger interface {
	RegistrarCarteira(ctx context.Context, req CadastroCarteira) (Carteira, Recibo, error)
	ConsultarSaldo(ctx context.Context, endereco string) (Saldo, error)
	Transferir(ctx context.Context, req Transferencia) (Recibo, error)
	BloquearReserva(ctx context.Context, req BloqueioReserva) (Recibo, error)
	ConfirmarTrechoConcluido(ctx context.Context, req ConfirmacaoTrecho) (Recibo, error)
	CancelarReserva(ctx context.Context, req CancelamentoReserva) (Recibo, error)
	ConsultarOperacao(ctx context.Context, idOperacao string) (Recibo, error)
	ConsultarEscrow(ctx context.Context, idReserva string) (Escrow, error)
	ConsultarHistorico(ctx context.Context, req ConsultaHistorico) ([]EventoHistorico, error)
}

type CadastroCarteira struct {
	ChavePublica    []byte
	AssinaturaPosse []byte
}
type Carteira struct {
	Endereco     string
	ChavePublica []byte
	CriadaEm     time.Time
}
type AutorizacaoUsuario struct {
	Carteira   string
	Nonce      uint64
	Assinatura []byte
}
type Transferencia struct {
	IDOperacao  string
	Destino     string
	Valor       Quantia
	Autorizacao AutorizacaoUsuario
}
type PernaFinanceira struct {
	IDTrecho          string  `json:"idTrecho"`
	EmpresaID         string  `json:"empresaId"`
	CarteiraMotorista string  `json:"carteiraMotorista"`
	Valor             Quantia `json:"valor"`
}
type BloqueioReserva struct {
	IDOperacao  string
	IDReserva   string
	ValorTotal  Quantia
	Pernas      []PernaFinanceira
	Autorizacao AutorizacaoUsuario
}
type ConfirmacaoTrecho struct {
	IDOperacao  string
	IDReserva   string
	IDTrecho    string
	Autorizacao AutorizacaoUsuario
}
type CancelamentoReserva struct {
	IDOperacao   string
	IDReserva    string
	CodigoMotivo string // motivo operacional; não altera o reembolso financeiro no MVP.
	Autorizacao  AutorizacaoUsuario
}
type Saldo struct {
	Carteira   string
	Disponivel Quantia
	Bloqueado  Quantia
}
type Recibo struct {
	IDOperacao   string
	TxID         string
	Estado       string
	ConfirmadoEm time.Time
}
type Escrow struct {
	IDReserva    string
	Pagador      string
	ValorTotal   Quantia
	Restante     Quantia
	Reembolsado  Quantia
	Estado       string
	Pernas       []PernaEscrow
	CriadoEm     time.Time
	AtualizadoEm time.Time
}
type PernaEscrow struct {
	IDTrecho          string
	EmpresaID         string
	CarteiraMotorista string
	Valor             Quantia
	Concluida         bool
	TxID              string
	Liquidada         bool
	PagamentoTxID     string
}
type ConsultaHistorico struct {
	Carteira string
	Limite   int
}
type EventoHistorico struct {
	ID         string
	Tipo       string
	Origem     string
	Destino    string
	ReservaID  string
	Valor      Quantia
	Disponivel Quantia
	Bloqueado  Quantia
	CriadoEm   time.Time
}
