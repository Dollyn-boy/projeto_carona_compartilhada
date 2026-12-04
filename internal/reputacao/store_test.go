package reputacao

import (
	"os"
	"path/filepath"
	"testing"
)

func TestStoreAppendReopenAndVerify(t *testing.T) {
	path := filepath.Join(t.TempDir(), "reputacao.json")
	s, err := Abrir(path)
	if err != nil {
		t.Fatal(err)
	}
	first, err := s.Adicionar(Registro{ID: "req-1", TransacaoID: "tx-1", Autor: "passageiro", Avaliado: "motorista", Tipo: TipoAvaliacao, Nota: 5})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.Adicionar(Registro{ID: "req-1", TransacaoID: "tx-1", Autor: "passageiro", Avaliado: "motorista", Tipo: TipoAvaliacao, Nota: 5}); err != nil {
		t.Fatalf("repetição idempotente falhou: %v", err)
	}
	second, err := s.Adicionar(Registro{ID: "req-2", TransacaoID: "tx-1", Autor: "motorista", Avaliado: "passageiro", Tipo: TipoDenuncia, Comentario: "ocorrência relatada"})
	if err != nil {
		t.Fatal(err)
	}
	if second.HashAnterior != first.Hash {
		t.Fatal("hash anterior não encadeado")
	}
	if err := s.VerificarIntegridade(); err != nil {
		t.Fatal(err)
	}
	reopened, err := Abrir(path)
	if err != nil {
		t.Fatal(err)
	}
	if len(reopened.Consultar("motorista")) != 2 {
		t.Fatal("consulta não retornou os dois registros")
	}
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	b[len(b)/2] ^= 1
	if err := os.WriteFile(path, b, 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := Abrir(path); err == nil {
		t.Fatal("arquivo adulterado deveria ser rejeitado")
	}
}

func TestStoreRejectsSelfRatingAndInvalidScore(t *testing.T) {
	s, err := Abrir(filepath.Join(t.TempDir(), "rep.json"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.Adicionar(Registro{ID: "1", TransacaoID: "tx", Autor: "a", Avaliado: "a", Tipo: TipoAvaliacao, Nota: 5}); err == nil {
		t.Fatal("autoavaliação deveria ser rejeitada")
	}
	if _, err := s.Adicionar(Registro{ID: "2", TransacaoID: "tx", Autor: "a", Avaliado: "b", Tipo: TipoAvaliacao, Nota: 7}); err == nil {
		t.Fatal("nota inválida deveria ser rejeitada")
	}
}
package reputacao

import (
	"os"
	"path/filepath"
	"testing"
)

func TestStoreAppendReopenAndVerify(t *testing.T) {
	path := filepath.Join(t.TempDir(), "reputacao.json")
	s, err := Abrir(path)
	if err != nil {
		t.Fatal(err)
	}
	first, err := s.Adicionar(Registro{ID: "req-1", TransacaoID: "tx-1", Autor: "passageiro", Avaliado: "motorista", Tipo: TipoAvaliacao, Nota: 5})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.Adicionar(Registro{ID: "req-1", TransacaoID: "tx-1", Autor: "passageiro", Avaliado: "motorista", Tipo: TipoAvaliacao, Nota: 5}); err != nil {
		t.Fatalf("repetição idempotente falhou: %v", err)
	}
	second, err := s.Adicionar(Registro{ID: "req-2", TransacaoID: "tx-1", Autor: "motorista", Avaliado: "passageiro", Tipo: TipoDenuncia, Comentario: "ocorrência relatada"})
	if err != nil {
		t.Fatal(err)
	}
	if second.HashAnterior != first.Hash {
		t.Fatal("hash anterior não encadeado")
	}
	if err := s.VerificarIntegridade(); err != nil {
		t.Fatal(err)
	}
	reopened, err := Abrir(path)
	if err != nil {
		t.Fatal(err)
	}
	if len(reopened.Consultar("motorista")) != 2 {
		t.Fatal("consulta não retornou os dois registros")
	}
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	b[len(b)/2] ^= 1
	if err := os.WriteFile(path, b, 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := Abrir(path); err == nil {
		t.Fatal("arquivo adulterado deveria ser rejeitado")
	}
}

func TestStoreRejectsSelfRatingAndInvalidScore(t *testing.T) {
	s, err := Abrir(filepath.Join(t.TempDir(), "rep.json"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.Adicionar(Registro{ID: "1", TransacaoID: "tx", Autor: "a", Avaliado: "a", Tipo: TipoAvaliacao, Nota: 5}); err == nil {
		t.Fatal("autoavaliação deveria ser rejeitada")
	}
	if _, err := s.Adicionar(Registro{ID: "2", TransacaoID: "tx", Autor: "a", Avaliado: "b", Tipo: TipoAvaliacao, Nota: 7}); err == nil {
		t.Fatal("nota inválida deveria ser rejeitada")
	}
}
