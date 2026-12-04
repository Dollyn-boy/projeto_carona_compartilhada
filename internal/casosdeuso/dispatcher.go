package casosdeuso

import (
	"context"
	"encoding/json"
	"strings"
	"time"

	"vaijunto/internal/consorcio"
	"vaijunto/internal/dominio"
	"vaijunto/internal/estado"
	ledgerdomain "vaijunto/internal/ledger"
	"vaijunto/internal/protocolo"
	"vaijunto/internal/reputacao"
)

// Despachar decide o que fazer com uma requisição já parseada,
// com base em req.Tipo, e devolve a resposta correspondente.
//
// Mantém compatibilidade com chamadas que ainda não utilizam
// o serviço de busca distribuída.
func Despachar(
	repo *estado.Repositorio,
	sessao *Sessao,
	req protocolo.Requisicao,
) protocolo.Resposta {
	return despachar(repo, sessao, req, nil, nil, nil)
}

// DespacharComBusca encaminha as requisições para o dispatcher,
// disponibilizando o serviço de busca distribuída.
func DespacharComBusca(
	repo *estado.Repositorio,
	sessao *Sessao,
	req protocolo.Requisicao,
	busca *consorcio.BuscaDistribuida,
) protocolo.Resposta {
	return despachar(repo, sessao, req, busca, nil, nil)
}

// DespacharComServicos habilita o ledger financeiro sem acoplar o protocolo
// TCP ao SDK do Hyperledger Fabric.
func DespacharComServicos(
	repo *estado.Repositorio,
	sessao *Sessao,
	req protocolo.Requisicao,
	busca *consorcio.BuscaDistribuida,
	financeiro *ledgerdomain.Service,
) protocolo.Resposta {
	return despachar(repo, sessao, req, busca, financeiro, nil)
}

// DespacharComReputacao habilita o armazenamento reputacional local, separado do ledger.
func DespacharComReputacao(
	repo *estado.Repositorio,
	sessao *Sessao,
	req protocolo.Requisicao,
	busca *consorcio.BuscaDistribuida,
	financeiro *ledgerdomain.Service,
	registros *reputacao.Federado,
) protocolo.Resposta {
	return despachar(repo, sessao, req, busca, financeiro, registros)
}

// despachar centraliza o roteamento das operações.
// O parâmetro busca pode ser nil quando a busca distribuída
// ainda não estiver configurada.
func despachar(
	repo *estado.Repositorio,
	sessao *Sessao,
	req protocolo.Requisicao,
	busca *consorcio.BuscaDistribuida,
	financeiro *ledgerdomain.Service,
	registros *reputacao.Federado,
) protocolo.Resposta {
	limiteInatividade := 30 * time.Minute

	if sessao.Autenticado {
		// Se o usuário está autenticado, verifica se a sessão
		// expirou por inatividade.
		if time.Since(sessao.UltimaAtividade) > limiteInatividade {
			// Desloga o usuário forçadamente.
			sessao.Autenticado = false
			sessao.Usuario = ""
			sessao.Role = ""

			return erro(
				req,
				"Sessão expirada por inatividade. Faça login novamente.",
			)
		}

		// Atualiza o relógio a cada requisição recebida.
		sessao.UltimaAtividade = time.Now()
	}

	// 1. Rotas públicas.
	switch req.Tipo {
	case "ping":
		return tratarPing(req)

	case "cadastro":
		return tratarCadastro(repo, sessao, req, financeiro)

	case "login":
		return tratarLogin(repo, sessao, req, financeiro)

	case "logout":
		return tratarLogout(sessao, req)
	}

	// 2. Barreira de autenticação.
	// Todas as operações restantes exigem uma sessão autenticada.
	if !sessao.Autenticado {
		return erro(req, "Acesso negado: faça login primeiro")
	}

	// 3. Rotas privadas.
	switch req.Tipo {
	case "publicar_carona":
		// Utiliza o usuário autenticado, e não um ID fornecido
		// livremente pelo cliente.
		return tratarPublicarCarona(repo, sessao.Usuario, req)

	case "consultar_caronas":
		return tratarConsultarCaronas(repo, sessao.Usuario, req)

	case "cancelar_carona":
		return tratarCancelarCarona(repo, sessao.Usuario, req)

	case "buscar_itinerarios":
		// Se o serviço distribuído estiver configurado, utiliza-o.
		// Caso contrário, mantém o comportamento local existente.

		return tratarBuscarItinerarios(repo, req, busca)

	case "confirmar_reserva":
		return tratarConfirmarReserva(repo, sessao.Usuario, req, busca)

	case "consultar_reservas":
		return tratarConsultarReservas(repo, sessao.Usuario, req, busca)

	case "cancelar_reserva":
		return tratarCancelarReserva(repo, sessao.Usuario, req, busca)

	case "confirmar_trecho":
		return tratarConfirmarTrecho(sessao.Usuario, req, busca)

	case "consultar_saldo":
		return tratarConsultarSaldo(sessao.Usuario, req, financeiro)

	case "registrar_reputacao":
		return tratarRegistrarReputacao(repo, registros, financeiro, sessao.Usuario, req)

	case "consultar_reputacao":
		return tratarConsultarReputacao(registros, req)

	default:
		return erro(
			req,
			"tipo de operacao desconhecido ou invalido: "+req.Tipo,
		)
	}
}

