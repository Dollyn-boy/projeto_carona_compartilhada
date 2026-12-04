//go:build fabric

package fabric

import (
	"context"
	"crypto/x509"
	"errors"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	fabricclient "github.com/hyperledger/fabric-gateway/pkg/client"
	"github.com/hyperledger/fabric-gateway/pkg/hash"
	"github.com/hyperledger/fabric-gateway/pkg/identity"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials"
	"google.golang.org/grpc/status"
)

type PeerConfig struct {
	Endpoint    string
	HostAlias   string
	TLSCertPath string
}

type Config struct {
	MSPID         string
	PeerEndpoint  string
	PeerHostAlias string
	TLSCertPath   string
	CertPath      string
	KeyPath       string
	ChannelName   string
	ChaincodeName string
	FallbackPeers []PeerConfig
}

type gatewayEndpoint struct {
	conn     *grpc.ClientConn
	gateway  *fabricclient.Gateway
	contract *fabricclient.Contract
}

type Client struct {
	endpoints []gatewayEndpoint
}

func ConfigFromEnv() (Config, error) {
	cryptoPath := os.Getenv("VAIJUNTO_FABRIC_CRYPTO_PATH")
	if cryptoPath == "" {
		// Padrão é a rede do consórcio, executando a partir da raiz do projeto.
		// Para usar o test-network oficial, configure explicitamente todos os
		// caminhos e o MSP Org1MSP no ambiente.
		cryptoPath = filepath.Join("fabric", "network", "organizations", "peerOrganizations", "org-a.vaijunto.local")
	}
	peerHost := envOrDefault("VAIJUNTO_FABRIC_PEER_HOST_ALIAS", "peer0.org-a.vaijunto.local")
	cfg := Config{
		MSPID:         envOrDefault("VAIJUNTO_FABRIC_MSP_ID", "OrgAMSP"),
		PeerEndpoint:  envOrDefault("VAIJUNTO_FABRIC_PEER_ENDPOINT", "dns:///peer0.org-a.vaijunto.local:7051"),
		PeerHostAlias: peerHost,
		TLSCertPath:   envOrDefault("VAIJUNTO_FABRIC_TLS_CERT_PATH", filepath.Join(cryptoPath, "peers", peerHost, "tls", "ca.crt")),
		CertPath:      envOrDefault("VAIJUNTO_FABRIC_CERT_PATH", filepath.Join(cryptoPath, "users", "Admin@org-a.vaijunto.local", "msp", "signcerts")),
		KeyPath:       envOrDefault("VAIJUNTO_FABRIC_KEY_PATH", filepath.Join(cryptoPath, "users", "Admin@org-a.vaijunto.local", "msp", "keystore")),
		ChannelName:   envOrDefault("VAIJUNTO_FABRIC_CHANNEL", "vaijunto"),
		ChaincodeName: envOrDefault("VAIJUNTO_FABRIC_CHAINCODE", "vaijunto-ledger"),
	}
	fallbacks, err := parseFallbackPeers(os.Getenv("VAIJUNTO_FABRIC_FALLBACK_PEERS"))
	if err != nil {
		return Config{}, err
	}
	cfg.FallbackPeers = fallbacks
	return cfg, nil
}

// VAIJUNTO_FABRIC_FALLBACK_PEERS usa entradas separadas por ';', cada uma no
// formato endpoint|hostname-TLS|arquivo-ca.crt. A identidade X.509 da empresa
// é a mesma ao acessar seu peer primário ou um peer parceiro.
func parseFallbackPeers(value string) ([]PeerConfig, error) {
	value = strings.TrimSpace(value)
	if value == "" {
		return nil, nil
	}
	var peers []PeerConfig
	for _, item := range strings.Split(value, ";") {
		parts := strings.Split(strings.TrimSpace(item), "|")
		if len(parts) != 3 || strings.TrimSpace(parts[0]) == "" || strings.TrimSpace(parts[1]) == "" || strings.TrimSpace(parts[2]) == "" {
			return nil, fmt.Errorf("peer alternativo inválido %q; use endpoint|hostname|caminho-ca", item)
		}
		peers = append(peers, PeerConfig{Endpoint: strings.TrimSpace(parts[0]), HostAlias: strings.TrimSpace(parts[1]), TLSCertPath: strings.TrimSpace(parts[2])})
	}
	return peers, nil
}

func NewClient(cfg Config) (*Client, error) {
	if cfg.MSPID == "" || cfg.PeerEndpoint == "" || cfg.PeerHostAlias == "" || cfg.TLSCertPath == "" || cfg.ChannelName == "" || cfg.ChaincodeName == "" {
		return nil, fmt.Errorf("configuração Fabric incompleta")
	}
	certPEM, err := readPEM(cfg.CertPath)
	if err != nil {
		return nil, fmt.Errorf("certificado de identidade: %w", err)
	}
	cert, err := identity.CertificateFromPEM(certPEM)
	if err != nil {
		return nil, err
	}
	clientIdentity, err := identity.NewX509Identity(cfg.MSPID, cert)
	if err != nil {
		return nil, err
	}
	keyPEM, err := readPEM(cfg.KeyPath)
	if err != nil {
		return nil, fmt.Errorf("chave de identidade: %w", err)
	}
	privateKey, err := identity.PrivateKeyFromPEM(keyPEM)
	if err != nil {
		return nil, err
	}
	sign, err := identity.NewPrivateKeySign(privateKey)
	if err != nil {
		return nil, err
	}

	peers := []PeerConfig{{Endpoint: cfg.PeerEndpoint, HostAlias: cfg.PeerHostAlias, TLSCertPath: cfg.TLSCertPath}}
	peers = append(peers, cfg.FallbackPeers...)
	client := &Client{}
	seen := make(map[string]bool)
	for _, peer := range peers {
		if peer.Endpoint == "" || peer.HostAlias == "" || peer.TLSCertPath == "" {
			client.Close()
			return nil, fmt.Errorf("configuração de peer incompleta")
		}
		key := peer.Endpoint + "|" + peer.HostAlias
		if seen[key] {
			continue
		}
		seen[key] = true
		endpoint, err := newGatewayEndpoint(cfg, peer, clientIdentity, sign)
		if err != nil {
			client.Close()
			return nil, fmt.Errorf("configurar Gateway em %s: %w", peer.Endpoint, err)
		}
		client.endpoints = append(client.endpoints, endpoint)
	}
	if len(client.endpoints) == 0 {
		return nil, fmt.Errorf("nenhum peer Gateway configurado")
	}
	return client, nil
}

