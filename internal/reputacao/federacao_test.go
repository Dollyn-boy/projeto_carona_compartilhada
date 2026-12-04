package reputacao

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

func servidorReputacao(t *testing.T, local string, peers []string, store *Store) *httptest.Server {
	t.Helper()
	permitidos := map[string]bool{}
	for _, peer := range peers {
		permitidos[peer] = true
	}
	mux := http.NewServeMux()
	mux.HandleFunc("POST /v1/reputacao", func(w http.ResponseWriter, r *http.Request) {
		if !permitidos[r.Header.Get("X-VaiJunto-Empresa")] {
			http.Error(w, "forbidden", 403)
			return
		}
		var registro Registro
		if err := json.NewDecoder(r.Body).Decode(&registro); err != nil {
			http.Error(w, "bad request", 400)
			return
		}
		if _, err := store.Adicionar(registro); err != nil {
			http.Error(w, err.Error(), 409)
			return
		}
		w.WriteHeader(200)
	})
	mux.HandleFunc("GET /v1/reputacao", func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{"registros": store.Consultar("")})
	})
	_ = local
	return httptest.NewServer(mux)
}

func TestFederadoReplicaEntreServidoresSemBancoCentral(t *testing.T) {
	storeA, _ := Abrir(t.TempDir() + "/a.json")
	storeB, _ := Abrir(t.TempDir() + "/b.json")
	serverB := servidorReputacao(t, "empresa-b", []string{"empresa-a"}, storeB)
	defer serverB.Close()
	federadoA, err := NovoFederado("empresa-a", storeA, []Peer{{EmpresaID: "empresa-b", URL: serverB.URL}})
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	_, avisos, err := federadoA.Adicionar(ctx, Registro{ID: "req-1", TransacaoID: "tx-1", Autor: "passageiro", Avaliado: "motorista", Tipo: TipoAvaliacao, Nota: 5})
	if err != nil {
		t.Fatal(err)
	}
	if len(avisos) > 0 {
		t.Fatalf("replicação inesperadamente falhou: %v", avisos)
	}
	if got := storeB.Consultar("motorista"); len(got) != 1 {
		t.Fatalf("empresa B recebeu %d registros", len(got))
	}
	if err := storeB.VerificarIntegridade(); err != nil {
		t.Fatal(err)
	}
}
