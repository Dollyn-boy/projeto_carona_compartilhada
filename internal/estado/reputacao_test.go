package estado

import (
	"testing"

	"vaijunto/internal/dominio"
)

func TestConsultarParticipantesReputacaoTransacaoLocal(t *testing.T) {
	repo := novoRepositorio("empresa-a", "")
	_, itinerario := criarItinerarioTransacao(t, repo, []dominio.Cidade{"A", "B"}, 1)
	if _, err := repo.PrepararTransacao("tx-1", "passageiro", itinerario); err != nil {
		t.Fatal(err)
	}
	if _, err := repo.ConfirmarTransacao("tx-1"); err != nil {
		t.Fatal(err)
	}
	info, err := repo.ConsultarParticipantesReputacao("tx-1")
	if err != nil {
		t.Fatal(err)
	}
	if info.Passageiro != "passageiro" || len(info.Motoristas) != 1 || info.Motoristas[0] != "motorista" || !info.Confirmada {
		t.Fatalf("informação inesperada: %+v", info)
	}
}
