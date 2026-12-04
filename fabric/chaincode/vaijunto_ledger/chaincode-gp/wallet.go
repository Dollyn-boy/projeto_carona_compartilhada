package main

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"strings"
)

// Endereço da carteira: vjc_ + SHA-256 da chave pública Ed25519 (32 bytes).
func addressFromPublicKey(publicKeyHex string) (string, error) {
	raw, err := hex.DecodeString(strings.TrimSpace(publicKeyHex))
	if err != nil {
		return "", fmt.Errorf("chave pública hexadecimal inválida: %w", err)
	}
	if len(raw) != 32 {
		return "", fmt.Errorf("chave Ed25519 deve possuir 32 bytes")
	}
	sum := sha256.Sum256(raw)
	return "vjc_" + hex.EncodeToString(sum[:]), nil
}
