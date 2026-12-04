package ledger

import (
	"context"
	"encoding/hex"
	"errors"
	"fmt"
	"math"
	"strconv"
	"strings"
	"sync"

	"vaijunto/internal/dominio"
)

type WalletLinker interface {
	AssociarCarteiraUsuario(usuario, endereco string) error
	CarteiraUsuario(usuario string) (string, error)
}

type NonceReader interface {
	ConsultarNonce(ctx context.Context, endereco string) (uint64, error)
}

type InitialMinter interface {
	Mint(ctx context.Context, idOperacao, destino string, valor Quantia) (Recibo, error)
}

type ServiceConfig struct {
	EmpresaID         string
	BRLCentavosPorVJC int64
	CreditoInicial    Quantia
}

// Service conecta o usuário do VaiJunto ao ledger. A carteira é custodial no
// MVP local: a chave privada fica no WalletVault criptografado do servidor.
type Service struct {
	ledger Ledger
	vault  *WalletVault
	links  WalletLinker
	config ServiceConfig
	locks  sync.Map // endereço -> *sync.Mutex para serializar nonces
}

func NewService(chain Ledger, vault *WalletVault, links WalletLinker, cfg ServiceConfig) (*Service, error) {
	if chain == nil || vault == nil || links == nil {
		return nil, errors.New("ledger, cofre e repositório de usuários são obrigatórios")
	}
	if strings.TrimSpace(cfg.EmpresaID) == "" {
		return nil, errors.New("empresa do serviço financeiro obrigatória")
	}
	if cfg.BRLCentavosPorVJC <= 0 {
		cfg.BRLCentavosPorVJC = 100 // 1 VJC = R$ 1,00 no ambiente de demonstração.
	}
	if cfg.CreditoInicial < 0 {
		return nil, errors.New("crédito inicial não pode ser negativo")
	}
	return &Service{ledger: chain, vault: vault, links: links, config: cfg}, nil
}

func (s *Service) lockWallet(address string) func() {
	value, _ := s.locks.LoadOrStore(address, &sync.Mutex{})
	mutex := value.(*sync.Mutex)
	mutex.Lock()
	return mutex.Unlock
}

// GarantirCarteira cria a carteira na primeira utilização, registra a prova de
// posse no Fabric e salva apenas o endereço público no JSON do usuário.
func (s *Service) GarantirCarteira(ctx context.Context, usuario string) (string, error) {
	credential, err := s.vault.GetOrCreate(usuario)
	if err != nil {
		return "", err
	}
	signer, err := NewSignerFromHex(credential.PrivateKeyHex)
	if err != nil {
		return "", err
	}
	proofHex, err := signer.SignRegisterWallet()
	if err != nil {
		return "", err
	}
	publicKey, err := hex.DecodeString(credential.PublicKeyHex)
	if err != nil {
		return "", err
	}
	proof, err := hex.DecodeString(proofHex)
	if err != nil {
		return "", err
	}
	if _, _, err := s.ledger.RegistrarCarteira(ctx, CadastroCarteira{ChavePublica: publicKey, AssinaturaPosse: proof}); err != nil {
		return "", fmt.Errorf("registrar carteira no Fabric: %w", err)
	}
	if err := s.links.AssociarCarteiraUsuario(usuario, credential.Address); err != nil {
		return "", err
	}
	if s.config.CreditoInicial > 0 {
		minter, ok := s.ledger.(InitialMinter)
		if !ok {
			return "", errors.New("ledger não oferece emissão inicial; desative VAIJUNTO_LEDGER_CREDITO_INICIAL")
		}
		operationID := "credito-inicial:" + credential.Address
		if _, err := minter.Mint(ctx, operationID, credential.Address, s.config.CreditoInicial); err != nil {
			return "", fmt.Errorf("emitir crédito inicial de laboratório: %w", err)
		}
	}
	return credential.Address, nil
}

func (s *Service) Carteira(usuario string) (string, error) {
	return s.links.CarteiraUsuario(usuario)
}

func (s *Service) ConsultarSaldo(ctx context.Context, usuario string) (Saldo, error) {
	address, err := s.links.CarteiraUsuario(usuario)
	if err != nil {
		return Saldo{}, err
	}
	return s.ledger.ConsultarSaldo(ctx, address)
}

