package main

import (
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/hex"
	"math"
	"strings"
	"testing"
)

func TestAddressFromPublicKey(t *testing.T) {
	publicKey := make([]byte, ed25519.PublicKeySize)
	for i := range publicKey {
		publicKey[i] = byte(i + 1)
	}
	publicHex := hex.EncodeToString(publicKey)

	address, err := addressFromPublicKey(publicHex)
	if err != nil {
		t.Fatal(err)
	}
	expectedHash := sha256.Sum256(publicKey)
	expected := "vjc_" + hex.EncodeToString(expectedHash[:])
	if address != expected {
		t.Fatalf("endereço incorreto: obtido %s, esperado %s", address, expected)
	}
}

func TestAddressFromPublicKeyRejectsInvalidInput(t *testing.T) {
	cases := []string{"", "not-hex", hex.EncodeToString([]byte{1, 2, 3})}
	for _, input := range cases {
		if _, err := addressFromPublicKey(input); err == nil {
			t.Errorf("esperava erro para chave %q", input)
		}
	}
}

func TestAddressFromPublicKeyIsCaseInsensitiveAndTrimsSpace(t *testing.T) {
	key := strings.Repeat("AB", 32)
	got, err := addressFromPublicKey("  " + key + "  ")
	if err != nil {
		t.Fatal(err)
	}
	want, err := addressFromPublicKey(strings.ToLower(key))
	if err != nil {
		t.Fatal(err)
	}
	if got != want {
		t.Fatalf("endereços divergentes: %s / %s", got, want)
	}
}

func TestIncrementNonceBoundaries(t *testing.T) {
	next, err := incrementNonce(0)
	if err != nil || next != 1 {
		t.Fatalf("incremento esperado 1, obtido %d, erro %v", next, err)
	}
	if _, err := incrementNonce(math.MaxUint64); err == nil {
		t.Fatal("esperava erro ao incrementar nonce máximo")
	}
}
