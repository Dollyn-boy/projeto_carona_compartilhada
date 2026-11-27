package fabric

import (
	"crypto/x509"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
	"sync"
	fabricclient "github.com/hyperledger/fabric-gateway/pkg/client"
	"github.com/hyperledger/fabric-gateway/pkg/hash"
	"github.com/hyperledger/fabric-gateway/pkg/identity"

	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials"
)

// Config concentra os parâmetros necessários para conectar ao Fabric.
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

	closeOnce sync.Once
	closeErr  error
}

// ConfigFromEnv monta a configuração usando variáveis de ambiente.
// Os caminhos padrão correspondem à test-network instalada em ~/fabric-dev.
func ConfigFromEnv() (Config, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return Config{}, fmt.Errorf("não foi possível localizar HOME: %w", err)
	}

	cryptoPath := os.Getenv("VAIJUNTO_FABRIC_CRYPTO_PATH")
	if cryptoPath == "" {
		cryptoPath = filepath.Join(
			home,
			"fabric-dev",
			"fabric-samples",
			"test-network",
			"organizations",
			"peerOrganizations",
			"org1.example.com",
		)
	}

	cfg := Config{
		MSPID:         envOrDefault("VAIJUNTO_FABRIC_MSP_ID", "Org1MSP"),
		PeerEndpoint:  envOrDefault("VAIJUNTO_FABRIC_PEER_ENDPOINT", "dns:///localhost:7051"),
		PeerHostAlias: envOrDefault("VAIJUNTO_FABRIC_PEER_HOST_ALIAS", "peer0.org1.example.com"),
		ChannelName:   envOrDefault("VAIJUNTO_FABRIC_CHANNEL", "mychannel"),
		ChaincodeName: envOrDefault("VAIJUNTO_FABRIC_CHAINCODE", "vaijunto-ledger"),

		CertPath: envOrDefault(
			"VAIJUNTO_FABRIC_CERT_PATH",
			filepath.Join(
				cryptoPath,
				"users",
				"User1@org1.example.com",
				"msp",
				"signcerts",
			),
		),

		KeyPath: envOrDefault(
			"VAIJUNTO_FABRIC_KEY_PATH",
			filepath.Join(
				cryptoPath,
				"users",
				"User1@org1.example.com",
				"msp",
				"keystore",
			),
		),

		TLSCertPath: envOrDefault(
			"VAIJUNTO_FABRIC_TLS_CERT_PATH",
			filepath.Join(
				cryptoPath,
				"peers",
				"peer0.org1.example.com",
				"tls",
				"ca.crt",
			),
		),
	}

	return cfg, nil
}

