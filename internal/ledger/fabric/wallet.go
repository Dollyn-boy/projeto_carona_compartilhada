package fabric

import (
	"encoding/hex"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
)

// Wallet representa uma carteira registrada no ledger.
// Os campos correspondem à estrutura Wallet do chaincode.
type Wallet struct {
	Address      string `json:"address"`
	PublicKeyHex string `json:"publicKeyHex"`
	Balance      int64  `json:"balance"`
	Locked       int64  `json:"locked"`
	NextNonce    uint64 `json:"nextNonce"`
	CreatedBy    string `json:"createdBy"`
}

// Balance representa os créditos disponíveis e bloqueados.
type Balance struct {
	Available int64
	Locked    int64
}

// CreateWallet cria uma carteira no ledger.
func (c *Client) CreateWallet(publicKeyHex string) (string, error) {
	result, err := c.submit("CreateWallet", publicKeyHex)
	if err != nil {
		return "", err
	}

	return string(result), nil
}

// GetWallet consulta os dados de uma carteira.
func (c *Client) GetWallet(address string) (*Wallet, error) {
	result, err := c.evaluate("GetWallet", address)
	if err != nil {
		return nil, err
	}

	var wallet Wallet
	if err := json.Unmarshal(result, &wallet); err != nil {
		return nil, fmt.Errorf("falha ao interpretar carteira: %w", err)
	}

	return &wallet, nil
}

// GetBalance consulta o saldo disponível e bloqueado.
func (c *Client) GetBalance(address string) (*Balance, error) {
	result, err := c.evaluate("GetBalance", address)
	if err != nil {
		return nil, err
	}

	var available, locked int64

	n, err := fmt.Sscanf(
		strings.TrimSpace(string(result)),
		"disponivel=%d bloqueado=%d",
		&available,
		&locked,
	)

	if err != nil || n != 2 {
		return nil, fmt.Errorf(
			"resposta de saldo inválida: %s",
			string(result),
		)
	}

	return &Balance{
		Available: available,
		Locked:    locked,
	}, nil
}

// GetNextNonce consulta o próximo nonce esperado pela carteira.
func (c *Client) GetNextNonce(address string) (uint64, error) {
	result, err := c.evaluate("GetNextNonce", address)
	if err != nil {
		return 0, err
	}

	nonce, err := strconv.ParseUint(
		strings.TrimSpace(string(result)),
		10,
		64,
	)
	if err != nil {
		return 0, fmt.Errorf("nonce retornado é inválido: %w", err)
	}

	return nonce, nil
}

// Mint emite créditos para uma carteira.
// No chaincode atual, somente identidades do MSP administrativo são aceitas.
func (c *Client) Mint(id, to string, amount int64) error {
	if id == "" || to == "" || amount <= 0 {
		return fmt.Errorf("parâmetros inválidos para emissão")
	}

	_, err := c.submit(
		"Mint",
		id,
		to,
		strconv.FormatInt(amount, 10),
	)

	return err
}

// Transfer realiza uma transferência assinada entre carteiras.
func (c *Client) Transfer(
	signer *Signer,
	id string,
	from string,
	to string,
	amount int64,
	nonce uint64,
) error {
	if signer == nil {
		return fmt.Errorf("assinador não informado")
	}

	if amount <= 0 || id == "" || from == "" || to == "" {
		return fmt.Errorf("parâmetros inválidos para transferência")
	}

	// Verifica se a chave privada corresponde à carteira de origem.
	wallet, err := c.GetWallet(from)
	if err != nil {
		return err
	}

	if !strings.EqualFold(wallet.PublicKeyHex, signer.PublicKeyHex()) {
		return fmt.Errorf("chave privada não corresponde à carteira de origem")
	}

	// Assina exatamente os dados que serão enviados ao chaincode.
	signature, err := signer.SignTransfer(
		id,
		from,
		to,
		amount,
		nonce,
	)
	if err != nil {
		return err
	}

	_, err = c.submit(
		"Transfer",
		id,
		from,
		to,
		strconv.FormatInt(amount, 10),
		strconv.FormatUint(nonce, 10),
		hex.EncodeToString(signature),
	)

	return err
}
