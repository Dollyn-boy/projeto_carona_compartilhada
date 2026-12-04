package main

import (
	"context"
	"fmt"
	"log"
	"net/url"
	"os"
	"os/signal"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"

	"vaijunto/internal/api"
	"vaijunto/internal/consorcio"
	"vaijunto/internal/estado"
	ledgerdomain "vaijunto/internal/ledger"
	fabricledger "vaijunto/internal/ledger/fabric"
	"vaijunto/internal/rede"
	"vaijunto/internal/reputacao"
)

func main() {
	// Identidade desta empresa.
	empresaID := strings.TrimSpace(os.Getenv("VAIJUNTO_EMPRESA_ID"))
	if empresaID == "" {
		empresaID = "vaijunto-local"
	}

	// Endereco do servidor TCP para os clientes.
	enderecoTCP := strings.TrimSpace(os.Getenv("VAIJUNTO_ENDERECO"))
	if enderecoTCP == "" {
		enderecoTCP = ":8080"
	}

	// Endereco da API REST para comunicacao entre empresas.
	enderecoREST := strings.TrimSpace(os.Getenv("VAIJUNTO_REST_ENDERECO"))
	if enderecoREST == "" {
		enderecoREST = ":8085"
	}

	// Arquivo JSON exclusivo desta empresa.
	arquivo := strings.TrimSpace(os.Getenv("VAIJUNTO_ARQUIVO_DADOS"))
	if arquivo == "" {
		arquivo = filepath.Join("dados", "dados.json")
	}

	// Carrega o repositorio da empresa.
	repo, err := estado.NovoRepositorioDeEmpresaComArquivo(
		empresaID,
		arquivo,
	)
	if err != nil {
		log.Fatalf("nao foi possivel abrir os dados: %v", err)
	}

	log.Printf(
		"empresa=%s; dados carregados de %s",
		empresaID,
		arquivo,
	)

	// A reputação é persistida em arquivo próprio desta empresa, fora do Fabric.
	arquivoReputacao := strings.TrimSpace(os.Getenv("VAIJUNTO_ARQUIVO_REPUTACAO"))
	if arquivoReputacao == "" {
		arquivoReputacao = filepath.Join(filepath.Dir(arquivo), "reputacao.json")
	}
	registrosReputacao, err := reputacao.Abrir(arquivoReputacao)
	if err != nil {
		log.Fatalf("não foi possível abrir o repositório local de reputação: %v", err)
	}
	log.Printf("empresa=%s; reputação off-chain carregada de %s", empresaID, arquivoReputacao)

	// Le as empresas que esta instancia deve consultar.
	peers, err := carregarPeers(empresaID, os.Getenv("VAIJUNTO_PEERS"))
	if err != nil {
		log.Fatalf("configuracao de empresas parceiras invalida: %v", err)
	}

	peersReputacao := make([]reputacao.Peer, 0, len(peers))
	for _, peer := range peers {
		peersReputacao = append(peersReputacao, reputacao.Peer{EmpresaID: peer.EmpresaID, URL: peer.URL})
	}
	servicoReputacao, err := reputacao.NovoFederado(empresaID, registrosReputacao, peersReputacao)
	if err != nil {
		log.Fatalf("configurar replicação de reputação: %v", err)
	}

	// Servico responsavel pela busca distribuida.
	busca := consorcio.NovoBuscaDistribuida(repo, peers)

	// O ledger é opcional. Para ativá-lo, compile com -tags fabric e configure
	// o Gateway, uma chave mestra hexadecimal gerada com openssl rand -hex 32.
	// O crédito inicial só deve ser usado em uma rede local de demonstração.
	var financeiro *ledgerdomain.Service
	var clienteFabric *fabricledger.Client
	if strings.EqualFold(strings.TrimSpace(os.Getenv("VAIJUNTO_LEDGER_ENABLED")), "1") || strings.EqualFold(strings.TrimSpace(os.Getenv("VAIJUNTO_LEDGER_ENABLED")), "true") {
		cfg, err := fabricledger.ConfigFromEnv()
		if err != nil {
			log.Fatalf("ledger solicitado, mas Fabric indisponível: %v", err)
		}
		clienteFabric, err = fabricledger.NewClient(cfg)
		if err != nil {
			log.Fatalf("conectar ao Fabric: %v", err)
		}
		defer clienteFabric.Close()
		adaptador, err := fabricledger.NewFabricLedger(clienteFabric)
		if err != nil {
			log.Fatalf("criar adaptador Fabric: %v", err)
		}
		secret := os.Getenv("VAIJUNTO_WALLET_MASTER_KEY")
		vaultPath := strings.TrimSpace(os.Getenv("VAIJUNTO_WALLET_VAULT"))
		if vaultPath == "" {
			vaultPath = filepath.Join(filepath.Dir(arquivo), "carteiras.enc")
		}
		vault, err := ledgerdomain.NewWalletVault(vaultPath, secret)
		if err != nil {
			log.Fatalf("configurar cofre de carteiras: %v", err)
		}
		rate, err := strconv.ParseInt(envOrDefaultServer("VAIJUNTO_BRL_POR_VJC_CENTAVOS", "100"), 10, 64)
		if err != nil || rate <= 0 {
			log.Fatalf("VAIJUNTO_BRL_POR_VJC_CENTAVOS deve ser inteiro positivo")
		}
		initial, err := strconv.ParseInt(envOrDefaultServer("VAIJUNTO_LEDGER_CREDITO_INICIAL", "0"), 10, 64)
		if err != nil || initial < 0 {
			log.Fatalf("VAIJUNTO_LEDGER_CREDITO_INICIAL deve ser inteiro nao negativo")
		}
		financeiro, err = ledgerdomain.NewService(adaptador, vault, repo, ledgerdomain.ServiceConfig{
			EmpresaID: empresaID, BRLCentavosPorVJC: rate, CreditoInicial: ledgerdomain.Quantia(initial),
		})
		if err != nil {
			log.Fatalf("configurar serviço financeiro: %v", err)
		}
		busca.Coordenador.Financeiro = financeiro
		log.Printf("ledger Fabric habilitado; conversao: %d centavos BRL por VJC; cofre=%s", rate, vaultPath)
	}

	// Recupera coordenacoes pendentes do arquivo JSON e continua tentando
	// entregar decisoes duraveis enquanto os peers estiverem indisponiveis.
	ctx, cancelar := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer cancelar()
	var recuperacaoWG sync.WaitGroup
	recuperacaoWG.Add(2)
	go func() {
		defer recuperacaoWG.Done()
		executarRecuperacao(ctx, busca.Coordenador)
	}()
	go func() {
		defer recuperacaoWG.Done()
		executarSincronizacaoReputacao(ctx, servicoReputacao)
	}()

	// Inicia as duas interfaces. A rotina de recuperacao e independente dos
	// listeners: falhas temporarias nos peers nao impedem a API/TCP de subir.
	erros := make(chan error, 2)
	go func() {
		log.Printf("empresa=%s; API REST escutando em %s", empresaID, enderecoREST)
		erros <- api.IniciarComPeersEReputacaoContext(ctx, enderecoREST, empresaID, repo, peers, registrosReputacao)
	}()
	go func() {
		log.Printf("empresa=%s; servidor TCP escutando em %s", empresaID, enderecoTCP)
		erros <- rede.IniciarComBuscaEFinanceiroEReputacaoContext(ctx, enderecoTCP, repo, busca, financeiro, servicoReputacao)
	}()

	var erroServidor error
	recebidos := 0
	select {
	case <-ctx.Done():
		log.Printf("empresa=%s; encerramento solicitado; aguardando os listeners", empresaID)
	case err := <-erros:
		recebidos++
		if err != nil {
			erroServidor = err
		} else {
			erroServidor = fmt.Errorf("um listener encerrou inesperadamente sem erro")
		}
		cancelar()
	}

	for recebidos < 2 {
		err := <-erros
		recebidos++
		if err != nil {
			if erroServidor == nil {
				erroServidor = err
			} else {
				log.Printf("erro adicional durante encerramento: %v", err)
			}
		}
	}
	recuperacaoWG.Wait()
	if erroServidor != nil {
		log.Fatalf("servidor encerrado por erro: %v", erroServidor)
	}
	log.Printf("empresa=%s; listeners e recuperacao encerrados", empresaID)
}