func tratarConfirmarTrecho(usuario string, req protocolo.Requisicao, busca *consorcio.BuscaDistribuida) protocolo.Resposta {
	var dados protocolo.ConfirmarTrechoDados
	if err := json.Unmarshal(req.Dados, &dados); err != nil {
		return erro(req, "dados invalidos: "+err.Error())
	}
	if busca == nil || busca.Coordenador == nil {
		return erro(req, "coordenador de reservas indisponivel")
	}
	ctx, cancelar := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancelar()
	if err := busca.Coordenador.ConfirmarTrecho(ctx, dados.TransacaoID, dados.IDTrecho, usuario); err != nil {
		return erro(req, err.Error())
	}
	return ok(req, map[string]string{"mensagem": "trecho confirmado; o pagamento será conjunto quando todos os trechos forem confirmados"})
}

func tratarConsultarSaldo(usuario string, req protocolo.Requisicao, financeiro *ledgerdomain.Service) protocolo.Resposta {
	if financeiro == nil {
		return erro(req, "ledger financeiro não está habilitado neste servidor")
	}
	ctx, cancelar := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancelar()
	saldo, err := financeiro.ConsultarSaldo(ctx, usuario)
	if err != nil {
		return erro(req, err.Error())
	}
	return ok(req, map[string]any{
		"carteira":            saldo.Carteira,
		"disponivel_unidades": saldo.Disponivel,
		"bloqueado_unidades":  saldo.Bloqueado,
		"disponivel_vjc":      float64(saldo.Disponivel) / 100,
		"bloqueado_vjc":       float64(saldo.Bloqueado) / 100,
	})
}

// tratarRegistrarReputacao atribui a ocorrência ao usuário autenticado; o cliente
// não pode escolher livremente a identidade do autor.
func tratarRegistrarReputacao(repo *estado.Repositorio, store *reputacao.Federado, financeiro *ledgerdomain.Service, autor string, req protocolo.Requisicao) protocolo.Resposta {
	if store == nil {
		return erro(req, "repositório local de reputação indisponível")
	}
	var dados protocolo.RegistrarReputacaoDados
	if err := json.Unmarshal(req.Dados, &dados); err != nil {
		return erro(req, "dados de reputação inválidos: "+err.Error())
	}
	info, err := repo.ConsultarParticipantesReputacao(dados.TransacaoID)
	if err != nil {
		return erro(req, err.Error())
	}
	alvoValido := false
	if autor == info.Passageiro {
		for _, motorista := range info.Motoristas {
			if motorista == dados.Avaliado {
				alvoValido = true
				break
			}
		}
	} else {
		motoristaEhParticipante := false
		for _, motorista := range info.Motoristas {
			if motorista == autor {
				motoristaEhParticipante = true
				break
			}
		}
		alvoValido = motoristaEhParticipante && dados.Avaliado == info.Passageiro
	}
	if !alvoValido {
		return erro(req, "autor e usuário avaliado precisam ser participantes diferentes da mesma reserva")
	}
	tipo := strings.ToUpper(strings.TrimSpace(dados.Tipo))
	if tipo == reputacao.TipoCancelamentoTardio && !info.Cancelada {
		return erro(req, "cancelamento tardio só pode ser registrado depois do cancelamento da reserva")
	}
	if tipo == reputacao.TipoAvaliacao {
		if financeiro == nil {
			return erro(req, "a avaliação só pode ser registrada após a liquidação financeira da viagem")
		}
		ctx, cancelar := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancelar()
		escrow, err := financeiro.ConsultarEscrow(ctx, dados.TransacaoID)
		if err != nil || escrow.Estado != "SETTLED" {
			return erro(req, "a avaliação só pode ser registrada depois que todos os trechos forem concluídos e pagos conjuntamente")
		}
	}
	ctx, cancelar := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancelar()
	registro, avisos, err := store.Adicionar(ctx, reputacao.Registro{
		ID: req.IDRequisicao, TransacaoID: dados.TransacaoID, Autor: autor,
		Avaliado: dados.Avaliado, Tipo: dados.Tipo, Nota: dados.Nota, Comentario: dados.Comentario,
	})
	if err != nil {
		return erro(req, err.Error())
	}
	return ok(req, map[string]any{"registro": registro, "avisos_replicacao": avisos})
}

func tratarConsultarReputacao(store *reputacao.Federado, req protocolo.Requisicao) protocolo.Resposta {
	if store == nil {
		return erro(req, "repositório local de reputação indisponível")
	}
	var dados protocolo.ConsultarReputacaoDados
	if len(req.Dados) > 0 {
		if err := json.Unmarshal(req.Dados, &dados); err != nil {
			return erro(req, "dados de consulta inválidos: "+err.Error())
		}
	}
	ctx, cancelar := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancelar()
	registros, avisos := store.Consultar(ctx, dados.Usuario)
	return ok(req, map[string]any{"registros": registros, "avisos_replicacao": avisos})
}

