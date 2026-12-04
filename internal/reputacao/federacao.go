package reputacao

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"time"
)

type Peer struct {
	EmpresaID string
	URL       string
}

type Federado struct {
	LocalID string
	Store   *Store
	Peers   []Peer
	HTTP    *http.Client
}

func NovoFederado(localID string, store *Store, peers []Peer) (*Federado, error) {
	localID = strings.TrimSpace(localID)
	if localID == "" || store == nil {
		return nil, fmt.Errorf("empresa local e repositório de reputação são obrigatórios")
	}
	return &Federado{LocalID: localID, Store: store, Peers: append([]Peer(nil), peers...), HTTP: &http.Client{Timeout: 5 * time.Second}}, nil
}

// Adicionar persiste primeiro no nó de origem. Depois tenta replicar para as
// empresas parceiras; indisponibilidade remota não apaga nem perde o registro local.
func (f *Federado) Adicionar(ctx context.Context, registro Registro) (Registro, []string, error) {
	if f == nil || f.Store == nil {
		return Registro{}, nil, fmt.Errorf("serviço federado de reputação indisponível")
	}
	if !strings.HasPrefix(registro.ID, f.LocalID+":") {
		registro.ID = f.LocalID + ":" + registro.ID
	}
	local, err := f.Store.Adicionar(registro)
	if err != nil {
		return Registro{}, nil, err
	}
	avisos := f.Sincronizar(ctx)
	return local, avisos, nil
}

// Consultar sincroniza antes de responder. Cada servidor mantém seu próprio
// arquivo; a cópia de registros entre empresas acontece diretamente peer a peer.
func (f *Federado) Consultar(ctx context.Context, usuario string) ([]Registro, []string) {
	avisos := f.Sincronizar(ctx)
	return f.Store.Consultar(usuario), avisos
}

// Sincronizar envia os registros locais a todos os parceiros e importa os
// registros que eles possuem. IDs estáveis tornam a troca idempotente.
func (f *Federado) Sincronizar(ctx context.Context) []string {
	if f == nil || f.Store == nil {
		return []string{"serviço federado não inicializado"}
	}
	if f.HTTP == nil {
		f.HTTP = &http.Client{Timeout: 5 * time.Second}
	}
	var avisos []string
	for _, peer := range f.Peers {
		base := strings.TrimRight(strings.TrimSpace(peer.URL), "/")
		if base == "" || peer.EmpresaID == "" {
			continue
		}
		if err := f.enviarParaPeer(ctx, peer.EmpresaID, base); err != nil {
			avisos = append(avisos, fmt.Sprintf("%s: envio: %v", peer.EmpresaID, err))
			continue
		}
		if err := f.importarDoPeer(ctx, base); err != nil {
			avisos = append(avisos, fmt.Sprintf("%s: consulta: %v", peer.EmpresaID, err))
		}
	}
	return avisos
}

func (f *Federado) Receber(origem string, registro Registro) error {
	origem = strings.TrimSpace(origem)
	permitida := false
	for _, peer := range f.Peers {
		if peer.EmpresaID == origem {
			permitida = true
			break
		}
	}
	if !permitida {
		return fmt.Errorf("empresa de origem %q não autorizada para replicação", origem)
	}
	if !strings.HasPrefix(registro.ID, origem+":") {
		return fmt.Errorf("ID de reputação não corresponde à empresa de origem")
	}
	_, err := f.Store.Adicionar(registro)
	return err
}

func (f *Federado) enviarParaPeer(ctx context.Context, empresaID, base string) error {
	registros := f.Store.Consultar("")
	for _, registro := range registros {
		body, err := json.Marshal(registro)
		if err != nil {
			return err
		}
		request, err := http.NewRequestWithContext(ctx, http.MethodPost, base+"/v1/reputacao", bytes.NewReader(body))
		if err != nil {
			return err
		}
		request.Header.Set("Content-Type", "application/json")
		request.Header.Set("X-VaiJunto-Empresa", f.LocalID)
		response, err := f.HTTP.Do(request)
		if err != nil {
			return err
		}
		_ = response.Body.Close()
		if response.StatusCode < 200 || response.StatusCode >= 300 {
			return fmt.Errorf("HTTP %d ao replicar para %s", response.StatusCode, empresaID)
		}
	}
	return nil
}

func (f *Federado) importarDoPeer(ctx context.Context, base string) error {
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, base+"/v1/reputacao", nil)
	if err != nil {
		return err
	}
	response, err := f.HTTP.Do(request)
	if err != nil {
		return err
	}
	defer response.Body.Close()
	if response.StatusCode < 200 || response.StatusCode >= 300 {
		return fmt.Errorf("HTTP %d ao consultar reputação remota", response.StatusCode)
	}
	var payload struct {
		Registros []Registro `json:"registros"`
	}
	if err := json.NewDecoder(response.Body).Decode(&payload); err != nil {
		return err
	}
	for _, registro := range payload.Registros {
		if _, err := f.Store.Adicionar(registro); err != nil {
			return err
		}
	}
	return nil
}

// URLReputacao permite compor uma consulta local/externa sem concatenar valores
// fornecidos pelo usuário diretamente na URL.
func URLReputacao(base, usuario string) string {
	u, _ := url.Parse(strings.TrimRight(base, "/") + "/v1/reputacao")
	q := u.Query()
	if strings.TrimSpace(usuario) != "" {
		q.Set("usuario", usuario)
	}
	u.RawQuery = q.Encode()
	return u.String()
}
