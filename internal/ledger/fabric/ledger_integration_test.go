package fabric

import (
	"fmt"
	"os"
	"testing"
	"time"

	domain "vaijunto/internal/ledger"
)

func TestFabricLedgerIntegration(t *testing.T) {
	if os.Getenv("VAIJUNTO_LEDGER_INTEGRATION") != "1" {
		t.Skip("defina VAIJUNTO_LEDGER_INTEGRATION=1 para testar a rede Fabric")
	}

	cfg, err := ConfigFromEnv()
	if err != nil {
		t.Fatalf("erro ao carregar configuração: %v", err)
	}

	client, err := New(cfg)
	if err != nil {
		t.Fatalf("erro ao conectar ao Fabric: %v", err)
	}
	t.Cleanup(func() {
		if err := client.Close(); err != nil {
			t.Errorf("erro ao fechar Gateway: %v", err)
		}
	})

	suffix := fmt.Sprintf("%d", time.Now().UnixNano())

	createTestWallet := func(name string) (string, *Signer) {
		t.Helper()

		publicKey, privateKey, err := GenerateWalletKeyPair()
		if err != nil {
			t.Fatalf("erro ao gerar chave de %s: %v", name, err)
		}

		signer, err := NewSignerFromHex(privateKey)
		if err != nil {
			t.Fatalf("erro ao criar signer de %s: %v", name, err)
		}

		address, err := client.CreateWallet(publicKey)
		if err != nil {
			t.Fatalf("erro ao criar carteira de %s: %v", name, err)
		}

		wallet, err := client.GetWallet(address)
		if err != nil {
			t.Fatalf("erro ao consultar carteira de %s: %v", name, err)
		}
		if wallet.Address != address {
			t.Fatalf("endereço retornado não corresponde ao cadastro de %s", name)
		}

		t.Logf("%s: carteira criada: %s", name, address)
		return address, signer
	}

	getBalance := func(address string) *Balance {
		t.Helper()

		balance, err := client.GetBalance(address)
		if err != nil {
			t.Fatalf("erro ao consultar saldo de %s: %v", address, err)
		}

		return balance
	}

	getNonce := func(address string) uint64 {
		t.Helper()
		nonce, err := client.GetNextNonce(address)
		if err != nil {
			t.Fatalf("erro ao consultar nonce de %s: %v", address, err)
		}
		return nonce
	}

	createEscrow := func(
		operationID string,
		reservationID string,
		passenger string,
		signer *Signer,
		legs []domain.PernaFinanceira,
		total domain.Quantia,
	) OperationResult {
		t.Helper()

		req := domain.BloqueioReserva{
			IDOperacao: operationID,
			IDReserva:  reservationID,
			ValorTotal: total,
			Pernas:     legs,
			Autorizacao: domain.AutorizacaoUsuario{
				Carteira: passenger,
				Nonce:    getNonce(passenger),
			},
		}

		signature, err := signer.SignCreateEscrow(req)
		if err != nil {
			t.Fatalf("erro ao assinar criação do escrow: %v", err)
		}
		req.Autorizacao.Assinatura = signature

		result, err := client.CreateEscrow(req)
		if err != nil {
			t.Fatalf("erro ao criar escrow %s: %v", reservationID, err)
		}
		if result.IDOperacao != operationID || result.TxID == "" {
			t.Fatalf("recibo de criação inválido: %+v", result)
		}
		return result
	}

	confirmSegment := func(
		operationID string,
		reservationID string,
		segmentID string,
		passenger string,
		signer *Signer,
	) (domain.ConfirmacaoTrecho, OperationResult) {
		t.Helper()

		req := domain.ConfirmacaoTrecho{
			IDOperacao: operationID,
			IDReserva:  reservationID,
			IDTrecho:   segmentID,
			Autorizacao: domain.AutorizacaoUsuario{
				Carteira: passenger,
				Nonce:    getNonce(passenger),
			},
		}

		signature, err := signer.SignConfirmacaoTrecho(req)
		if err != nil {
			t.Fatalf("erro ao assinar confirmação de %s: %v", segmentID, err)
		}
		req.Autorizacao.Assinatura = signature

		result, err := client.SettleEscrowSegment(req)
		if err != nil {
			t.Fatalf("erro ao liquidar trecho %s: %v", segmentID, err)
		}
		if result.IDOperacao != operationID || result.TxID == "" {
			t.Fatalf("recibo de liquidação inválido: %+v", result)
		}

		return req, result
	}

	// 1. Cria as carteiras de passageiro e motoristas.
	passenger, passengerSigner := createTestWallet("passageiro")
	driverA, _ := createTestWallet("motorista A")
	driverB, _ := createTestWallet("motorista B")

	// 2. Emite créditos para o passageiro.
	if err := client.Mint("mint-"+suffix, passenger, 30000); err != nil {
		t.Fatalf("erro ao emitir créditos: %v", err)
	}

	balance := getBalance(passenger)
	if balance.Available != 30000 || balance.Locked != 0 {
		t.Fatalf(
			"saldo inicial incorreto: disponível=%d bloqueado=%d",
			balance.Available,
			balance.Locked,
		)
	}
	t.Log("emissão de 30000 créditos validada")

	// CENÁRIO A: liquidação integral de um itinerário com três pernas.
	reservationA := "reserva-liquidacao-" + suffix
	legsA := []domain.PernaFinanceira{
		{
			IDTrecho:          "trecho-01",
			EmpresaID:         "empresa-a",
			CarteiraMotorista: driverA,
			Valor:             4000,
		},
		{
			IDTrecho:          "trecho-02",
			EmpresaID:         "empresa-b",
			CarteiraMotorista: driverB,
			Valor:             3000,
		},
		{
			IDTrecho:          "trecho-03",
			EmpresaID:         "empresa-a",
			CarteiraMotorista: driverA,
			Valor:             3000,
		},
	}

	createEscrow(
		"op-criar-"+reservationA,
		reservationA,
		passenger,
		passengerSigner,
		legsA,
		10000,
	)

	balance = getBalance(passenger)
	if balance.Available != 20000 || balance.Locked != 10000 {
		t.Fatalf(
			"saldo incorreto após bloqueio: disponível=%d bloqueado=%d",
			balance.Available,
			balance.Locked,
		)
	}

	escrowA, err := client.GetEscrow(reservationA)
	if err != nil {
		t.Fatalf("erro ao consultar escrow recém-criado: %v", err)
	}
	if escrowA.Remaining != 10000 || escrowA.Status != "LOCKED" || len(escrowA.Legs) != 3 {
		t.Fatalf("estado inicial do escrow incorreto: %+v", escrowA)
	}
	t.Log("bloqueio de 10000 créditos e registro das três pernas validados")

	// 3. Conclui o primeiro trecho: motorista A recebe 4000.
	reqT1, resultT1 := confirmSegment(
		"op-pagar-"+reservationA+"-trecho-01",
		reservationA,
		"trecho-01",
		passenger,
		passengerSigner,
	)

	balanceA := getBalance(driverA)
	balance = getBalance(passenger)
	escrowA, err = client.GetEscrow(reservationA)
	if err != nil {
		t.Fatal(err)
	}
	if balanceA.Available != 4000 || balance.Locked != 6000 || escrowA.Remaining != 6000 {
		t.Fatalf("estado incorreto após T1: motoristaA=%d bloqueado=%d restante=%d",
			balanceA.Available, balance.Locked, escrowA.Remaining)
	}

	// 4. Repete exatamente a mesma operação. Deve retornar o recibo original.
	repeatedT1, err := client.SettleEscrowSegment(reqT1)
	if err != nil {
		t.Fatalf("repetição idempotente de T1 falhou: %v", err)
	}
	if repeatedT1.TxID != resultT1.TxID {
		t.Fatalf("repetição retornou TxID diferente: original=%s repetido=%s",
			resultT1.TxID, repeatedT1.TxID)
	}

	balanceA = getBalance(driverA)
	escrowA, err = client.GetEscrow(reservationA)
	if err != nil {
		t.Fatal(err)
	}
	if balanceA.Available != 4000 || escrowA.Remaining != 6000 || len(escrowA.Outputs) != 1 {
		t.Fatalf("repetição de T1 causou alteração financeira duplicada")
	}
	t.Log("idempotência da confirmação de trecho validada")

	// 5. Conclui T2: motorista B recebe 3000.
	confirmSegment(
		"op-pagar-"+reservationA+"-trecho-02",
		reservationA,
		"trecho-02",
		passenger,
		passengerSigner,
	)

	balanceB := getBalance(driverB)
	balance = getBalance(passenger)
	escrowA, err = client.GetEscrow(reservationA)
	if err != nil {
		t.Fatal(err)
	}
	if balanceB.Available != 3000 || balance.Locked != 3000 || escrowA.Remaining != 3000 {
		t.Fatalf("estado incorreto após T2")
	}

	// 6. Conclui T3: motorista A recebe mais 3000.
	confirmSegment(
		"op-pagar-"+reservationA+"-trecho-03",
		reservationA,
		"trecho-03",
		passenger,
		passengerSigner,
	)

	escrowA, err = client.GetEscrow(reservationA)
	if err != nil {
		t.Fatal(err)
	}
	balance = getBalance(passenger)
	balanceA = getBalance(driverA)
	balanceB = getBalance(driverB)

	if escrowA.Status != "SETTLED" || escrowA.Remaining != 0 {
		t.Fatalf("escrow deveria estar SETTLED: %+v", escrowA)
	}
	if balance.Locked != 0 || balance.Available != 20000 {
		t.Fatalf("saldo final do passageiro após liquidação incorreto")
	}
	if balanceA.Available != 7000 || balanceB.Available != 3000 {
		t.Fatalf("pagamentos finais incorretos: motoristaA=%d motoristaB=%d",
			balanceA.Available, balanceB.Available)
	}
	t.Log("liquidação progressiva de três trechos validada")

	// CENÁRIO B: paga uma perna e cancela; o restante volta ao passageiro.
	reservationB := "reserva-reembolso-" + suffix
	legsB := []domain.PernaFinanceira{
		{
			IDTrecho:          "trecho-04",
			EmpresaID:         "empresa-a",
			CarteiraMotorista: driverA,
			Valor:             2000,
		},
		{
			IDTrecho:          "trecho-05",
			EmpresaID:         "empresa-b",
			CarteiraMotorista: driverB,
			Valor:             3000,
		},
	}

	createEscrow(
		"op-criar-"+reservationB,
		reservationB,
		passenger,
		passengerSigner,
		legsB,
		5000,
	)

	balance = getBalance(passenger)
	if balance.Available != 15000 || balance.Locked != 5000 {
		t.Fatalf("saldo incorreto após segundo bloqueio")
	}

	// Conclui apenas T4. O motorista A recebe 2000.
	confirmSegment(
		"op-pagar-"+reservationB+"-trecho-04",
		reservationB,
		"trecho-04",
		passenger,
		passengerSigner,
	)

	escrowB, err := client.GetEscrow(reservationB)
	if err != nil {
		t.Fatal(err)
	}
	if escrowB.Remaining != 3000 || escrowB.Status != "LOCKED" {
		t.Fatalf("saldo restante incorreto antes do cancelamento: %+v", escrowB)
	}

	// Cancela a reserva. Somente os 3000 ainda bloqueados serão devolvidos.
	cancelReq := domain.CancelamentoReserva{
		IDOperacao:   "op-cancelar-" + reservationB,
		IDReserva:    reservationB,
		CodigoMotivo: "CANCELAMENTO_TESTE",
		Autorizacao: domain.AutorizacaoUsuario{
			Carteira: passenger,
			Nonce:    getNonce(passenger),
		},
	}

	cancelSignature, err := passengerSigner.SignCancelamentoReserva(cancelReq)
	if err != nil {
		t.Fatalf("erro ao assinar cancelamento: %v", err)
	}
	cancelReq.Autorizacao.Assinatura = cancelSignature

	cancelResult, err := client.RefundEscrow(cancelReq)
	if err != nil {
		t.Fatalf("erro ao cancelar e reembolsar: %v", err)
	}
	if cancelResult.IDOperacao != cancelReq.IDOperacao || cancelResult.TxID == "" {
		t.Fatalf("recibo de cancelamento inválido: %+v", cancelResult)
	}

	escrowB, err = client.GetEscrow(reservationB)
	if err != nil {
		t.Fatal(err)
	}
	balance = getBalance(passenger)
	balanceA = getBalance(driverA)
	balanceB = getBalance(driverB)

	if escrowB.Status != "REFUNDED" || escrowB.Remaining != 0 {
		t.Fatalf("escrow deveria estar REFUNDED: %+v", escrowB)
	}
	if balance.Available != 18000 || balance.Locked != 0 {
		t.Fatalf("reembolso do saldo restante incorreto: disponível=%d bloqueado=%d",
			balance.Available, balance.Locked)
	}
	if balanceA.Available != 9000 || balanceB.Available != 3000 {
		t.Fatalf("o reembolso alterou pagamentos anteriores ou distribuiu valor indevido")
	}
	if len(escrowB.Outputs) != 1 || escrowB.Outputs[0].IDTrecho != "trecho-04" {
		t.Fatalf("histórico de pagamentos do escrow reembolsado incorreto: %+v", escrowB.Outputs)
	}
	t.Log("cancelamento com reembolso apenas do saldo restante validado")

	// 7. Preserva também a validação da transferência assinada já existente.
	if err := client.Transfer(
		passengerSigner,
		"transfer-"+suffix,
		passenger,
		driverA,
		2000,
		getNonce(passenger),
	); err != nil {
		t.Fatalf("erro ao executar transferência: %v", err)
	}

	balance = getBalance(passenger)
	balanceA = getBalance(driverA)
	balanceB = getBalance(driverB)

	if balance.Available != 16000 || balance.Locked != 0 {
		t.Fatalf("saldo final incorreto do passageiro: disponível=%d bloqueado=%d",
			balance.Available, balance.Locked)
	}
	if balanceA.Available != 11000 {
		t.Fatalf("saldo final incorreto do motorista A: %d", balanceA.Available)
	}
	if balanceB.Available != 3000 {
		t.Fatalf("saldo final incorreto do motorista B: %d", balanceB.Available)
	}

	t.Log("transferência e saldos finais validados")
}
