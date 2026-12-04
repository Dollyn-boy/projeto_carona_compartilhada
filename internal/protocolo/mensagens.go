package protocolo

import "encoding/json"

type Requisicao struct {
	Tipo         string          `json:"tipo"`
	IDRequisicao string          `json:"id_requisicao"`
	Dados        json.RawMessage `json:"dados"`
}

type Resposta struct {
	Status       string          `json:"status"`
	IDRequisicao string          `json:"id_requisicao"`
	Dados        json.RawMessage `json:"dados,omitempty"`
	Motivo       string          `json:"motivo,omitempty"`
}

type LoginDados struct {
	Usuario string `json:"email"`
	Senha   string `json:"senha"`
}

// LoginResposta e o Dados devolvido por um login bem-sucedido — o Role
// deixa o cliente saber qual menu mostrar sem precisar perguntar de
// novo a cada login.
type LoginResposta struct {
	Mensagem string `json:"mensagem"`
	Role     string `json:"role"`
}

type CadastroDados struct {
	Usuario string `json:"email"`
	Role    string `json:"role"`
	Senha   string `json:"senha"`
}

type PublicarCaronaDados struct {
	Rota       []string `json:"rota"`
	Capacidade int      `json:"capacidade"`
	Preco      float64  `json:"preco"`
	Data       string   `json:"data"`
}

// Struct vazio, pois o servidor já sabe quem é o motorista pela sessão.
// Se o cliente não mandar campo "dados" no JSON, você pode até pular o Unmarshal.
type ConsultarCaronasDados struct{}

type CancelarCaronaDados struct {
	IDCarona int `json:"id_carona"`
}

type BuscarItinerariosDados struct {
	Origem         string `json:"origem"`
	Destino        string `json:"destino"`
	Data           string `json:"data"`
	NumPassageiros int    `json:"num_passageiros"`
}

type ConfirmarReservaDados struct {
	Trechos []TrechoDados `json:"trechos"`
}

// Struct vazio, pois o servidor já sabe quem é o passageiro pela sessão.
type ConsultarReservasDados struct{}

type CancelarReservaDados struct {
	IDReserva   int    `json:"id_reserva"`
	EmpresaID   string `json:"empresa_id,omitempty"`
	TransacaoID string `json:"transacao_id,omitempty"`
}

type ConfirmarTrechoDados struct {
	TransacaoID string `json:"transacao_id"`
	IDTrecho    string `json:"id_trecho"`
}

type ConsultarSaldoDados struct{}

type TrechoDados struct {
	EmpresaID         string  `json:"empresa_id"`
	IDCarona          string  `json:"id_carona"`
	Indice            int     `json:"indice"`
	Origem            string  `json:"origem"`
	Destino           string  `json:"destino"`
	Preco             float64 `json:"preco,omitempty"`
	Motorista         string  `json:"motorista,omitempty"`
	CarteiraMotorista string  `json:"carteira_motorista,omitempty"`
}

type ItinerarioDados struct {
	Trechos    []TrechoDados `json:"trechos"`
	PrecoTotal float64       `json:"preco_total"`
}

type BuscarItinerariosResposta struct {
	Itinerarios           []ItinerarioDados `json:"itinerarios"`
	BuscaCompleta         bool              `json:"busca_completa"`
	EmpresasIndisponiveis []string          `json:"empresas_indisponiveis,omitempty"`
}

type CaronaResposta struct {
	ID         int      `json:"id"`
	Motorista  string   `json:"motorista"` // Mantido para o cliente saber de quem é a carona
	Rota       []string `json:"rota"`
	Capacidade int      `json:"capacidade"`
	Preco      float64  `json:"preco"`
	Data       string   `json:"data"`
}

type ConsultarCaronasResposta struct {
	Caronas []CaronaComOcupacaoResposta `json:"caronas"`
}

// CaronaComOcupacaoResposta estende CaronaResposta com a ocupacao por
// trecho — item 8 do barema ("acompanhar os passageiros confirmados por
// trecho"). PassageirosPorTrecho[i] e a lista de nomes confirmados no
// trecho de indice i da rota.
type CaronaComOcupacaoResposta struct {
	CaronaResposta
	PassageirosPorTrecho [][]string `json:"passageiros_por_trecho"`
}

type ReservaResposta struct {
	ID          int           `json:"id"`
	Passageiro  string        `json:"passageiro"`
	EmpresaID   string        `json:"empresa_id,omitempty"`
	TransacaoID string        `json:"transacao_id,omitempty"`
	Trechos     []TrechoDados `json:"trechos"`
}

type ConsultarReservasResposta struct {
	Reservas []ReservaResposta `json:"reservas"`
}

type RegistrarReputacaoDados struct {
	TransacaoID string `json:"transacao_id"`
	Avaliado    string `json:"avaliado"`
	Tipo        string `json:"tipo"`
	Nota        int    `json:"nota,omitempty"`
	Comentario  string `json:"comentario,omitempty"`
}

type ConsultarReputacaoDados struct {
	Usuario string `json:"usuario,omitempty"`
}