// BloquearReserva converte o preço de cada trecho em unidade mínima de VJC e
// cria um escrow cujo ID é o ID global e estável da transação de reserva.
func (s *Service) BloquearReserva(ctx context.Context, idReserva, passageiro string, itinerary dominio.Itinerario) error {
	if strings.TrimSpace(idReserva) == "" || strings.TrimSpace(passageiro) == "" || len(itinerary.Passos) == 0 {
		return errors.New("reserva, passageiro e trechos são obrigatórios para o escrow")
	}
	address, err := s.links.CarteiraUsuario(passageiro)
	if err != nil {
		return fmt.Errorf("carteira do passageiro: %w", err)
	}
	operationID := "escrow-create:" + idReserva
	unlock := s.lockWallet(address)
	defer unlock()
	if done, err := s.operationDone(ctx, operationID); err != nil {
		return err
	} else if done {
		return nil
	}
	credential, err := s.vault.Get(passageiro)
	if err != nil {
		return err
	}
	nonce, err := s.nextNonce(ctx, address)
	if err != nil {
		return err
	}
	legs := make([]PernaFinanceira, 0, len(itinerary.Passos))
	var total Quantia
	for _, trecho := range itinerary.Passos {
		if strings.TrimSpace(trecho.CarteiraMotorista) == "" {
			return fmt.Errorf("motorista %q do trecho %s/%s/%d ainda não vinculou uma carteira", trecho.Motorista, trecho.EmpresaID, trecho.IDCarona, trecho.Indice)
		}
		amount, err := s.quantiaBRL(trecho.Preco)
		if err != nil {
			return fmt.Errorf("converter preço do trecho %s/%s/%d: %w", trecho.EmpresaID, trecho.IDCarona, trecho.Indice, err)
		}
		if int64(total) > math.MaxInt64-int64(amount) {
			return errors.New("valor total da reserva excede int64")
		}
		total += amount
		legs = append(legs, PernaFinanceira{
			IDTrecho: financialLegID(trecho), EmpresaID: trecho.EmpresaID,
			CarteiraMotorista: trecho.CarteiraMotorista, Valor: amount,
		})
	}
	signer, err := NewSignerFromHex(credential.PrivateKeyHex)
	if err != nil {
		return err
	}
	signatureHex, err := signer.SignCreateEscrow(operationID, idReserva, address, total, legs, nonce)
	if err != nil {
		return err
	}
	signature, _ := hex.DecodeString(signatureHex)
	_, err = s.ledger.BloquearReserva(ctx, BloqueioReserva{
		IDOperacao: operationID, IDReserva: idReserva, ValorTotal: total, Pernas: legs,
		Autorizacao: AutorizacaoUsuario{Carteira: address, Nonce: nonce, Assinatura: signature},
	})
	if err != nil {
		return fmt.Errorf("bloquear valor da reserva no ledger: %w", err)
	}
	return nil
}

func (s *Service) ConfirmarTrecho(ctx context.Context, idReserva, idTrecho, passageiro string) error {
	operationID := "escrow-complete:" + idReserva + ":" + idTrecho
	address, err := s.links.CarteiraUsuario(passageiro)
	if err != nil {
		return err
	}
	unlock := s.lockWallet(address)
	defer unlock()
	if done, err := s.operationDone(ctx, operationID); err != nil {
		return err
	} else if done {
		return nil
	}
	credential, err := s.vault.Get(passageiro)
	if err != nil {
		return err
	}
	nonce, err := s.nextNonce(ctx, address)
	if err != nil {
		return err
	}
	signer, err := NewSignerFromHex(credential.PrivateKeyHex)
	if err != nil {
		return err
	}
	signatureHex, err := signer.SignCompleteEscrowLeg(operationID, idReserva, idTrecho, address, nonce)
	if err != nil {
		return err
	}
	signature, _ := hex.DecodeString(signatureHex)
	_, err = s.ledger.ConfirmarTrechoConcluido(ctx, ConfirmacaoTrecho{
		IDOperacao: operationID, IDReserva: idReserva, IDTrecho: idTrecho,
		Autorizacao: AutorizacaoUsuario{Carteira: address, Nonce: nonce, Assinatura: signature},
	})
	return err
}

// ValidarCancelamento impede remover os assentos de uma reserva já liquidada.
func (s *Service) ValidarCancelamento(ctx context.Context, idReserva string) error {
	escrow, err := s.ledger.ConsultarEscrow(ctx, idReserva)
	if errors.Is(err, ErrRegistroNaoEncontrado) {
		return nil
	}
	if err != nil {
		return err
	}
	if escrow.Estado == "CANCELLED" {
		return nil
	}
	if escrow.Estado == "SETTLED" || escrow.Restante == 0 {
		return errors.New("escrow já foi totalmente liquidado; a reserva não pode ser cancelada")
	}
	return nil
}

