package dominio

import (
	"math"
	"testing"
)

func TestNormalizarPrecoArredondaParaCentavos(t *testing.T) {
	preco, ok := NormalizarPreco(12.345)
	if !ok {
		t.Fatal("preço finito e não negativo deveria ser aceito")
	}
	if preco != 12.35 {
		t.Fatalf("esperava 12.35, recebeu %.2f", preco)
	}
}

func TestNormalizarPrecoRejeitaValoresInvalidos(t *testing.T) {
	casos := []float64{-1, math.NaN(), math.Inf(1), math.Inf(-1), float64(1 << 53)}
	for _, valor := range casos {
		if _, ok := NormalizarPreco(valor); ok {
			t.Errorf("o preço %v deveria ser rejeitado", valor)
		}
	}
}

func TestPrecosPorTrechoDividePrecoTotalEDistribuiResto(t *testing.T) {
	precos := PrecosPorTrecho(100, 3)
	esperados := []float64{33.33, 33.33, 33.34}
	if len(precos) != len(esperados) {
		t.Fatalf("esperava %d preços, recebeu %d", len(esperados), len(precos))
	}
	for i := range esperados {
		if precos[i] != esperados[i] {
			t.Errorf("trecho %d: esperava %.2f, recebeu %.2f", i, esperados[i], precos[i])
		}
	}

	var soma float64
	for _, preco := range precos {
		soma += preco
	}
	if soma != 100 {
		t.Fatalf("a soma dos trechos deveria preservar R$ 100,00, recebeu %.2f", soma)
	}
}

func TestTrechosDaRotaComPrecosDistribuiPrecoDaCaronaInteira(t *testing.T) {
	trechos := TrechosDaRotaComPrecos(
		"empresa-a",
		"carona-7",
		[]Cidade{"Feira", "Santo Amaro", "Salvador", "Lauro de Freitas"},
		90,
	)

	esperados := []float64{30, 30, 30}
	if len(trechos) != len(esperados) {
		t.Fatalf("esperava 3 trechos, recebeu %d", len(trechos))
	}
	for i, esperado := range esperados {
		if trechos[i].Preco != esperado {
			t.Errorf("preço do trecho %d: esperava %.2f, recebeu %.2f", i, esperado, trechos[i].Preco)
		}
	}
}

func TestPrecoTotalItinerarioSomaSomenteTrechosUtilizados(t *testing.T) {
	itinerario := Itinerario{Passos: []Trecho{
		{Origem: "Feira", Destino: "Santo Amaro", Preco: 33.33},
		{Origem: "Santo Amaro", Destino: "Salvador", Preco: 33.33},
	}}
	if total := PrecoTotalItinerario(itinerario); total != 66.66 {
		t.Fatalf("esperava total de R$ 66,66, recebeu R$ %.2f", total)
	}
}
