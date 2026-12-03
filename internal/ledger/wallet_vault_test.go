package ledger

import (
	"encoding/hex"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func testMasterKey() string {
	return strings.Repeat("a1", 32)
}

func TestWalletVaultEncryptsAndRestoresPrivateKey(t *testing.T) {
	path := filepath.Join(t.TempDir(), "dados", "carteiras.enc")
	vault, err := NewWalletVault(path, testMasterKey())
	if err != nil {
		t.Fatal(err)
	}
	created, err := vault.GetOrCreate("ana")
	if err != nil {
		t.Fatal(err)
	}
	if created.Address == "" || created.PrivateKeyHex == "" {
		t.Fatal("carteira criada sem endereço ou chave privada")
	}

	physical, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(physical), created.PrivateKeyHex) {
		t.Fatal("chave privada foi gravada em texto claro")
	}
	if strings.Contains(string(physical), created.PublicKeyHex) {
		t.Fatal("chave pública deveria ficar protegida pelo envelope criptografado")
	}
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm() != 0600 {
		t.Fatalf("permissão inesperada do cofre: %o", info.Mode().Perm())
	}

	reopened, err := NewWalletVault(path, testMasterKey())
	if err != nil {
		t.Fatal(err)
	}
	restored, err := reopened.Get("ana")
	if err != nil {
		t.Fatal(err)
	}
	if restored.Address != created.Address || restored.PrivateKeyHex != created.PrivateKeyHex {
		t.Fatal("cofre não restaurou a mesma carteira")
	}
	privateBytes, err := hex.DecodeString(restored.PrivateKeyHex)
	if err != nil || len(privateBytes) != 64 {
		t.Fatalf("chave privada Ed25519 inválida: tamanho=%d erro=%v", len(privateBytes), err)
	}
}

func TestWalletVaultRejectsWrongMasterKey(t *testing.T) {
	path := filepath.Join(t.TempDir(), "carteiras.enc")
	vault, err := NewWalletVault(path, testMasterKey())
	if err != nil {
		t.Fatal(err)
	}
	if _, err := vault.GetOrCreate("ana"); err != nil {
		t.Fatal(err)
	}
	wrongKey := strings.Repeat("b2", 32)
	wrongVault, err := NewWalletVault(path, wrongKey)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := wrongVault.Get("ana"); err == nil {
		t.Fatal("esperava erro ao abrir o cofre com chave mestra incorreta")
	}
}

func TestWalletVaultRequires32RandomBytesAsHex(t *testing.T) {
	if _, err := NewWalletVault(filepath.Join(t.TempDir(), "vault"), "senha-curta"); err == nil {
		t.Fatal("esperava rejeição de chave mestra curta")
	}
	if _, err := NewWalletVault(filepath.Join(t.TempDir(), "vault"), strings.Repeat("z", 64)); err == nil {
		t.Fatal("esperava rejeição de chave mestra não hexadecimal")
	}
}

func TestQuantiaBRLUsesIntegerVJCUnits(t *testing.T) {
	service := &Service{config: ServiceConfig{BRLCentavosPorVJC: 100}}
	got, err := service.quantiaBRL(10.00)
	if err != nil {
		t.Fatal(err)
	}
	if got != 1000 {
		t.Fatalf("R$ 10,00 deveria resultar em 1000 unidades mínimas VJC; obtido %d", got)
	}

	service.config.BRLCentavosPorVJC = 200 // 1 VJC custa R$ 2,00.
	got, err = service.quantiaBRL(10.00)
	if err != nil {
		t.Fatal(err)
	}
	if got != 500 {
		t.Fatalf("R$ 10,00 a R$ 2,00/VJC deveria resultar em 500 unidades; obtido %d", got)
	}
}

func TestQuantiaBRLRejectsInvalidPrices(t *testing.T) {
	service := &Service{config: ServiceConfig{BRLCentavosPorVJC: 100}}
	for _, price := range []float64{0, -1, 0.001} {
		if _, err := service.quantiaBRL(price); err == nil {
			t.Fatalf("esperava rejeição para preço %v", price)
		}
	}
}
