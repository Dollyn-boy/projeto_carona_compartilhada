// Package ledger define a fronteira entre os casos de uso do VaiJunto e o
// ledger financeiro compartilhado. Os tipos não dependem do SDK do Fabric;
// a implementação concreta será adicionada em internal/ledger/fabric.
package ledger

import (
	"context"
	"time"
)

// Quantia representa unidades mínimas de VJcoin. Uma VJC equivale a 100
// unidades mínimas. Valores financeiros não devem usar ponto flutuante.
type Quantia int64

// Ledger reúne as operações que a aplicação precisa do ledger compartilhado.
// Métodos de escrita devem ser idempotentes e retornar o TxID do Fabric.
type Ledger interface {
	RegistrarCarteira(ctx context.Context, req CadastroCarteira) (Carteira, Recibo, error)
	ConsultarSaldo(ctx context.Context, endereco string) (Saldo, error)
	Transferir(ctx context.Context, req Transferencia) (Recibo, error)
	BloquearReserva(ctx context.Context, req BloqueioReserva) (Recibo, error)
	ConfirmarTrechoConcluido(ctx context.Context, req ConfirmacaoTrecho) (Recibo, error)
	CancelarReserva(ctx context.Context, req CancelamentoReserva) (Recibo, error)
	RegistrarAvaliacao(ctx context.Context, req RegistroAvaliacao) (Recibo, error)
	ConsultarOperacao(ctx context.Context, idOperacao string) (Recibo, error)
	ConsultarEscrow(ctx context.Context, idReserva string) (Escrow, error)
	ConsultarHistorico(ctx context.Context, req ConsultaHistorico) ([]EventoHistorico, error)
}

// CadastroCarteira contém os dados necessários para provar posse da chave
// privada correspondente à chave pública. O endereço é calculado no chaincode.
type CadastroCarteira struct {
	ChavePublica    []byte
	AssinaturaPosse []byte
}

// Carteira é a representação pública de uma conta financeira.
type Carteira struct {
	Endereco     string
	ChavePublica []byte
	CriadaEm     time.Time
}

// AutorizacaoUsuario acompanha uma operação assinada pelo dono da carteira.
// A assinatura cobre o tipo e todos os campos da operação, incluindo o nonce.
type AutorizacaoUsuario struct {
	Carteira   string
	Nonce      uint64
	Assinatura []byte
}

// Transferencia move VJC entre duas carteiras na mesma transação do ledger.
type Transferencia struct {
	IDOperacao  string
	Destino     string
	Valor       Quantia
	Autorizacao AutorizacaoUsuario
}

// PernaFinanceira identifica a parcela do escrow destinada ao motorista de
// um trecho do itinerário.
type PernaFinanceira struct {
	IDTrecho          string
	EmpresaID         string
	CarteiraMotorista string
	Valor             Quantia
}

// BloqueioReserva reserva o valor integral de um itinerário. A soma de Pernas
// deve ser exatamente igual a ValorTotal.
type BloqueioReserva struct {
	IDOperacao  string
	IDReserva   string
	ValorTotal  Quantia
	Pernas      []PernaFinanceira
	Autorizacao AutorizacaoUsuario
}

// ConfirmacaoTrecho registra a conclusão da perna pelo motorista associado.
type ConfirmacaoTrecho struct {
	IDOperacao  string
	IDReserva   string
	IDTrecho    string
	Autorizacao AutorizacaoUsuario
}

// CancelamentoReserva solicita o cancelamento integral do itinerário. O
// chaincode aplica a política versionada e calcula reembolso/retenção.
type CancelamentoReserva struct {
	IDOperacao   string
	IDReserva    string
	CodigoMotivo string
	Autorizacao  AutorizacaoUsuario
}

// RegistroAvaliacao representa avaliação ou ocorrência assinada e append-only.
type RegistroAvaliacao struct {
	IDEvento         string
	IDReserva        string
	CarteiraAvaliada string
	Nota             int
	TipoEvento       string
	HashEvidencia    string
	Autorizacao      AutorizacaoUsuario
}

// Saldo separa créditos disponíveis dos que estão bloqueados em escrows.
type Saldo struct {
	Carteira   string
	Disponivel Quantia
	Bloqueado  Quantia
}

// Recibo identifica o resultado de uma operação persistida no Fabric.
type Recibo struct {
	IDOperacao   string
	TxID         string
	Estado       string
	ConfirmadoEm time.Time
}

// Escrow representa o bloqueio financeiro de uma reserva e suas pernas.
type Escrow struct {
	IDReserva  string
	Pagador    string
	ValorTotal Quantia
	Estado     string
	Pernas     []PernaEscrow
	PoliticaID string
	CriadoEm   time.Time
}

// PernaEscrow informa o destinatário e a situação de conclusão de uma perna.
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

// EventoHistorico é uma visualização simples de uma movimentação ou evento.
type EventoHistorico struct {
	ID        string
	Tipo      string
	Origem    string
	Destino   string
	ReservaID string
	Valor     Quantia
	CriadoEm  time.Time
}