// executarRecuperacao tenta imediatamente recuperar o log local e repete a
// operacao periodicamente. A decisao duravel nunca e alterada durante retry.
func executarRecuperacao(ctx context.Context, coordenador *consorcio.Coordenador) {
	const intervalo = 5 * time.Second
	ticker := time.NewTicker(intervalo)
	defer ticker.Stop()

	tentar := func() {
		ctxTentativa, cancelar := context.WithTimeout(ctx, 12*time.Second)
		defer cancelar()
		if err := coordenador.RecuperarPendentes(ctxTentativa); err != nil {
			log.Printf("recuperacao de transacoes pendentes: %v", err)
		}
	}

	tentar()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			tentar()
		}
	}
}

func envOrDefaultServer(key, fallback string) string {
	if value := strings.TrimSpace(os.Getenv(key)); value != "" {
		return value
	}
	return fallback
}

// carregarPeers interpreta:
//
// empresa-b=http://servidor-b:8085,empresa-c=http://servidor-c:8085
//
// Cada empresa deve informar somente as outras empresas, nunca a si propria.
func carregarPeers(empresaLocal, configuracao string) ([]consorcio.Peer, error) {
	configuracao = strings.TrimSpace(configuracao)
	if configuracao == "" {
		return nil, nil
	}

	itens := strings.Split(configuracao, ",")
	peers := make([]consorcio.Peer, 0, len(itens))
	ids := make(map[string]bool)

	for _, item := range itens {
		partes := strings.SplitN(strings.TrimSpace(item), "=", 2)
		if len(partes) != 2 {
			return nil, fmt.Errorf(
				"entrada %q deve seguir o formato empresa=url",
				item,
			)
		}

		id := strings.TrimSpace(partes[0])
		endereco := strings.TrimRight(strings.TrimSpace(partes[1]), "/")

		if id == "" || endereco == "" {
			return nil, fmt.Errorf("empresa e URL nao podem ser vazias: %q", item)
		}

		if id == empresaLocal {
			return nil, fmt.Errorf(
				"a empresa %q nao deve aparecer na lista de parceiras",
				id,
			)
		}

		if ids[id] {
			return nil, fmt.Errorf("empresa parceira duplicada: %q", id)
		}

		u, err := url.ParseRequestURI(endereco)
		if err != nil || u.Host == "" || (u.Scheme != "http" && u.Scheme != "https") {
			return nil, fmt.Errorf("URL invalida para %q: %q", id, endereco)
		}

		ids[id] = true
		peers = append(peers, consorcio.Peer{
			EmpresaID: id,
			URL:       endereco,
		})
	}

	return peers, nil
}

func executarSincronizacaoReputacao(ctx context.Context, servico *reputacao.Federado) {
	const intervalo = 10 * time.Second
	ticker := time.NewTicker(intervalo)
	defer ticker.Stop()
	tentar := func() {
		ctxTentativa, cancelar := context.WithTimeout(ctx, 8*time.Second)
		defer cancelar()
		for _, aviso := range servico.Sincronizar(ctxTentativa) {
			log.Printf("sincronização de reputação: %s", aviso)
		}
	}
	tentar()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			tentar()
		}
	}
}
