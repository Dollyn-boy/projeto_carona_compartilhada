package consorcio_test

import (
	"context"
	"errors"
	"net/http/httptest"
	"strconv"
	"testing"
	"time"

	"vaijunto/internal/api"
	"vaijunto/internal/consorcio"
	"vaijunto/internal/dominio"
	"vaijunto/internal/estado"
)

type fakeFinancialService struct {
	blocked   int
	completed []string
	refunded  int
	itinerary dominio.Itinerario
	cancelErr error
	refundErr error
}

func (f *fakeFinancialService) BloquearReserva(_ context.Context, _ string, _ string, it dominio.Itinerario) error {
	f.blocked++
	f.itinerary = it
	return nil
}
func (f *fakeFinancialService) ConfirmarTrecho(_ context.Context, _, legID, _ string) error {
	f.completed = append(f.completed, legID)
	return nil
}
func (f *fakeFinancialService) ValidarCancelamento(context.Context, string) error {
	return f.cancelErr
}
func (f *fakeFinancialService) CancelarReserva(context.Context, string, string) error {
	f.refunded++
	return f.refundErr
}

func TestReservaDistribuidaIntegraBloqueioPagamentoEReembolso(t *testing.T) {
	ctx := context.Background()
	repoA, err := estado.NovoRepositorioDeEmpresa("empresa-a")
	if err != nil {
		t.Fatal(err)
	}
	repoB, err := estado.NovoRepositorioDeEmpresa("empresa-b")
	if err != nil {
		t.Fatal(err)
	}
	for _, setup := range []struct {
		repo *estado.Repositorio
		user string
		addr string
	}{{repoA, "ana", "vjc_passageira"}, {repoA, "motorista-a", "vjc_motorista_a"}, {repoB, "motorista-b", "vjc_motorista_b"}} {
		if err := setup.repo.CadastrarUsuario(setup.user, "senha", "p"); err != nil {
			t.Fatal(err)
		}
		if err := setup.repo.AssociarCarteiraUsuario(setup.user, setup.addr); err != nil {
			t.Fatal(err)
		}
	}
	caronaA, err := repoA.PublicarCarona("motorista-a", []dominio.Cidade{"Feira", "Alagoinhas"}, 2, 20, time.Now().Add(48*time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	caronaB, err := repoB.PublicarCarona("motorista-b", []dominio.Cidade{"Alagoinhas", "Salvador"}, 2, 30, time.Now().Add(48*time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	trechoA := dominio.TrechosDaRota("empresa-a", fmtID(caronaA.Id), caronaA.Rota)[0]
	trechoB := dominio.TrechosDaRota("empresa-b", fmtID(caronaB.Id), caronaB.Rota)[0]

	serverB := httptest.NewServer(api.NovoServidorComPeers("empresa-b", repoB, []consorcio.Peer{{EmpresaID: "empresa-a", URL: "http://empresa-a"}}).Handler())
	defer serverB.Close()
	finance := &fakeFinancialService{}
	coordinator := consorcio.NovoCoordenador(repoA, []consorcio.Peer{{EmpresaID: "empresa-b", URL: serverB.URL}})
	coordinator.Financeiro = finance

	itinerary := dominio.Itinerario{Passos: []dominio.Trecho{trechoA, trechoB}}
	result, err := coordinator.Reservar(ctx, "ana", itinerary)
	if err != nil {
		t.Fatal(err)
	}
	if result.Estado != "CONFIRMADA" {
		t.Fatalf("reserva distribuída não foi confirmada: %+v", result)
	}
	if finance.blocked != 1 {
		t.Fatalf("escrow deveria ser bloqueado uma vez, chamadas=%d", finance.blocked)
	}
	if len(finance.itinerary.Passos) != 2 || finance.itinerary.Passos[0].CarteiraMotorista != "vjc_motorista_a" || finance.itinerary.Passos[1].CarteiraMotorista != "vjc_motorista_b" {
		t.Fatalf("dados financeiros não foram obtidos das empresas participantes: %+v", finance.itinerary)
	}
	if finance.itinerary.Passos[0].Preco != 20 || finance.itinerary.Passos[1].Preco != 30 {
		t.Fatalf("preços autoritativos divergentes: %+v", finance.itinerary.Passos)
	}

	if err := coordinator.ConfirmarTrecho(ctx, result.TransacaoID, "empresa-a/"+fmtID(caronaA.Id)+"/0", "intruso"); err == nil {
		t.Fatal("usuário que não é o passageiro não deveria confirmar trecho")
	}
	legID := "empresa-a/" + fmtID(caronaA.Id) + "/0"
	if err := coordinator.ConfirmarTrecho(ctx, result.TransacaoID, legID, "ana"); err != nil {
		t.Fatal(err)
	}
	if len(finance.completed) != 1 || finance.completed[0] != legID {
		t.Fatalf("confirmação financeira não foi direcionada à perna correta: %v", finance.completed)
	}

	finance.cancelErr = errors.New("escrow liquidado; cancelamento negado")
	if err := coordinator.CancelarReserva(ctx, result.TransacaoID, "ana"); err == nil {
		t.Fatal("cancelamento deveria ser negado quando a validação financeira falha")
	}
	reservasA, _ := repoA.ConsultarReservas("ana")
	reservasB, _ := repoB.ConsultarReservas("ana")
	if len(reservasA) != 1 || len(reservasB) != 1 {
		t.Fatal("assentos foram removidos antes de validar o cancelamento financeiro")
	}

	finance.cancelErr = nil
	finance.refundErr = errors.New("Fabric temporariamente indisponível")
	if err := coordinator.CancelarReserva(ctx, result.TransacaoID, "ana"); err == nil {
		t.Fatal("falha no reembolso deveria deixar o cancelamento pendente")
	}
	persisted, err := repoA.ConsultarTransacaoCoordenada(result.TransacaoID)
	if err != nil {
		t.Fatal(err)
	}
	if !persisted.CancelamentoIniciado || persisted.Cancelada {
		t.Fatalf("intenção de cancelamento não ficou persistida: %+v", persisted)
	}
	if len(repoA.ListarTransacoesCoordenadasPendentes()) == 0 {
		t.Fatal("cancelamento pendente não foi incluído na fila de recuperação")
	}

	finance.refundErr = nil
	if err := coordinator.RecuperarPendentes(ctx); err != nil {
		t.Fatal(err)
	}
	if err := coordinator.CancelarReserva(ctx, result.TransacaoID, "ana"); err != nil {
		t.Fatalf("repetição do cancelamento deveria ser idempotente: %v", err)
	}
	if finance.refunded != 2 {
		t.Fatalf("esperava primeira tentativa e um retry do reembolso, chamadas=%d", finance.refunded)
	}
	reservasA, _ = repoA.ConsultarReservas("ana")
	reservasB, _ = repoB.ConsultarReservas("ana")
	if len(reservasA) != 0 || len(reservasB) != 0 {
		t.Fatalf("cancelamento não removeu todas as reservas: A=%d B=%d", len(reservasA), len(reservasB))
	}
	finished, err := repoA.ConsultarTransacaoCoordenada(result.TransacaoID)
	if err != nil || !finished.Cancelada {
		t.Fatalf("recuperação não marcou a reserva como cancelada: %+v err=%v", finished, err)
	}
}

func fmtID(value int) string {
	return strconv.Itoa(value)
}