// New cria uma conexão com o Fabric Gateway.
func New(cfg Config) (*Client, error) {
	if cfg.MSPID == "" ||
		cfg.PeerEndpoint == "" ||
		cfg.PeerHostAlias == "" ||
		cfg.ChannelName == "" ||
		cfg.ChaincodeName == "" {
		return nil, fmt.Errorf("configuração do Fabric incompleta")
	}

	// Carrega o certificado TLS utilizado para confiar no peer.
	tlsPEM, err := readPEM(cfg.TLSCertPath)
	if err != nil {
		return nil, fmt.Errorf("falha ao ler certificado TLS: %w", err)
	}

	tlsCertificate, err := identity.CertificateFromPEM(tlsPEM)
	if err != nil {
		return nil, fmt.Errorf("certificado TLS inválido: %w", err)
	}

	certPool := x509.NewCertPool()
	certPool.AddCert(tlsCertificate)

	transportCredentials := credentials.NewClientTLSFromCert(
		certPool,
		cfg.PeerHostAlias,
	)

	// Estabelece a conexão gRPC com o peer.
	conn, err := grpc.NewClient(
		cfg.PeerEndpoint,
		grpc.WithTransportCredentials(transportCredentials),
	)
	if err != nil {
		return nil, fmt.Errorf("falha ao conectar ao peer: %w", err)
	}

	// Carrega o certificado da identidade cliente.
	certPEM, err := readPEM(cfg.CertPath)
	if err != nil {
		conn.Close()
		return nil, fmt.Errorf("falha ao ler certificado da identidade: %w", err)
	}

	certificate, err := identity.CertificateFromPEM(certPEM)
	if err != nil {
		conn.Close()
		return nil, fmt.Errorf("certificado da identidade inválido: %w", err)
	}

	clientIdentity, err := identity.NewX509Identity(cfg.MSPID, certificate)
	if err != nil {
		conn.Close()
		return nil, fmt.Errorf("falha ao criar identidade: %w", err)
	}

	// Carrega a chave privada da identidade da organização.
	keyPEM, err := readPEM(cfg.KeyPath)
	if err != nil {
		conn.Close()
		return nil, fmt.Errorf("falha ao ler chave privada: %w", err)
	}

	privateKey, err := identity.PrivateKeyFromPEM(keyPEM)
	if err != nil {
		conn.Close()
		return nil, fmt.Errorf("chave privada inválida: %w", err)
	}

	sign, err := identity.NewPrivateKeySign(privateKey)
	if err != nil {
		conn.Close()
		return nil, fmt.Errorf("falha ao configurar assinatura: %w", err)
	}

	// Cria o Gateway para a identidade carregada.
	gw, err := fabricclient.Connect(
		clientIdentity,
		fabricclient.WithSign(sign),
		fabricclient.WithHash(hash.SHA256),
		fabricclient.WithClientConnection(conn),
		fabricclient.WithEvaluateTimeout(5*time.Second),
		fabricclient.WithEndorseTimeout(15*time.Second),
		fabricclient.WithSubmitTimeout(5*time.Second),
		fabricclient.WithCommitStatusTimeout(time.Minute),
	)
	if err != nil {
		conn.Close()
		return nil, fmt.Errorf("falha ao conectar ao Gateway: %w", err)
	}

	// Localiza o canal e o chaincode.
	network := gw.GetNetwork(cfg.ChannelName)
	contract := network.GetContract(cfg.ChaincodeName)

	return &Client{
		conn:     conn,
		gateway:  gw,
		contract: contract,
	}, nil
}

// Close encerra a conexão com o Gateway e o peer.
func (c *Client) Close() error {
	if c == nil {
		return nil
	}

	c.closeOnce.Do(func() {
		if c.gateway != nil {
			c.gateway.Close()
		}

		if c.conn != nil {
			c.closeErr = c.conn.Close()
		}
	})

	return c.closeErr
}

// evaluate executa uma consulta que não altera o ledger.
func (c *Client) evaluate(function string, args ...string) ([]byte, error) {
	if c == nil || c.contract == nil {
		return nil, fmt.Errorf("cliente Fabric não inicializado")
	}

	result, err := c.contract.EvaluateTransaction(function, args...)
	if err != nil {
		return nil, fmt.Errorf("falha ao consultar %s: %w", function, err)
	}

	return result, nil
}

// submit executa uma transação que modifica o ledger.
func (c *Client) submit(function string, args ...string) ([]byte, error) {
	if c == nil || c.contract == nil {
		return nil, fmt.Errorf("cliente Fabric não inicializado")
	}

	result, err := c.contract.SubmitTransaction(function, args...)
	if err != nil {
		return nil, fmt.Errorf("falha ao executar %s: %w", function, err)
	}

	return result, nil
}

// readPEM aceita tanto o caminho de um arquivo quanto o de uma pasta.
// Quando recebe uma pasta, carrega o primeiro arquivo encontrado.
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

	sort.Slice(entries, func(i, j int) bool {
		return entries[i].Name() < entries[j].Name()
	})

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

func envOrDefault(name, defaultValue string) string {
	value := os.Getenv(name)
	if value == "" {
		return defaultValue
	}
	return value
}
