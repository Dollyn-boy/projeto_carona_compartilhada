// Package reputacao mantém registros reputacionais fora do Hyperledger Fabric.
// Cada empresa possui seu próprio arquivo; não existe banco central compartilhado.
package reputacao

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

const (
	TipoAvaliacao          = "AVALIACAO"
	TipoAusenciaEmbarque   = "AUSENCIA_EMBARQUE"
	TipoCancelamentoTardio = "CANCELAMENTO_TARDIO"
	TipoDenuncia           = "DENUNCIA"
)

var ErrIDConflitante = errors.New("identificador de reputação reutilizado com outros dados")

// Registro é um evento de reputação armazenado fora da blockchain.
type Registro struct {
	ID           string    `json:"id"`
	TransacaoID  string    `json:"transacao_id"`
	Autor        string    `json:"autor"`
	Avaliado     string    `json:"avaliado"`
	Tipo         string    `json:"tipo"`
	Nota         int       `json:"nota,omitempty"`
	Comentario   string    `json:"comentario,omitempty"`
	CriadoEm     time.Time `json:"criado_em"`
	HashAnterior string    `json:"hash_anterior,omitempty"`
	Hash         string    `json:"hash"`
}

type arquivo struct {
	Versao    int        `json:"versao"`
	Registros []Registro `json:"registros"`
}

type Store struct {
	mu        sync.RWMutex
	caminho   string
	registros []Registro
	porID     map[string]Registro
}

func Abrir(caminho string) (*Store, error) {
	caminho = strings.TrimSpace(caminho)
	if caminho == "" {
		return nil, errors.New("caminho do arquivo de reputação obrigatório")
	}
	s := &Store{caminho: caminho, porID: make(map[string]Registro)}
	b, err := os.ReadFile(caminho)
	if errors.Is(err, os.ErrNotExist) {
		return s, nil
	}
	if err != nil {
		return nil, fmt.Errorf("ler reputação: %w", err)
	}
	var conteudo arquivo
	if err := json.Unmarshal(b, &conteudo); err != nil {
		return nil, fmt.Errorf("arquivo de reputação inválido: %w", err)
	}
	if conteudo.Versao != 1 {
		return nil, fmt.Errorf("versão de reputação não suportada: %d", conteudo.Versao)
	}
	previous := ""
	for i, r := range conteudo.Registros {
		if r.HashAnterior != previous || r.Hash == "" || calcularHash(r) != r.Hash {
			return nil, fmt.Errorf("cadeia local de reputação inconsistente no registro %d (%s)", i, r.ID)
		}
		if _, exists := s.porID[r.ID]; exists {
			return nil, fmt.Errorf("ID de reputação duplicado no arquivo: %s", r.ID)
		}
		s.registros = append(s.registros, r)
		s.porID[r.ID] = r
		previous = r.Hash
	}
	return s, nil
}

func (s *Store) Adicionar(r Registro) (Registro, error) {
	if s == nil {
		return Registro{}, errors.New("repositório de reputação não inicializado")
	}
	r.ID = strings.TrimSpace(r.ID)
	r.TransacaoID = strings.TrimSpace(r.TransacaoID)
	r.Autor = strings.TrimSpace(r.Autor)
	r.Avaliado = strings.TrimSpace(r.Avaliado)
	r.Tipo = strings.ToUpper(strings.TrimSpace(r.Tipo))
	r.Comentario = strings.TrimSpace(r.Comentario)
	if r.ID == "" || r.TransacaoID == "" || r.Autor == "" || r.Avaliado == "" {
		return Registro{}, errors.New("ID, transação, autor e usuário avaliado são obrigatórios")
	}
	if r.Autor == r.Avaliado {
		return Registro{}, errors.New("um usuário não pode registrar reputação sobre si mesmo")
	}
	if len([]rune(r.Comentario)) > 500 {
		return Registro{}, errors.New("comentário deve ter no máximo 500 caracteres")
	}
	switch r.Tipo {
	case TipoAvaliacao:
		if r.Nota < 1 || r.Nota > 5 {
			return Registro{}, errors.New("avaliação exige nota entre 1 e 5")
		}
	case TipoAusenciaEmbarque, TipoCancelamentoTardio, TipoDenuncia:
		if r.Nota != 0 {
			return Registro{}, errors.New("ocorrências não recebem nota; use nota zero")
		}
	default:
		return Registro{}, fmt.Errorf("tipo de reputação desconhecido: %s", r.Tipo)
	}

	s.mu.Lock()
	defer s.mu.Unlock()
	if old, exists := s.porID[r.ID]; exists {
		if mesmoConteudo(old, r) {
			return old, nil
		}
		return Registro{}, fmt.Errorf("%w: %s", ErrIDConflitante, r.ID)
	}
	if r.CriadoEm.IsZero() {
		r.CriadoEm = time.Now().UTC()
	} else {
		r.CriadoEm = r.CriadoEm.UTC()
	}
	if len(s.registros) > 0 {
		r.HashAnterior = s.registros[len(s.registros)-1].Hash
	}
	r.Hash = calcularHash(r)
	proximos := append(append([]Registro(nil), s.registros...), r)
	if err := s.persistir(proximos); err != nil {
		return Registro{}, err
	}
	s.registros = proximos
	s.porID[r.ID] = r
	return r, nil
}

func (s *Store) Consultar(usuario string) []Registro {
	if s == nil {
		return nil
	}
	usuario = strings.TrimSpace(usuario)
	s.mu.RLock()
	defer s.mu.RUnlock()
	resultado := make([]Registro, 0)
	for _, r := range s.registros {
		if usuario == "" || r.Avaliado == usuario || r.Autor == usuario {
			resultado = append(resultado, r)
		}
	}
	return resultado
}

func (s *Store) VerificarIntegridade() error {
	if s == nil {
		return errors.New("repositório de reputação não inicializado")
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	previous := ""
	for i, r := range s.registros {
		if r.HashAnterior != previous || calcularHash(r) != r.Hash {
			return fmt.Errorf("cadeia local de reputação inconsistente no registro %d (%s)", i, r.ID)
		}
		previous = r.Hash
	}
	return nil
}

func (s *Store) persistir(registros []Registro) error {
	conteudo, err := json.MarshalIndent(arquivo{Versao: 1, Registros: registros}, "", "  ")
	if err != nil {
		return err
	}
	dir := filepath.Dir(s.caminho)
	if err := os.MkdirAll(dir, 0750); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(dir, ".reputacao-*.tmp")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	defer os.Remove(tmpName)
	if err := tmp.Chmod(0600); err != nil {
		_ = tmp.Close()
		return err
	}
	if _, err := tmp.Write(conteudo); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Sync(); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if err := os.Rename(tmpName, s.caminho); err != nil {
		return err
	}
	if d, err := os.Open(dir); err == nil {
		_ = d.Sync()
		_ = d.Close()
	}
	return nil
}

func calcularHash(r Registro) string {
	r.Hash = ""
	b, _ := json.Marshal(r)
	payload := append([]byte(r.HashAnterior), b...)
	h := sha256.Sum256(payload)
	return hex.EncodeToString(h[:])
}

func mesmoConteudo(a, b Registro) bool {
	return a.ID == b.ID && a.TransacaoID == b.TransacaoID && a.Autor == b.Autor &&
		a.Avaliado == b.Avaliado && a.Tipo == b.Tipo && a.Nota == b.Nota && a.Comentario == b.Comentario
}
