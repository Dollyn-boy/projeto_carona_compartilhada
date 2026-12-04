//go:build !fabric

package fabric

import (
	"context"
	"fmt"
)

// Config mantém a configuração disponível para código que não foi compilado
// com a integração Fabric habilitada.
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
type Client struct{}

func ConfigFromEnv() (Config, error) {
	return Config{}, fmt.Errorf("integração Fabric desabilitada: compile com -tags fabric")
}
func NewClient(Config) (*Client, error) {
	return nil, fmt.Errorf("integração Fabric desabilitada: compile com -tags fabric")
}
func (*Client) SubmitTransaction(context.Context, string, ...string) ([]byte, error) {
	return nil, fmt.Errorf("integração Fabric desabilitada: compile com -tags fabric")
}
func (*Client) EvaluateTransaction(context.Context, string, ...string) ([]byte, error) {
	return nil, fmt.Errorf("integração Fabric desabilitada: compile com -tags fabric")
}
func (*Client) IsDefinitiveFailure(error) bool { return false }
func (*Client) Close() error                   { return nil }
