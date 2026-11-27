package fabric

import (
	"crypto/ed25519"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"

	domain "vaijunto/internal/ledger"
)

// Signer representa a chave privada Ed25519 de uma carteira.
type Signer struct {
	privateKey ed25519.PrivateKey
}

// Payload utilizado na assinatura de uma transferência.
type transferPayload struct {
	ID     string `json:"id"`
	From   string `json:"from"`
	To     string `json:"to"`
	Amount int64  `json:"amount"`
	Nonce  uint64 `json:"nonce"`
}

// Perna incluída no payload assinado de criação do escrow.
type signedEscrowLeg struct {
	IDTrecho          string `json:"idTrecho"`
	EmpresaID         string `json:"empresaId"`
	CarteiraMotorista string `json:"carteiraMotorista"`
	Valor             int64  `json:"valor"`
}

// Payload assinado na criação do escrow.
type escrowPayload struct {
	IDOperacao string            `json:"idOperacao"`
	IDReserva  string            `json:"idReserva"`
	Passageiro string            `json:"passageiro"`
	ValorTotal int64             `json:"valorTotal"`
	Pernas     []signedEscrowLeg `json:"pernas"`
	Nonce      uint64            `json:"nonce"`
}

// Payload assinado na confirmação de um trecho.
type segmentPayload struct {
	IDOperacao string `json:"idOperacao"`
	IDReserva  string `json:"idReserva"`
	IDTrecho   string `json:"idTrecho"`
	Carteira   string `json:"carteira"`
	Nonce      uint64 `json:"nonce"`
}

// Payload assinado no cancelamento.
type refundPayload struct {
	IDOperacao   string `json:"idOperacao"`
	IDReserva    string `json:"idReserva"`
	Carteira     string `json:"carteira"`
	CodigoMotivo string `json:"codigoMotivo"`
	Nonce        uint64 `json:"nonce"`
}

// GenerateWalletKeyPair gera um par de chaves Ed25519.
func GenerateWalletKeyPair() (
	publicKeyHex string,
	privateKeyHex string,
	err error,
) {
	publicKey, privateKey, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		return "", "", fmt.Errorf("falha ao gerar chaves: %w", err)
	}

	return hex.EncodeToString(publicKey),
		hex.EncodeToString(privateKey),
		nil
}

// NewSignerFromHex cria um assinador a partir da chave privada.
func NewSignerFromHex(privateKeyHex string) (*Signer, error) {
	privateKey, err := hex.DecodeString(privateKeyHex)
	if err != nil {
		return nil, fmt.Errorf("chave privada hexadecimal inválida: %w", err)
	}

	if len(privateKey) != ed25519.PrivateKeySize {
		return nil, fmt.Errorf("tamanho inválido de chave privada Ed25519")
	}

	return &Signer{
		privateKey: ed25519.PrivateKey(privateKey),
	}, nil
}

// PublicKeyHex retorna a chave pública correspondente.
func (s *Signer) PublicKeyHex() string {
	if s == nil || len(s.privateKey) != ed25519.PrivateKeySize {
		return ""
	}

	publicKey := s.privateKey.Public().(ed25519.PublicKey)
	return hex.EncodeToString(publicKey)
}

// sign serializa e assina os dados recebidos.
func (s *Signer) sign(payload interface{}) ([]byte, error) {
	if s == nil || len(s.privateKey) != ed25519.PrivateKeySize {
		return nil, fmt.Errorf("assinador inválido")
	}

	data, err := json.Marshal(payload)
	if err != nil {
		return nil, fmt.Errorf("falha ao serializar operação: %w", err)
	}

	return ed25519.Sign(s.privateKey, data), nil
}

// SignTransfer assina uma transferência.
func (s *Signer) SignTransfer(
	id string,
	from string,
	to string,
	amount int64,
	nonce uint64,
) ([]byte, error) {
	payload := transferPayload{
		ID:     id,
		From:   from,
		To:     to,
		Amount: amount,
		Nonce:  nonce,
	}

	return s.sign(payload)
}

// SignCreateEscrow assina o bloqueio e todas as pernas financeiras.
func (s *Signer) SignCreateEscrow(
	req domain.BloqueioReserva,
) ([]byte, error) {
	legs := make([]signedEscrowLeg, 0, len(req.Pernas))

	for _, leg := range req.Pernas {
		legs = append(legs, signedEscrowLeg{
			IDTrecho:          leg.IDTrecho,
			EmpresaID:         leg.EmpresaID,
			CarteiraMotorista: leg.CarteiraMotorista,
			Valor:             int64(leg.Valor),
		})
	}

	payload := escrowPayload{
		IDOperacao: req.IDOperacao,
		IDReserva:  req.IDReserva,
		Passageiro: req.Autorizacao.Carteira,
		ValorTotal: int64(req.ValorTotal),
		Pernas:     legs,
		Nonce:      req.Autorizacao.Nonce,
	}

	return s.sign(payload)
}

// SignConfirmacaoTrecho assina a confirmação de uma perna.
func (s *Signer) SignConfirmacaoTrecho(
	req domain.ConfirmacaoTrecho,
) ([]byte, error) {
	payload := segmentPayload{
		IDOperacao: req.IDOperacao,
		IDReserva:  req.IDReserva,
		IDTrecho:   req.IDTrecho,
		Carteira:   req.Autorizacao.Carteira,
		Nonce:      req.Autorizacao.Nonce,
	}

	return s.sign(payload)
}

// SignCancelamentoReserva assina o cancelamento.
func (s *Signer) SignCancelamentoReserva(
	req domain.CancelamentoReserva,
) ([]byte, error) {
	payload := refundPayload{
		IDOperacao:   req.IDOperacao,
		IDReserva:    req.IDReserva,
		Carteira:     req.Autorizacao.Carteira,
		CodigoMotivo: req.CodigoMotivo,
		Nonce:        req.Autorizacao.Nonce,
	}

	return s.sign(payload)
}