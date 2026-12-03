package ledger

import (
	"crypto/ed25519"
	"encoding/hex"
	"encoding/json"
	"strings"
	"testing"
)

func assertValidSignature(t *testing.T, signer *Signer, signatureHex string, payload any) {
	t.Helper()
	signature, err := hex.DecodeString(signatureHex)
	if err != nil {
		t.Fatalf("assinatura hexadecimal inválida: %v", err)
	}
	message, err := json.Marshal(payload)
	if err != nil {
		t.Fatalf("serializar payload: %v", err)
	}
	publicKey := signer.privateKey.Public().(ed25519.PublicKey)
	if !ed25519.Verify(publicKey, message, signature) {
		t.Fatal("assinatura não corresponde ao payload esperado")
	}
}

func TestWalletAddressUsesSHA256PublicKey(t *testing.T) {
	publicHex, privateHex, err := GenerateWalletKeyPair()
	if err != nil {
		t.Fatal(err)
	}
	signer, err := NewSignerFromHex(privateHex)
	if err != nil {
		t.Fatal(err)
	}
	address, err := DeriveWalletAddress(publicHex)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(address, "vjc_") || len(address) != len("vjc_")+64 {
		t.Fatalf("formato de endereço inesperado: %q", address)
	}
	if signer.PublicKeyHex() != publicHex {
		t.Fatal("chave pública derivada não corresponde ao par gerado")
	}
}

func TestSignerProducesCanonicalOperationSignatures(t *testing.T) {
	_, privateHex, err := GenerateWalletKeyPair()
	if err != nil {
		t.Fatal(err)
	}
	signer, err := NewSignerFromHex(privateHex)
	if err != nil {
		t.Fatal(err)
	}

	address, err := DeriveWalletAddress(signer.PublicKeyHex())
	if err != nil {
		t.Fatal(err)
	}

	registerSignature, err := signer.SignRegisterWallet()
	if err != nil {
		t.Fatal(err)
	}
	assertValidSignature(t, signer, registerSignature, registerWalletPayload{
		IDOperacao:   "wallet-register:" + address,
		PublicKeyHex: signer.PublicKeyHex(),
	})

	transferSignature, err := signer.SignTransfer("op-transfer-1", address, "vjc_destino", 1250, 3)
	if err != nil {
		t.Fatal(err)
	}
	assertValidSignature(t, signer, transferSignature, transferPayload{
		ID: "op-transfer-1", From: address, To: "vjc_destino", Amount: 1250, Nonce: 3,
	})

	legs := []PernaFinanceira{{
		IDTrecho: "trecho-1", EmpresaID: "empresa-a", CarteiraMotorista: "vjc_motorista", Valor: 1250,
	}}
	escrowSignature, err := signer.SignCreateEscrow("op-escrow-1", "reserva-1", address, 1250, legs, 4)
	if err != nil {
		t.Fatal(err)
	}
	assertValidSignature(t, signer, escrowSignature, createEscrowPayload{
		IDOperacao: "op-escrow-1", IDReserva: "reserva-1", Pagador: address, ValorTotal: 1250,
		Pernas: []signedFinancialLeg{{
			IDTrecho: "trecho-1", EmpresaID: "empresa-a", CarteiraMotorista: "vjc_motorista", Valor: 1250,
			Concluida: false,
		}}, Nonce: 4,
	})

	completeSignature, err := signer.SignCompleteEscrowLeg("op-complete-1", "reserva-1", "trecho-1", address, 5)
	if err != nil {
		t.Fatal(err)
	}
	assertValidSignature(t, signer, completeSignature, completeLegPayload{
		IDOperacao: "op-complete-1", IDReserva: "reserva-1", IDTrecho: "trecho-1", Passageiro: address, Nonce: 5,
	})

	refundSignature, err := signer.SignRefundEscrow("op-refund-1", "reserva-1", address, 6)
	if err != nil {
		t.Fatal(err)
	}
	assertValidSignature(t, signer, refundSignature, refundEscrowPayload{
		IDOperacao: "op-refund-1", IDReserva: "reserva-1", Pagador: address, Nonce: 6,
	})
}

func TestDeriveWalletAddressRejectsInvalidPublicKey(t *testing.T) {
	for _, publicKey := range []string{"", "not-hex", "abcd"} {
		if _, err := DeriveWalletAddress(publicKey); err == nil {
			t.Errorf("esperava erro para chave %q", publicKey)
		}
	}
}
