package ledger

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync"
)

// WalletCredential é a credencial privada retornada apenas em memória.
// Nunca deve ser serializada em respostas TCP ou no arquivo JSON operacional.
type WalletCredential struct {
	Address       string
	PublicKeyHex  string
	PrivateKeyHex string
}

type walletVaultRecord struct {
	Address       string `json:"address"`
	PublicKeyHex  string `json:"public_key_hex"`
	PrivateKeyHex string `json:"private_key_hex"`
}

type walletVaultEnvelope struct {
	Version    int    `json:"version"`
	Nonce      string `json:"nonce"`
	Ciphertext string `json:"ciphertext"`
}

// WalletVault armazena todas as chaves privadas em um único arquivo AES-GCM.
// A chave mestra deve ser aleatória, longa e fornecida por variável de ambiente.
type WalletVault struct {
	path string
	key  [32]byte
	mu   sync.Mutex
}

func NewWalletVault(path, masterKey string) (*WalletVault, error) {
	path = strings.TrimSpace(path)
	masterKey = strings.TrimSpace(masterKey)
	if path == "" {
		return nil, errors.New("caminho do cofre de carteiras obrigatório")
	}
	if len(masterKey) != 64 {
		return nil, errors.New("VAIJUNTO_WALLET_MASTER_KEY deve conter 64 caracteres hexadecimais (32 bytes aleatórios)")
	}
	keyBytes, err := hex.DecodeString(masterKey)
	if err != nil || len(keyBytes) != 32 {
		return nil, errors.New("VAIJUNTO_WALLET_MASTER_KEY deve ser hexadecimal válido")
	}
	var key [32]byte
	copy(key[:], keyBytes)
	return &WalletVault{path: path, key: key}, nil
}

func (v *WalletVault) GetOrCreate(username string) (WalletCredential, error) {
	username = strings.TrimSpace(username)
	if username == "" {
		return WalletCredential{}, errors.New("usuário obrigatório para criar carteira")
	}
	v.mu.Lock()
	defer v.mu.Unlock()

	records, err := v.loadLocked()
	if err != nil {
		return WalletCredential{}, err
	}
	if record, ok := records[username]; ok {
		return credentialFromRecord(record), nil
	}
	publicKey, privateKey, err := GenerateWalletKeyPair()
	if err != nil {
		return WalletCredential{}, err
	}
	address, err := DeriveWalletAddress(publicKey)
	if err != nil {
		return WalletCredential{}, err
	}
	record := walletVaultRecord{Address: address, PublicKeyHex: publicKey, PrivateKeyHex: privateKey}
	records[username] = record
	if err := v.saveLocked(records); err != nil {
		return WalletCredential{}, err
	}
	return credentialFromRecord(record), nil
}

func (v *WalletVault) Get(username string) (WalletCredential, error) {
	username = strings.TrimSpace(username)
	v.mu.Lock()
	defer v.mu.Unlock()
	records, err := v.loadLocked()
	if err != nil {
		return WalletCredential{}, err
	}
	record, ok := records[username]
	if !ok {
		return WalletCredential{}, fmt.Errorf("carteira local de %q não encontrada", username)
	}
	return credentialFromRecord(record), nil
}

func credentialFromRecord(record walletVaultRecord) WalletCredential {
	return WalletCredential{Address: record.Address, PublicKeyHex: record.PublicKeyHex, PrivateKeyHex: record.PrivateKeyHex}
}

func (v *WalletVault) loadLocked() (map[string]walletVaultRecord, error) {
	data, err := os.ReadFile(v.path)
	if errors.Is(err, os.ErrNotExist) {
		return make(map[string]walletVaultRecord), nil
	}
	if err != nil {
		return nil, fmt.Errorf("ler cofre de carteiras: %w", err)
	}
	var envelope walletVaultEnvelope
	if err := json.Unmarshal(data, &envelope); err != nil {
		return nil, fmt.Errorf("cofre de carteiras inválido: %w", err)
	}
	if envelope.Version != 1 {
		return nil, fmt.Errorf("versão de cofre não suportada: %d", envelope.Version)
	}
	nonce, err := base64.StdEncoding.DecodeString(envelope.Nonce)
	if err != nil {
		return nil, fmt.Errorf("nonce do cofre inválido: %w", err)
	}
	ciphertext, err := base64.StdEncoding.DecodeString(envelope.Ciphertext)
	if err != nil {
		return nil, fmt.Errorf("conteúdo do cofre inválido: %w", err)
	}
	block, err := aes.NewCipher(v.key[:])
	if err != nil {
		return nil, err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return nil, err
	}
	plain, err := gcm.Open(nil, nonce, ciphertext, []byte("vaijunto-wallet-v1"))
	if err != nil {
		return nil, errors.New("não foi possível abrir o cofre; confira VAIJUNTO_WALLET_MASTER_KEY")
	}
	var records map[string]walletVaultRecord
	if err := json.Unmarshal(plain, &records); err != nil {
		return nil, fmt.Errorf("dados internos do cofre inválidos: %w", err)
	}
	if records == nil {
		records = make(map[string]walletVaultRecord)
	}
	return records, nil
}

func (v *WalletVault) saveLocked(records map[string]walletVaultRecord) error {
	plain, err := json.Marshal(records)
	if err != nil {
		return err
	}
	block, err := aes.NewCipher(v.key[:])
	if err != nil {
		return err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return err
	}
	nonce := make([]byte, gcm.NonceSize())
	if _, err := io.ReadFull(rand.Reader, nonce); err != nil {
		return err
	}
	ciphertext := gcm.Seal(nil, nonce, plain, []byte("vaijunto-wallet-v1"))
	envelope, err := json.MarshalIndent(walletVaultEnvelope{
		Version: 1, Nonce: base64.StdEncoding.EncodeToString(nonce),
		Ciphertext: base64.StdEncoding.EncodeToString(ciphertext),
	}, "", "  ")
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(v.path), 0700); err != nil {
		return err
	}
	temporary := v.path + ".tmp"
	file, err := os.OpenFile(temporary, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0600)
	if err != nil {
		return err
	}
	if _, err := file.Write(envelope); err != nil {
		_ = file.Close()
		_ = os.Remove(temporary)
		return err
	}
	if err := file.Sync(); err != nil {
		_ = file.Close()
		_ = os.Remove(temporary)
		return err
	}
	if err := file.Close(); err != nil {
		_ = os.Remove(temporary)
		return err
	}
	if err := os.Chmod(temporary, 0600); err != nil {
		_ = os.Remove(temporary)
		return err
	}
	if err := os.Rename(temporary, v.path); err != nil {
		_ = os.Remove(temporary)
		return err
	}
	return nil
}
