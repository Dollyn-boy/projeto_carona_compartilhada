package estado

import (
	"fmt"
	"strings"

	"vaijunto/internal/dominio"
)

// ParticipantesReputacao contém somente as identidades necessárias para
// atribuir uma ocorrência a participantes de uma reserva já confirmada.
type ParticipantesReputacao struct {
	Passageiro string
	Motoristas []string
	Confirmada bool
	Cancelada  bool
}

// ConsultarParticipantesReputacao busca a transação local ou coordenada sem
// exigir que a reserva continue ativa. O registro permanece consultável mesmo
// após um cancelamento, permitindo registrar um cancelamento tardio.
func (r *Repositorio) ConsultarParticipantesReputacao(id string) (ParticipantesReputacao, error) {
	id = strings.TrimSpace(id)
	if id == "" {
		return ParticipantesReputacao{}, fmt.Errorf("ID da transação é obrigatório")
	}
	r.mu.RLock()
	defer r.mu.RUnlock()

	if tx, ok := r.transacoesCoordenadas[id]; ok {
		if tx.Decisao != DecisaoConfirmar || tx.Estado != CoordenacaoConcluida {
			return ParticipantesReputacao{}, fmt.Errorf("transação %s não foi confirmada por todas as empresas", id)
		}
		return participantesDaViagem(tx.Passageiro, tx.Itinerario, tx.Cancelada), nil
	}
	if tx, ok := r.transacoes[id]; ok {
		if tx.Estado != EstadoConfirmada {
			return ParticipantesReputacao{}, fmt.Errorf("transação %s não está confirmada", id)
		}
		return participantesDaViagem(tx.Passageiro, tx.Itinerario, false), nil
	}
	return ParticipantesReputacao{}, fmt.Errorf("transação %s não encontrada neste servidor", id)
}

func participantesDaViagem(passageiro string, itinerario dominio.Itinerario, cancelada bool) ParticipantesReputacao {
	vistos := make(map[string]bool)
	motoristas := make([]string, 0)
	for _, trecho := range itinerario.Passos {
		motorista := strings.TrimSpace(trecho.Motorista)
		if motorista != "" && !vistos[motorista] {
			vistos[motorista] = true
			motoristas = append(motoristas, motorista)
		}
	}
	return ParticipantesReputacao{Passageiro: passageiro, Motoristas: motoristas, Confirmada: passageiro != "" && len(itinerario.Passos) > 0, Cancelada: cancelada}
}