func newGatewayEndpoint(cfg Config, peer PeerConfig, clientIdentity *identity.X509Identity, sign func([]byte) ([]byte, error)) (gatewayEndpoint, error) {
	tlsPEM, err := readPEM(peer.TLSCertPath)
	if err != nil {
		return gatewayEndpoint{}, fmt.Errorf("certificado TLS: %w", err)
	}
	tlsCert, err := identity.CertificateFromPEM(tlsPEM)
	if err != nil {
		return gatewayEndpoint{}, err
	}
	pool := x509.NewCertPool()
	pool.AddCert(tlsCert)
	conn, err := grpc.NewClient(peer.Endpoint, grpc.WithTransportCredentials(credentials.NewClientTLSFromCert(pool, peer.HostAlias)))
	if err != nil {
		return gatewayEndpoint{}, fmt.Errorf("conexão gRPC: %w", err)
	}
	gw, err := fabricclient.Connect(clientIdentity, fabricclient.WithSign(sign), fabricclient.WithHash(hash.SHA256), fabricclient.WithClientConnection(conn),
		fabricclient.WithEvaluateTimeout(5*time.Second), fabricclient.WithEndorseTimeout(15*time.Second), fabricclient.WithSubmitTimeout(10*time.Second), fabricclient.WithCommitStatusTimeout(time.Minute))
	if err != nil {
		_ = conn.Close()
		return gatewayEndpoint{}, fmt.Errorf("Gateway: %w", err)
	}
	contract := gw.GetNetwork(cfg.ChannelName).GetContract(cfg.ChaincodeName)
	return gatewayEndpoint{conn: conn, gateway: gw, contract: contract}, nil
}

func (c *Client) SubmitTransaction(ctx context.Context, function string, args ...string) ([]byte, error) {
	if c == nil || len(c.endpoints) == 0 {
		return nil, fmt.Errorf("cliente Fabric não inicializado")
	}
	var failures []error
	for i, endpoint := range c.endpoints {
		result, err := endpoint.contract.SubmitWithContext(ctx, function, fabricclient.WithArguments(args...))
		if err == nil {
			return result, nil
		}
		failures = append(failures, fmt.Errorf("peer %d (%s): %w", i+1, endpoint.conn.Target(), err))
		// Só repetimos por outro Gateway quando o erro ocorreu durante o
		// endosso e o endpoint estava indisponível. Depois do endosso, a
		// transação pode já ter chegado ao orderer; nesse caso, repetir aqui
		// seria inseguro. O adaptador consulta o ID idempotente primeiro.
		if !isSafeEndorsementFailover(err) {
			return nil, errors.Join(failures...)
		}
	}
	return nil, errors.Join(failures...)
}

func (c *Client) EvaluateTransaction(ctx context.Context, function string, args ...string) ([]byte, error) {
	if c == nil || len(c.endpoints) == 0 {
		return nil, fmt.Errorf("cliente Fabric não inicializado")
	}
	var failures []error
	for i, endpoint := range c.endpoints {
		result, err := endpoint.contract.EvaluateWithContext(ctx, function, fabricclient.WithArguments(args...))
		if err == nil {
			return result, nil
		}
		failures = append(failures, fmt.Errorf("peer %d (%s): %w", i+1, endpoint.conn.Target(), err))
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
	}
	return nil, errors.Join(failures...)
}

func isEndpointUnavailable(err error) bool {
	if errors.Is(err, net.ErrClosed) {
		return true
	}
	code := status.Code(err)
	return code == codes.Unavailable || code == codes.DeadlineExceeded
}

// IsDefinitiveFailure informa apenas erros que comprovadamente invalidam a
// operação. Indisponibilidade de peer e timeouts exigem reconciliação do ID.
func (c *Client) IsDefinitiveFailure(err error) bool {
	var commitErr *fabricclient.CommitError
	if errors.As(err, &commitErr) {
		return true
	}
	var endorseErr *fabricclient.EndorseError
	if errors.As(err, &endorseErr) {
		return !isEndpointUnavailable(endorseErr)
	}
	// SubmitError e CommitStatusError não provam que a transação não foi
	// ordenada/confirmada. O chamador deve reconciliar o ID idempotente.
	return false
}

func isSafeEndorsementFailover(err error) bool {
	var endorseErr *fabricclient.EndorseError
	return errors.As(err, &endorseErr) && isEndpointUnavailable(endorseErr)
}

func (c *Client) Close() error {
	if c == nil {
		return nil
	}
	var errs []error
	for _, endpoint := range c.endpoints {
		if endpoint.gateway != nil {
			endpoint.gateway.Close()
		}
		if endpoint.conn != nil {
			if err := endpoint.conn.Close(); err != nil {
				errs = append(errs, err)
			}
		}
	}
	return errors.Join(errs...)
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
