package ledger

import (
	"crypto/ed25519"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"strings"
)

// Signer mantém uma chave Ed25519 apenas em memória durante a assinatura.
// No MVP local, WalletVault descriptografa a chave no servidor e cria o Signer;
// em produção, a custódia deve migrar para o cliente, HSM ou serviço de chaves.
type Signer struct{ privateKey ed25519.PrivateKey }

type registerWalletPayload struct {
	IDOperacao   string `json:"idOperacao"`
	PublicKeyHex string `json:"publicKeyHex"`
}
type transferPayload struct {
	ID     string `json:"id"`
	From   string `json:"from"`
	To     string `json:"to"`
	Amount int64  `json:"amount"`
	Nonce  uint64 `json:"nonce"`
}
type signedFinancialLeg struct {
	IDTrecho          string `json:"idTrecho"`
	EmpresaID         string `json:"empresaId"`
	CarteiraMotorista string `json:"carteiraMotorista"`
	Valor             int64  `json:"valor"`
	Concluida         bool   `json:"concluida"`
}
type createEscrowPayload struct {
	IDOperacao string               `json:"idOperacao"`
	IDReserva  string               `json:"idReserva"`
	Pagador    string               `json:"pagador"`
	ValorTotal int64                `json:"valorTotal"`
	Pernas     []signedFinancialLeg `json:"pernas"`
	Nonce      uint64               `json:"nonce"`
}
type completeLegPayload struct {
	IDOperacao string `json:"idOperacao"`
	IDReserva  string `json:"idReserva"`
	IDTrecho   string `json:"idTrecho"`
	Passageiro string `json:"passageiro"`
	Nonce      uint64 `json:"nonce"`
}
type refundEscrowPayload struct {
	IDOperacao string `json:"idOperacao"`
	IDReserva  string `json:"idReserva"`
	Pagador    string `json:"pagador"`
	Nonce      uint64 `json:"nonce"`
}

// GenerateWalletKeyPair cria um par Ed25519. A chave privada só deve ser
// armazenada no WalletVault criptografado do MVP ou em custódia segura equivalente.
func GenerateWalletKeyPair() (publicKeyHex, privateKeyHex string, err error) {
	publicKey, privateKey, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		return "", "", fmt.Errorf("falha ao gerar chaves: %w", err)
	}
	return hex.EncodeToString(publicKey), hex.EncodeToString(privateKey), nil
}

func NewSignerFromHex(privateKeyHex string) (*Signer, error) {
	privateKey, err := hex.DecodeString(strings.TrimSpace(privateKeyHex))
	if err != nil {
		return nil, fmt.Errorf("chave privada hexadecimal inválida: %w", err)
	}
	if len(privateKey) != ed25519.PrivateKeySize {
		return nil, fmt.Errorf("tamanho inválido de chave privada Ed25519")
	}
	return &Signer{privateKey: ed25519.PrivateKey(privateKey)}, nil
}

func (s *Signer) PublicKeyHex() string {
	if s == nil || len(s.privateKey) != ed25519.PrivateKeySize {
		return ""
	}
	return hex.EncodeToString(s.privateKey.Public().(ed25519.PublicKey))
}

// DeriveWalletAddress implementa o endereço definido na documentação:
// vjc_ + SHA-256(chave pública Ed25519).
func DeriveWalletAddress(publicKeyHex string) (string, error) {
	publicKey, err := hex.DecodeString(strings.TrimSpace(publicKeyHex))
	if err != nil {
		return "", fmt.Errorf("chave pública inválida: %w", err)
	}
	if len(publicKey) != ed25519.PublicKeySize {
		return "", fmt.Errorf("chave pública Ed25519 deve ter 32 bytes")
	}
	sum := sha256.Sum256(publicKey)
	return "vjc_" + hex.EncodeToString(sum[:]), nil
}

func (s *Signer) sign(payload interface{}) (string, error) {
	if s == nil || len(s.privateKey) != ed25519.PrivateKeySize {
		return "", fmt.Errorf("assinador inválido")
	}
	data, err := json.Marshal(payload)
	if err != nil {
		return "", fmt.Errorf("falha ao serializar operação: %w", err)
	}
	return hex.EncodeToString(ed25519.Sign(s.privateKey, data)), nil
}

func (s *Signer) SignRegisterWallet() (string, error) {
	address, err := DeriveWalletAddress(s.PublicKeyHex())
	if err != nil {
		return "", err
	}
	return s.sign(registerWalletPayload{IDOperacao: "wallet-register:" + address, PublicKeyHex: s.PublicKeyHex()})
}
func (s *Signer) SignTransfer(id, from, to string, amount int64, nonce uint64) (string, error) {
	return s.sign(transferPayload{ID: id, From: from, To: to, Amount: amount, Nonce: nonce})
}
func (s *Signer) SignCreateEscrow(idOperacao, idReserva, pagador string, total Quantia, pernas []PernaFinanceira, nonce uint64) (string, error) {
	signedLegs := make([]signedFinancialLeg, len(pernas))
	for i, leg := range pernas {
		signedLegs[i] = signedFinancialLeg{
			IDTrecho: leg.IDTrecho, EmpresaID: leg.EmpresaID,
			CarteiraMotorista: leg.CarteiraMotorista, Valor: int64(leg.Valor), Concluida: false,
		}
	}
	return s.sign(createEscrowPayload{
		IDOperacao: idOperacao, IDReserva: idReserva, Pagador: pagador,
		ValorTotal: int64(total), Pernas: signedLegs, Nonce: nonce,
	})
}
func (s *Signer) SignCompleteEscrowLeg(idOperacao, idReserva, idTrecho, passageiro string, nonce uint64) (string, error) {
	return s.sign(completeLegPayload{IDOperacao: idOperacao, IDReserva: idReserva, IDTrecho: idTrecho, Passageiro: passageiro, Nonce: nonce})
}
func (s *Signer) SignRefundEscrow(idOperacao, idReserva, pagador string, nonce uint64) (string, error) {
	return s.sign(refundEscrowPayload{IDOperacao: idOperacao, IDReserva: idReserva, Pagador: pagador, Nonce: nonce})
}