// tratarLogin valida as credenciais e atualiza a sessão.
func tratarLogin(
	repo *estado.Repositorio,
	sessao *Sessao,
	req protocolo.Requisicao,
	financeiro *ledgerdomain.Service,
) protocolo.Resposta {
	var dados protocolo.LoginDados

	if err := json.Unmarshal(req.Dados, &dados); err != nil {
		return erro(req, "dados invalidos: "+err.Error())
	}

	autenticado, role, err := repo.AutenticarUsuario(
		dados.Usuario,
		dados.Senha,
	)
	if err != nil || !autenticado {
		return erro(req, "usuario ou senha invalidos")
	}

	if financeiro != nil {
		ctx, cancelar := context.WithTimeout(context.Background(), 20*time.Second)
		defer cancelar()
		if _, err := financeiro.GarantirCarteira(ctx, dados.Usuario); err != nil {
			return erro(req, "login validado, mas não foi possível preparar a carteira financeira: "+err.Error())
		}
	}
	sessao.Autenticado = true
	sessao.Usuario = dados.Usuario
	sessao.Role = role
	sessao.UltimaAtividade = time.Now()

	return ok(req, protocolo.LoginResposta{
		Mensagem: "bem-vindo, " + dados.Usuario,
		Role:     role,
	})
}

// tratarLogout encerra a sessão atual.
func tratarLogout(
	sessao *Sessao,
	req protocolo.Requisicao,
) protocolo.Resposta {
	if !sessao.Autenticado {
		return erro(req, "Você já está desconectado")
	}

	sessao.Autenticado = false
	sessao.Usuario = ""
	sessao.Role = ""

	return ok(req, "logout ok")
}

// tratarCadastro valida os dados e cadastra um usuário.
// Em caso de sucesso, autentica o usuário na sessão.
func tratarCadastro(
	repo *estado.Repositorio,
	sessao *Sessao,
	req protocolo.Requisicao,
	financeiro *ledgerdomain.Service,
) protocolo.Resposta {
	var dados protocolo.CadastroDados

	if err := json.Unmarshal(req.Dados, &dados); err != nil {
		return erro(req, "dados invalidos: "+err.Error())
	}

	if dados.Usuario == "" {
		return erro(req, "nome de usuario nao pode ser vazio")
	}

	if dados.Role != "m" && dados.Role != "p" {
		return erro(
			req,
			"role deve ser 'm' (motorista) ou 'p' (passageiro)",
		)
	}

	if err := repo.CadastrarUsuario(
		dados.Usuario,
		dados.Senha,
		dados.Role,
	); err != nil {
		return erro(req, err.Error())
	}

	if financeiro != nil {
		ctx, cancelar := context.WithTimeout(context.Background(), 20*time.Second)
		defer cancelar()
		if _, err := financeiro.GarantirCarteira(ctx, dados.Usuario); err != nil {
			return erro(req, "usuário criado, mas não foi possível preparar a carteira financeira: "+err.Error())
		}
	}
	sessao.Autenticado = true
	sessao.Usuario = dados.Usuario
	sessao.Role = dados.Role
	sessao.UltimaAtividade = time.Now()

	return ok(req, protocolo.LoginResposta{
		Mensagem: "cadastro realizado com sucesso, bem-vindo " + dados.Usuario,
		Role:     dados.Role,
	})
}

// Helpers compartilhados por motorista.go e passageiro.go.

func ok(
	req protocolo.Requisicao,
	dados any,
) protocolo.Resposta {
	bytes, err := json.Marshal(dados)
	if err != nil {
		return erro(req, "falha ao montar resposta: "+err.Error())
	}

	return protocolo.Resposta{
		Status:       "ok",
		IDRequisicao: req.IDRequisicao,
		Dados:        bytes,
	}
}

// erro monta uma resposta de erro com o motivo informado.
func erro(
	req protocolo.Requisicao,
	motivo string,
) protocolo.Resposta {
	return protocolo.Resposta{
		Status:       "erro",
		IDRequisicao: req.IDRequisicao,
		Motivo:       motivo,
	}
}

// caronaParaResposta converte dominio.Carona para o tipo
// serializável protocolo.CaronaResposta.
func caronaParaResposta(c dominio.Carona) protocolo.CaronaResposta {
	rota := make([]string, len(c.Rota))
	for i, cidade := range c.Rota {
		rota[i] = string(cidade)
	}

	return protocolo.CaronaResposta{
		ID:         c.Id,
		Motorista:  c.Motorista,
		Rota:       rota,
		Capacidade: c.Capacidade,
		Preco:      c.Preco,
		Data:       c.Data.Format("2006-01-02"),
	}
}

// tratarPing responde "pong" a uma requisição "ping".
func tratarPing(req protocolo.Requisicao) protocolo.Resposta {
	dados, _ := json.Marshal("pong")

	return protocolo.Resposta{
		Status:       "ok",
		IDRequisicao: req.IDRequisicao,
		Dados:        dados,
	}
}
