//go:build fabric

package fabric

import (
	"context"
	"crypto/x509"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	fabricclient "github.com/hyperledger/fabric-gateway/pkg/client"
	"github.com/hyperledger/fabric-gateway/pkg/hash"
	"github.com/hyperledger/fabric-gateway/pkg/identity"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials"
)

type Config struct {
	MSPID         string
	PeerEndpoint  string
	PeerHostAlias string
	TLSCertPath   string
	CertPath      string
	KeyPath       string
	ChannelName   string
	ChaincodeName string
}
type Client struct {
	conn     *grpc.ClientConn
	gateway  *fabricclient.Gateway
	contract *fabricclient.Contract
}

func ConfigFromEnv() (Config, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return Config{}, err
	}
	cryptoPath := os.Getenv("VAIJUNTO_FABRIC_CRYPTO_PATH")
	if cryptoPath == "" {
		cryptoPath = filepath.Join(home, "fabric-dev", "fabric-samples", "test-network", "organizations", "peerOrganizations", "org1.example.com")
	}
	return Config{
		MSPID:         envOrDefault("VAIJUNTO_FABRIC_MSP_ID", "Org1MSP"),
		PeerEndpoint:  envOrDefault("VAIJUNTO_FABRIC_PEER_ENDPOINT", "dns:///localhost:7051"),
		PeerHostAlias: envOrDefault("VAIJUNTO_FABRIC_PEER_HOST_ALIAS", "peer0.org1.example.com"),
		TLSCertPath:   envOrDefault("VAIJUNTO_FABRIC_TLS_CERT_PATH", filepath.Join(cryptoPath, "peers", "peer0.org1.example.com", "tls", "ca.crt")),
		CertPath:      envOrDefault("VAIJUNTO_FABRIC_CERT_PATH", filepath.Join(cryptoPath, "users", "User1@org1.example.com", "msp", "signcerts")),
		KeyPath:       envOrDefault("VAIJUNTO_FABRIC_KEY_PATH", filepath.Join(cryptoPath, "users", "User1@org1.example.com", "msp", "keystore")),
		ChannelName:   envOrDefault("VAIJUNTO_FABRIC_CHANNEL", "mychannel"),
		ChaincodeName: envOrDefault("VAIJUNTO_FABRIC_CHAINCODE", "vaijunto-ledger"),
	}, nil
}
func NewClient(cfg Config) (*Client, error) {
	if cfg.MSPID == "" || cfg.PeerEndpoint == "" || cfg.PeerHostAlias == "" || cfg.ChannelName == "" || cfg.ChaincodeName == "" {
		return nil, fmt.Errorf("configuração Fabric incompleta")
	}
	tlsPEM, err := readPEM(cfg.TLSCertPath)
	if err != nil {
		return nil, fmt.Errorf("certificado TLS: %w", err)
	}
	tlsCert, err := identity.CertificateFromPEM(tlsPEM)
	if err != nil {
		return nil, err
	}
	pool := x509.NewCertPool()
	pool.AddCert(tlsCert)
	conn, err := grpc.NewClient(cfg.PeerEndpoint, grpc.WithTransportCredentials(credentials.NewClientTLSFromCert(pool, cfg.PeerHostAlias)))
	if err != nil {
		return nil, fmt.Errorf("conexão gRPC: %w", err)
	}
	cleanup := func() { _ = conn.Close() }
	certPEM, err := readPEM(cfg.CertPath)
	if err != nil {
		cleanup()
		return nil, err
	}
	cert, err := identity.CertificateFromPEM(certPEM)
	if err != nil {
		cleanup()
		return nil, err
	}
	clientIdentity, err := identity.NewX509Identity(cfg.MSPID, cert)
	if err != nil {
		cleanup()
		return nil, err
	}
	keyPEM, err := readPEM(cfg.KeyPath)
	if err != nil {
		cleanup()
		return nil, err
	}
	privateKey, err := identity.PrivateKeyFromPEM(keyPEM)
	if err != nil {
		cleanup()
		return nil, err
	}
	sign, err := identity.NewPrivateKeySign(privateKey)
	if err != nil {
		cleanup()
		return nil, err
	}
	gw, err := fabricclient.Connect(clientIdentity, fabricclient.WithSign(sign), fabricclient.WithHash(hash.SHA256), fabricclient.WithClientConnection(conn),
		fabricclient.WithEvaluateTimeout(5*time.Second), fabricclient.WithEndorseTimeout(15*time.Second), fabricclient.WithSubmitTimeout(10*time.Second), fabricclient.WithCommitStatusTimeout(time.Minute))
	if err != nil {
		cleanup()
		return nil, fmt.Errorf("Gateway: %w", err)
	}
	contract := gw.GetNetwork(cfg.ChannelName).GetContract(cfg.ChaincodeName)
	return &Client{conn: conn, gateway: gw, contract: contract}, nil
}
func (c *Client) SubmitTransaction(ctx context.Context, function string, args ...string) ([]byte, error) {
	if c == nil || c.contract == nil {
		return nil, fmt.Errorf("cliente Fabric não inicializado")
	}
	return c.contract.SubmitWithContext(ctx, function, fabricclient.WithArguments(args...))
}
func (c *Client) EvaluateTransaction(ctx context.Context, function string, args ...string) ([]byte, error) {
	if c == nil || c.contract == nil {
		return nil, fmt.Errorf("cliente Fabric não inicializado")
	}
	return c.contract.EvaluateWithContext(ctx, function, fabricclient.WithArguments(args...))
}

// IsDefinitiveFailure identifica falhas que garantem que a escrita não foi
// confirmada como válida: falha no endosso ou commit inválido. Outros erros
// ainda passam pela reconciliação por ID idempotente.
func (c *Client) IsDefinitiveFailure(err error) bool {
	var endorseErr *fabricclient.EndorseError
	if errors.As(err, &endorseErr) {
		return true
	}
	var commitErr *fabricclient.CommitError
	return errors.As(err, &commitErr)
}
func (c *Client) Close() error {
	if c == nil {
		return nil
	}
	if c.gateway != nil {
		c.gateway.Close()
	}
	if c.conn != nil {
		return c.conn.Close()
	}
	return nil
}
func envOrDefault(key, fallback string) string {
	if v := strings.TrimSpace(os.Getenv(key)); v != "" {
		return v
	}
	return fallback
}
func readPEM(path string) ([]byte, error) {
	path = expandHome(path)
	info, err := os.Stat(path)
	if err != nil {
		return nil, err
	}
	if !info.IsDir() {
		return os.ReadFile(path)
	}
	entries, err := os.ReadDir(path)
	if err != nil {
		return nil, err
	}
	sort.Slice(entries, func(i, j int) bool { return entries[i].Name() < entries[j].Name() })
	for _, entry := range entries {
		if entry.IsDir() || strings.HasPrefix(entry.Name(), ".") {
			continue
		}
		return os.ReadFile(filepath.Join(path, entry.Name()))
	}
	return nil, fmt.Errorf("nenhum arquivo encontrado em %s", path)
}
func expandHome(path string) string {
	if path == "~" {
		home, _ := os.UserHomeDir()
		return home
	}
	if strings.HasPrefix(path, "~/") {
		home, _ := os.UserHomeDir()
		return filepath.Join(home, path[2:])
	}
	return path
}
