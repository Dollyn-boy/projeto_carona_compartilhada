package main

import (
	"encoding/hex"
	"fmt"
	"strings"
)

// Wallet saldo e créditos bloqueados são expressos em unidades inteiras (1 VJC = 100 unidades).
type Wallet struct {
	Address      string `json:"address"`
	PublicKeyHex string `json:"publicKeyHex"`
	Balance      int64  `json:"balance"`
	Locked       int64  `json:"locked"`
	NextNonce    uint64 `json:"nextNonce"`
	CreatedBy    string `json:"createdBy"`
}

func addressFromPublicKey(publicKeyHex string) (string, error) {
	raw, err := hex.DecodeString(publicKeyHex)
	if err != nil {
		return "", err
	}
	if len(raw) != 32 {
		return "", fmt.Errorf("chave Ed25519 deve possuir 32 bytes")
	}
	return "vjc_" + strings.ToLower(publicKeyHex), nil
}
func walletKey(address string) string { return "wallet:" + address }
