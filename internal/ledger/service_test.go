package ledger

import (
	"context"
	"fmt"
	"sync"
	"testing"

	"vaijunto/internal/dominio"
)

type fakeWalletLinks struct{ addresses map[string]string }

func (f *fakeWalletLinks) AssociarCarteiraUsuario(user, address string) error {
	if f.addresses == nil {
		f.addresses = make(map[string]string)
	}
	f.addresses[user] = address
	return nil
}
func (f *fakeWalletLinks) CarteiraUsuario(user string) (string, error) {
	address := f.addresses[user]
	if address == "" {
		return "", fmt.Errorf("carteira de %s ausente", user)
	}
	return address, nil
}

type fakeServiceLedger struct {
	mu            sync.Mutex
	operations    map[string]Recibo
	wallets       map[string]bool
	nonces        map[string]uint64
	escrows       map[string]Escrow
	blockCalls    int
	completeCalls int
	refundCalls   int
	lastBlock     BloqueioReserva
}

func newFakeServiceLedger() *fakeServiceLedger {
	return &fakeServiceLedger{operations: map[string]Recibo{}, wallets: map[string]bool{},
		nonces: map[string]uint64{}, escrows: map[string]Escrow{}}
}
func (f *fakeServiceLedger) nextReceipt(id, state string) Recibo {
	return Recibo{IDOperacao: id, TxID: "tx-" + id, Estado: state}
}
func (f *fakeServiceLedger) RegistrarCarteira(_ context.Context, req CadastroCarteira) (Carteira, Recibo, error) {
	address, err := DeriveWalletAddress(fmt.Sprintf("%x", req.ChavePublica))
	if err != nil {
		return Carteira{}, Recibo{}, err
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	f.wallets[address] = true
	f.nonces[address] = 0
	op := "wallet-register:" + address
	receipt := f.nextReceipt(op, "CONFIRMADA")
	f.operations[op] = receipt
	return Carteira{Endereco: address, ChavePublica: req.ChavePublica}, receipt, nil
}
func (f *fakeServiceLedger) ConsultarSaldo(_ context.Context, address string) (Saldo, error) {
	return Saldo{Carteira: address}, nil
}
func (f *fakeServiceLedger) Transferir(_ context.Context, req Transferencia) (Recibo, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	receipt := f.nextReceipt(req.IDOperacao, "CONFIRMADA")
	f.operations[req.IDOperacao] = receipt
	f.nonces[req.Autorizacao.Carteira]++
	return receipt, nil
}
func (f *fakeServiceLedger) BloquearReserva(_ context.Context, req BloqueioReserva) (Recibo, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.blockCalls++
	f.lastBlock = req
	receipt := f.nextReceipt(req.IDOperacao, "CONFIRMADA")
	f.operations[req.IDOperacao] = receipt
	f.nonces[req.Autorizacao.Carteira]++
	legs := make([]PernaEscrow, 0, len(req.Pernas))
	for _, leg := range req.Pernas {
		legs = append(legs, PernaEscrow{IDTrecho: leg.IDTrecho, EmpresaID: leg.EmpresaID,
			CarteiraMotorista: leg.CarteiraMotorista, Valor: leg.Valor})
	}
	f.escrows[req.IDReserva] = Escrow{IDReserva: req.IDReserva, Pagador: req.Autorizacao.Carteira,
		ValorTotal: req.ValorTotal, Restante: req.ValorTotal, Estado: "LOCKED", Pernas: legs}
	return receipt, nil
}
func (f *fakeServiceLedger) ConfirmarTrechoConcluido(_ context.Context, req ConfirmacaoTrecho) (Recibo, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.completeCalls++
	receipt := f.nextReceipt(req.IDOperacao, "CONFIRMADA")
	f.operations[req.IDOperacao] = receipt
	f.nonces[req.Autorizacao.Carteira]++
	escrow := f.escrows[req.IDReserva]
	for i := range escrow.Pernas {
		if escrow.Pernas[i].IDTrecho == req.IDTrecho && !escrow.Pernas[i].Concluida {
			escrow.Pernas[i].Concluida = true
		}
	}
	allDone := true
	for _, leg := range escrow.Pernas {
		if !leg.Concluida {
			allDone = false
			break
		}
	}
	if allDone {
		escrow.Estado = "SETTLED"
		escrow.Restante = 0
	} else {
		escrow.Estado = "PARTIALLY_CONFIRMED"
	}
	f.escrows[req.IDReserva] = escrow
	return receipt, nil
}
func (f *fakeServiceLedger) CancelarReserva(_ context.Context, req CancelamentoReserva) (Recibo, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.refundCalls++
	receipt := f.nextReceipt(req.IDOperacao, "CONFIRMADA")
	f.operations[req.IDOperacao] = receipt
	f.nonces[req.Autorizacao.Carteira]++
	escrow := f.escrows[req.IDReserva]
	escrow.Reembolsado += escrow.Restante
	escrow.Restante = 0
	escrow.Estado = "CANCELLED"
	f.escrows[req.IDReserva] = escrow
	return receipt, nil
}
func (f *fakeServiceLedger) ConsultarOperacao(_ context.Context, id string) (Recibo, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	receipt, ok := f.operations[id]
	if !ok {
		return Recibo{}, ErrRegistroNaoEncontrado
	}
	return receipt, nil
}
func (f *fakeServiceLedger) ConsultarEscrow(_ context.Context, id string) (Escrow, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	escrow, ok := f.escrows[id]
	if !ok {
		return Escrow{}, ErrRegistroNaoEncontrado
	}
	return escrow, nil
}
func (f *fakeServiceLedger) ConsultarHistorico(context.Context, ConsultaHistorico) ([]EventoHistorico, error) {
	return nil, nil
}
func (f *fakeServiceLedger) ConsultarNonce(_ context.Context, address string) (uint64, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.nonces[address], nil
}
func (f *fakeServiceLedger) Mint(_ context.Context, id, _ string, _ Quantia) (Recibo, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	receipt := f.nextReceipt(id, "CONFIRMADA")
	f.operations[id] = receipt
	return receipt, nil
}

func TestServiceCreatesWalletsBlocksPerLegAndRetriesIdempotently(t *testing.T) {
	ctx := context.Background()
	chain := newFakeServiceLedger()
	links := &fakeWalletLinks{addresses: map[string]string{}}
	vault, err := NewWalletVault(t.TempDir()+"/wallets.enc", testMasterKey())
	if err != nil {
		t.Fatal(err)
	}
	service, err := NewService(chain, vault, links, ServiceConfig{EmpresaID: "empresa-a", BRLCentavosPorVJC: 100})
	if err != nil {
		t.Fatal(err)
	}
	passenger, err := service.GarantirCarteira(ctx, "passageiro")
	if err != nil {
		t.Fatal(err)
	}
	driver, err := service.GarantirCarteira(ctx, "motorista")
	if err != nil {
		t.Fatal(err)
	}

	itinerary := dominio.Itinerario{Passos: []dominio.Trecho{
		{EmpresaID: "empresa-a", IDCarona: "carona-10", Indice: 0, Preco: 10.00, Motorista: "motorista", CarteiraMotorista: driver},
		{EmpresaID: "empresa-b", IDCarona: "carona-20", Indice: 1, Preco: 5.00, Motorista: "motorista", CarteiraMotorista: driver},
	}}
	if err := service.BloquearReserva(ctx, "tx-reserva-1", "passageiro", itinerary); err != nil {
		t.Fatal(err)
	}
	if chain.lastBlock.ValorTotal != 1500 || len(chain.lastBlock.Pernas) != 2 || chain.lastBlock.Pernas[0].Valor != 1000 || chain.lastBlock.Pernas[1].Valor != 500 {
		t.Fatalf("valores do escrow inesperados: %+v", chain.lastBlock)
	}
	if chain.lastBlock.Autorizacao.Carteira != passenger {
		t.Fatal("escrow não foi assinado pela carteira do passageiro")
	}

	// Repetir o mesmo bloqueio não deve consultar novo nonce nem criar outro escrow.
	if err := service.BloquearReserva(ctx, "tx-reserva-1", "passageiro", itinerary); err != nil {
		t.Fatal(err)
	}
	if chain.blockCalls != 1 {
		t.Fatalf("bloqueio repetido executou %d vezes", chain.blockCalls)
	}

	if err := service.ConfirmarTrecho(ctx, "tx-reserva-1", "empresa-a/carona-10/0", "passageiro"); err != nil {
		t.Fatal(err)
	}
	if err := service.ConfirmarTrecho(ctx, "tx-reserva-1", "empresa-a/carona-10/0", "passageiro"); err != nil {
		t.Fatal(err)
	}
	if chain.completeCalls != 1 {
		t.Fatalf("confirmação repetida executou %d vezes", chain.completeCalls)
	}
	escrowAntesDoCancelamento, err := chain.ConsultarEscrow(ctx, "tx-reserva-1")
	if err != nil {
		t.Fatal(err)
	}
	if escrowAntesDoCancelamento.Restante != 1500 || escrowAntesDoCancelamento.Estado != "PARTIALLY_CONFIRMED" {
		t.Fatalf("o primeiro trecho não deve liberar crédito: %+v", escrowAntesDoCancelamento)
	}

	if err := service.ValidarCancelamento(ctx, "tx-reserva-1"); err != nil {
		t.Fatal(err)
	}
	if err := service.CancelarReserva(ctx, "tx-reserva-1", "passageiro"); err != nil {
		t.Fatal(err)
	}
	if err := service.CancelarReserva(ctx, "tx-reserva-1", "passageiro"); err != nil {
		t.Fatal(err)
	}
	if chain.refundCalls != 1 {
		t.Fatalf("reembolso repetido executou %d vezes", chain.refundCalls)
	}
	escrow, err := chain.ConsultarEscrow(ctx, "tx-reserva-1")
	if err != nil {
		t.Fatal(err)
	}
	if escrow.Reembolsado != 1500 || escrow.Restante != 0 || escrow.Estado != "CANCELLED" {
		t.Fatalf("reembolso integral após confirmação parcial incorreto: %+v", escrow)
	}
}

func TestServiceRejectsMissingDriverWallet(t *testing.T) {
	ctx := context.Background()
	chain := newFakeServiceLedger()
	links := &fakeWalletLinks{addresses: map[string]string{}}
	vault, err := NewWalletVault(t.TempDir()+"/wallets.enc", testMasterKey())
	if err != nil {
		t.Fatal(err)
	}
	service, err := NewService(chain, vault, links, ServiceConfig{EmpresaID: "empresa-a"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := service.GarantirCarteira(ctx, "passageiro"); err != nil {
		t.Fatal(err)
	}
	itinerary := dominio.Itinerario{Passos: []dominio.Trecho{{EmpresaID: "empresa-a", IDCarona: "1", Indice: 0, Preco: 5}}}
	if err := service.BloquearReserva(ctx, "tx-sem-motorista", "passageiro", itinerary); err == nil {
		t.Fatal("esperava erro porque a carteira do motorista não foi informada")
	}
}
