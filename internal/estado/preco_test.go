package estado

import (
	"fmt"
	"testing"
	"time"

	"vaijunto/internal/dominio"
)

func TestBuscarItinerarioSomaPrecoDosTrechosDaCarona(t *testing.T) {
	repo := NovoRepositorio()
	data := time.Now().Add(48 * time.Hour)
	carona, err := repo.PublicarCarona(
		"motorista-a",
		[]dominio.Cidade{"A", "B", "C", "D"},
		3,
		100,
		data,
	)
	if err != nil {
		t.Fatal(err)
	}

	itinerarios, err := repo.BuscarItinerarios("A", "D")
	if err != nil {
		t.Fatal(err)
	}
	if len(itinerarios) != 1 {
		t.Fatalf("esperava 1 itinerário, recebeu %d", len(itinerarios))
	}

	esperados := []float64{33.33, 33.33, 33.34}
	for i, trecho := range itinerarios[0].Passos {
		if trecho.IDCarona != fmt.Sprint(carona.Id) {
			t.Fatalf("trecho %d pertence à carona inesperada: %q", i, trecho.IDCarona)
		}
		if trecho.Preco != esperados[i] {
			t.Errorf("trecho %d: esperava R$ %.2f, recebeu R$ %.2f", i, esperados[i], trecho.Preco)
		}
	}
	if total := dominio.PrecoTotalItinerario(itinerarios[0]); total != 100 {
		t.Fatalf("esperava total de R$ 100,00, recebeu R$ %.2f", total)
	}

	// Um itinerário que usa somente os dois últimos trechos paga somente
	// a parcela correspondente a esses trechos, não o preço integral da carona.
	parcial, err := repo.BuscarItinerarios("B", "D")
	if err != nil {
		t.Fatal(err)
	}
	if len(parcial) != 1 || dominio.PrecoTotalItinerario(parcial[0]) != 66.67 {
		t.Fatalf("esperava itinerário parcial de R$ 66,67, recebeu %+v", parcial)
	}
}

func TestConfirmarReservaUsaPrecoOficialDoTrecho(t *testing.T) {
	repo := NovoRepositorio()
	data := time.Now().Add(48 * time.Hour)
	carona, err := repo.PublicarCarona(
		"motorista-a",
		[]dominio.Cidade{"A", "B", "C"},
		2,
		50,
		data,
	)
	if err != nil {
		t.Fatal(err)
	}

	passos := dominio.TrechosDaRota("local", fmt.Sprint(carona.Id), carona.Rota)
	for i := range passos {
		passos[i].Preco = 9999 // tentativa de adulterar o preço pelo cliente
	}

	reserva, err := repo.ConfirmarReserva("passageiro-a", dominio.Itinerario{Passos: passos})
	if err != nil {
		t.Fatal(err)
	}
	esperados := []float64{25, 25}
	for i, item := range reserva.Itens {
		if item.Trecho.Preco != esperados[i] {
			t.Errorf("trecho %d: esperava preço oficial %.2f, recebeu %.2f", i, esperados[i], item.Trecho.Preco)
		}
	}
}

func TestPublicarCaronaNormalizaPrecoParaDuasCasas(t *testing.T) {
	repo := NovoRepositorio()
	carona, err := repo.PublicarCarona(
		"motorista-a",
		[]dominio.Cidade{"A", "B"},
		1,
		12.345,
		time.Now().Add(48*time.Hour),
	)
	if err != nil {
		t.Fatal(err)
	}
	if carona.Preco != 12.35 {
		t.Fatalf("esperava preço normalizado de R$ 12,35, recebeu R$ %.2f", carona.Preco)
	}
}