func (s *Service) CancelarReserva(ctx context.Context, idReserva, passageiro string) error {
	operationID := "escrow-refund:" + idReserva
	address, err := s.links.CarteiraUsuario(passageiro)
	if err != nil {
		return err
	}
	unlock := s.lockWallet(address)
	defer unlock()
	if done, err := s.operationDone(ctx, operationID); err != nil {
		return err
	} else if done {
		return nil
	}
	// Se o escrow não foi criado (por exemplo, falha antes da confirmação dos
	// participantes), não há valor para reembolsar.
	escrow, err := s.ledger.ConsultarEscrow(ctx, idReserva)
	if err != nil {
		if errors.Is(err, ErrRegistroNaoEncontrado) {
			return nil
		}
		return err
	}
	if escrow.Estado == "CANCELLED" {
		return nil
	}
	if escrow.Estado == "SETTLED" || escrow.Restante == 0 {
		return errors.New("escrow já foi totalmente liquidado; não há cancelamento financeiro disponível")
	}
	credential, err := s.vault.Get(passageiro)
	if err != nil {
		return err
	}
	nonce, err := s.nextNonce(ctx, address)
	if err != nil {
		return err
	}
	signer, err := NewSignerFromHex(credential.PrivateKeyHex)
	if err != nil {
		return err
	}
	signatureHex, err := signer.SignRefundEscrow(operationID, idReserva, address, nonce)
	if err != nil {
		return err
	}
	signature, _ := hex.DecodeString(signatureHex)
	_, err = s.ledger.CancelarReserva(ctx, CancelamentoReserva{
		IDOperacao: operationID, IDReserva: idReserva,
		Autorizacao: AutorizacaoUsuario{Carteira: address, Nonce: nonce, Assinatura: signature},
	})
	return err
}

// operationDone consulta o ID antes de assinar com um novo nonce. Isso torna
// retries após timeout idempotentes: uma operação já confirmada não é reenviada
// com uma assinatura diferente.
func (s *Service) operationDone(ctx context.Context, id string) (bool, error) {
	_, err := s.ledger.ConsultarOperacao(ctx, id)
	if err == nil {
		return true, nil
	}
	if errors.Is(err, ErrRegistroNaoEncontrado) {
		return false, nil
	}
	return false, fmt.Errorf("consultar operação %s antes de repetir: %w", id, err)
}

func (s *Service) nextNonce(ctx context.Context, address string) (uint64, error) {
	reader, ok := s.ledger.(NonceReader)
	if !ok {
		return 0, errors.New("adaptador não implementa consulta de nonce")
	}
	return reader.ConsultarNonce(ctx, address)
}

func (s *Service) quantiaBRL(value float64) (Quantia, error) {
	if math.IsNaN(value) || math.IsInf(value, 0) || value <= 0 {
		return 0, errors.New("preço precisa ser positivo e finito")
	}
	if value > float64(math.MaxInt64)/100 {
		return 0, errors.New("preço excede o limite suportado")
	}
	brlCentavos := int64(math.Round(value * 100))
	if brlCentavos <= 0 || brlCentavos > math.MaxInt64/100 {
		return 0, errors.New("preço não pode ser convertido para centavos")
	}
	// Unidades mínimas VJC = centavos BRL * 100 / centavos BRL por 1 VJC.
	numerator := brlCentavos * 100
	units := numerator / s.config.BRLCentavosPorVJC
	remainder := numerator % s.config.BRLCentavosPorVJC
	if remainder >= s.config.BRLCentavosPorVJC/2+s.config.BRLCentavosPorVJC%2 {
		units++
	}
	if units <= 0 {
		return 0, errors.New("preço convertido resultou em zero unidade VJC")
	}
	return Quantia(units), nil
}

func financialLegID(trecho dominio.Trecho) string {
	return strings.Join([]string{trecho.EmpresaID, trecho.IDCarona, strconv.Itoa(trecho.Indice)}, "/")
}

// ConsultarEscrow expõe a leitura do estado financeiro da reserva para regras
// que precisam confirmar, por exemplo, se a liquidação conjunta já ocorreu.
func (s *Service) ConsultarEscrow(ctx context.Context, idReserva string) (Escrow, error) {
	if s == nil || s.ledger == nil {
		return Escrow{}, errors.New("serviço financeiro não inicializado")
	}
	return s.ledger.ConsultarEscrow(ctx, idReserva)
}
