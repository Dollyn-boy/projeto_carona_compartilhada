//go:build fabric

package fabric

import (
	"context"
	"encoding/hex"
	"encoding/json"
	"os"
	"strconv"
	"testing"
	"time"

	ledgerdomain "vaijunto/internal/ledger"
)

func TestFabricLedgerIntegration(t *testing.T) {
	if os.Getenv("VAIJUNTO_LEDGER_INTEGRATION") != "1" {
		t.Skip("defina VAIJUNTO_LEDGER_INTEGRATION=1 para testar a rede Fabric")
	}
	cfg, err := ConfigFromEnv()
	if err != nil {
		t.Fatal(err)
	}
	client, err := NewClient(cfg)
	if err != nil {
		t.Fatalf("conexão com Fabric: %v", err)
	}
	t.Cleanup(func() {
		if err := client.Close(); err != nil {
			t.Errorf("fechar Gateway: %v", err)
		}
	})
	adapter, err := NewFabricLedger(client)
	if err != nil {
		t.Fatal(err)
	}
	suffix := strconv.FormatInt(time.Now().UnixNano(), 10)

	newWallet := func(label string) (string, *ledgerdomain.Signer) {
		t.Helper()
		publicHex, privateHex, err := ledgerdomain.GenerateWalletKeyPair()
		if err != nil {
			t.Fatal(err)
		}
		signer, err := ledgerdomain.NewSignerFromHex(privateHex)
		if err != nil {
			t.Fatal(err)
		}
		publicKey, _ := hex.DecodeString(publicHex)
		proofHex, err := signer.SignRegisterWallet()
		if err != nil {
			t.Fatal(err)
		}
		proof, _ := hex.DecodeString(proofHex)
		wallet, receipt, err := adapter.RegistrarCarteira(context.Background(), ledgerdomain.CadastroCarteira{ChavePublica: publicKey, AssinaturaPosse: proof})
		if err != nil {
			t.Fatalf("registrar carteira %s: %v", label, err)
		}
		if wallet.Endereco == "" || receipt.TxID == "" {
			t.Fatalf("registro incompleto para %s: wallet=%+v receipt=%+v", label, wallet, receipt)
		}
		t.Logf("%s: %s", label, wallet.Endereco)
		return wallet.Endereco, signer
	}
	passenger, passengerSigner := newWallet("passageiro")
	driverA, driverASigner := newWallet("motorista-A")
	driverB, driverBSigner := newWallet("motorista-B")

	if _, err := client.SubmitTransaction(context.Background(), "Mint", "mint-"+suffix, passenger, "30000"); err != nil {
		t.Fatalf("Mint administrativo: %v", err)
	}
	ctx := context.Background()
	balance, err := adapter.ConsultarSaldo(ctx, passenger)
	if err != nil {
		t.Fatal(err)
	}
	if balance.Disponivel != 30000 || balance.Bloqueado != 0 {
		t.Fatalf("saldo inicial: %+v", balance)
	}

	// 1) Reserva com duas pernas: nenhuma delas recebe antes de sua conclusão.
	legs := []ledgerdomain.PernaFinanceira{
		{IDTrecho: "trecho-A-" + suffix, EmpresaID: "empresa-a", CarteiraMotorista: driverA, Valor: 6000},
		{IDTrecho: "trecho-B-" + suffix, EmpresaID: "empresa-b", CarteiraMotorista: driverB, Valor: 4000},
	}
	nonce, err := getNonce(ctx, client, passenger)
	if err != nil {
		t.Fatal(err)
	}
	reserveID := "reserva-liquidacao-" + suffix
	createID := "op-criar-" + suffix
	signature, err := passengerSigner.SignCreateEscrow(createID, reserveID, passenger, 10000, legs, nonce)
	if err != nil {
		t.Fatal(err)
	}
	sigBytes, _ := hex.DecodeString(signature)
	receipt, err := adapter.BloquearReserva(ctx, ledgerdomain.BloqueioReserva{IDOperacao: createID, IDReserva: reserveID, ValorTotal: 10000, Pernas: legs, Autorizacao: ledgerdomain.AutorizacaoUsuario{Carteira: passenger, Nonce: nonce, Assinatura: sigBytes}})
	if err != nil {
		t.Fatalf("bloquear reserva: %v", err)
	}
	if receipt.TxID == "" {
		t.Fatalf("bloqueio sem TxID: %+v", receipt)
	}

	balance, err = adapter.ConsultarSaldo(ctx, passenger)
	if err != nil {
		t.Fatal(err)
	}
	if balance.Disponivel != 20000 || balance.Bloqueado != 10000 {
		t.Fatalf("saldo após bloqueio: %+v", balance)
	}
	balanceA, _ := adapter.ConsultarSaldo(ctx, driverA)
	balanceB, _ := adapter.ConsultarSaldo(ctx, driverB)
	if balanceA.Disponivel != 0 || balanceB.Disponivel != 0 {
		t.Fatal("motorista recebeu antes de concluir seu trecho")
	}

	// Uma carteira que não é a pagadora tenta confirmar: o chaincode deve rejeitar.
	nonceB, err := getNonce(ctx, client, driverB)
	if err != nil {
		t.Fatal(err)
	}
	wrongID := "op-passageiro-incorreto-" + suffix
	wrongSig, err := driverBSigner.SignCompleteEscrowLeg(wrongID, reserveID, legs[0].IDTrecho, driverB, nonceB)
	if err != nil {
		t.Fatal(err)
	}
	_, wrongErr := client.SubmitTransaction(ctx, "CompleteEscrowLeg", wrongID, reserveID, legs[0].IDTrecho, driverB, strconv.FormatUint(nonceB, 10), wrongSig)
	if wrongErr == nil {
		t.Fatal("chaincode aceitou confirmação por carteira que não é a passageira")
	}

	// O passageiro confirma a perna A; nenhum motorista recebe enquanto houver trecho pendente.
	nonce, err = getNonce(ctx, client, passenger)
	if err != nil {
		t.Fatal(err)
	}
	completeA := "op-concluir-A-" + suffix
	sigA, err := passengerSigner.SignCompleteEscrowLeg(completeA, reserveID, legs[0].IDTrecho, passenger, nonce)
	if err != nil {
		t.Fatal(err)
	}
	sigABytes, _ := hex.DecodeString(sigA)
	confirmA, err := adapter.ConfirmarTrechoConcluido(ctx, ledgerdomain.ConfirmacaoTrecho{IDOperacao: completeA, IDReserva: reserveID, IDTrecho: legs[0].IDTrecho, Autorizacao: ledgerdomain.AutorizacaoUsuario{Carteira: passenger, Nonce: nonce, Assinatura: sigABytes}})
	if err != nil {
		t.Fatalf("confirmar trecho A: %v", err)
	}
	// Reenviar a mesma requisição com ID/nonce/assinatura idênticos deve retornar o recibo original.
	retryA, err := adapter.ConfirmarTrechoConcluido(ctx, ledgerdomain.ConfirmacaoTrecho{IDOperacao: completeA, IDReserva: reserveID, IDTrecho: legs[0].IDTrecho, Autorizacao: ledgerdomain.AutorizacaoUsuario{Carteira: passenger, Nonce: nonce, Assinatura: sigABytes}})
	if err != nil {
		t.Fatalf("retry idempotente do trecho A: %v", err)
	}
	if retryA.TxID != confirmA.TxID {
		t.Fatalf("retry gerou outro TxID: %s / %s", confirmA.TxID, retryA.TxID)
	}
	// O mesmo ID não pode ser reaproveitado com outro trecho, mesmo com nova assinatura.
	changedPayloadSignature, err := passengerSigner.SignCompleteEscrowLeg(completeA, reserveID, legs[1].IDTrecho, passenger, nonce)
	if err != nil {
		t.Fatal(err)
	}
	_, changedPayloadErr := client.SubmitTransaction(ctx, "CompleteEscrowLeg", completeA, reserveID, legs[1].IDTrecho, passenger, strconv.FormatUint(nonce, 10), changedPayloadSignature)
	if changedPayloadErr == nil {
		t.Fatal("chaincode aceitou reutilização do ID com payload diferente")
	}
	balanceA, _ = adapter.ConsultarSaldo(ctx, driverA)
	balanceB, _ = adapter.ConsultarSaldo(ctx, driverB)
	if balanceA.Disponivel != 0 || balanceB.Disponivel != 0 {
		t.Fatalf("houve pagamento antes da liquidação conjunta: A=%+v B=%+v", balanceA, balanceB)
	}
	escrow, err := adapter.ConsultarEscrow(ctx, reserveID)
	if err != nil {
		t.Fatal(err)
	}
	if escrow.Restante != 10000 || escrow.Estado != "PARTIALLY_CONFIRMED" {
		t.Fatalf("escrow deve continuar integralmente bloqueado: %+v", escrow)
	}

	// O mesmo passageiro confirma a segunda perna com seu nonce atualizado.
	nonce, err = getNonce(ctx, client, passenger)
	if err != nil {
		t.Fatal(err)
	}
	completeB := "op-concluir-B-" + suffix
	sigB, err := passengerSigner.SignCompleteEscrowLeg(completeB, reserveID, legs[1].IDTrecho, passenger, nonce)
	if err != nil {
		t.Fatal(err)
	}
	sigBBytes, _ := hex.DecodeString(sigB)
	if _, err := adapter.ConfirmarTrechoConcluido(ctx, ledgerdomain.ConfirmacaoTrecho{IDOperacao: completeB, IDReserva: reserveID, IDTrecho: legs[1].IDTrecho, Autorizacao: ledgerdomain.AutorizacaoUsuario{Carteira: passenger, Nonce: nonce, Assinatura: sigBBytes}}); err != nil {
		t.Fatalf("confirmar trecho B: %v", err)
	}
	escrow, err = adapter.ConsultarEscrow(ctx, reserveID)
	if err != nil {
		t.Fatal(err)
	}
	if escrow.Estado != "SETTLED" || escrow.Restante != 0 {
		t.Fatalf("escrow final incorreto: %+v", escrow)
	}
	balanceA, _ = adapter.ConsultarSaldo(ctx, driverA)
	balanceB, _ = adapter.ConsultarSaldo(ctx, driverB)
	if balanceA.Disponivel != 6000 || balanceB.Disponivel != 4000 {
		t.Fatalf("liquidação conjunta não pagou todas as pernas: A=%+v B=%+v", balanceA, balanceB)
	}
	for _, leg := range escrow.Pernas {
		if !leg.Liquidada || leg.PagamentoTxID == "" {
			t.Fatalf("perna sem liquidação conjunta registrada: %+v", leg)
		}
	}
	if escrow.Pernas[0].PagamentoTxID != escrow.Pernas[1].PagamentoTxID {
		t.Fatal("as pernas não foram liquidadas na mesma transação Fabric")
	}

	// 2) Cancelamento depois de uma confirmação parcial: nenhum motorista
	// recebe; todo o escrow é devolvido ao passageiro, sem multa ou retenção.
	cancelLegs := []ledgerdomain.PernaFinanceira{
		{IDTrecho: "trecho-cancelado-A-" + suffix, EmpresaID: "empresa-a", CarteiraMotorista: driverA, Valor: 2000},
		{IDTrecho: "trecho-cancelado-B-" + suffix, EmpresaID: "empresa-b", CarteiraMotorista: driverB, Valor: 3000},
	}
	nonce, err = getNonce(ctx, client, passenger)
	if err != nil {
		t.Fatal(err)
	}
	cancelReserveID := "reserva-cancelada-" + suffix
	cancelCreateID := "op-criar-cancelada-" + suffix
	cancelCreateSig, err := passengerSigner.SignCreateEscrow(cancelCreateID, cancelReserveID, passenger, 5000, cancelLegs, nonce)
	if err != nil {
		t.Fatal(err)
	}
	cancelCreateSigBytes, _ := hex.DecodeString(cancelCreateSig)
	if _, err := adapter.BloquearReserva(ctx, ledgerdomain.BloqueioReserva{IDOperacao: cancelCreateID, IDReserva: cancelReserveID, ValorTotal: 5000, Pernas: cancelLegs, Autorizacao: ledgerdomain.AutorizacaoUsuario{Carteira: passenger, Nonce: nonce, Assinatura: cancelCreateSigBytes}}); err != nil {
		t.Fatalf("criar escrow cancelável: %v", err)
	}

	nonce, err = getNonce(ctx, client, passenger)
	if err != nil {
		t.Fatal(err)
	}
	cancelCompleteID := "op-concluir-cancel-A-" + suffix
	cancelCompleteSig, err := passengerSigner.SignCompleteEscrowLeg(cancelCompleteID, cancelReserveID, cancelLegs[0].IDTrecho, passenger, nonce)
	if err != nil {
		t.Fatal(err)
	}
	cancelCompleteSigBytes, _ := hex.DecodeString(cancelCompleteSig)
	if _, err := adapter.ConfirmarTrechoConcluido(ctx, ledgerdomain.ConfirmacaoTrecho{IDOperacao: cancelCompleteID, IDReserva: cancelReserveID, IDTrecho: cancelLegs[0].IDTrecho, Autorizacao: ledgerdomain.AutorizacaoUsuario{Carteira: passenger, Nonce: nonce, Assinatura: cancelCompleteSigBytes}}); err != nil {
		t.Fatalf("concluir primeiro trecho antes de cancelar: %v", err)
	}

	nonce, err = getNonce(ctx, client, passenger)
	if err != nil {
		t.Fatal(err)
	}
	refundID := "op-reembolso-" + suffix
	refundSignature, err := passengerSigner.SignRefundEscrow(refundID, cancelReserveID, passenger, nonce)
	if err != nil {
		t.Fatal(err)
	}
	refundBytes, _ := hex.DecodeString(refundSignature)
	refundReceipt, err := adapter.CancelarReserva(ctx, ledgerdomain.CancelamentoReserva{IDOperacao: refundID, IDReserva: cancelReserveID, Autorizacao: ledgerdomain.AutorizacaoUsuario{Carteira: passenger, Nonce: nonce, Assinatura: refundBytes}})
	if err != nil {
		t.Fatalf("reembolsar restante: %v", err)
	}
	refundRetry, err := adapter.CancelarReserva(ctx, ledgerdomain.CancelamentoReserva{IDOperacao: refundID, IDReserva: cancelReserveID, Autorizacao: ledgerdomain.AutorizacaoUsuario{Carteira: passenger, Nonce: nonce, Assinatura: refundBytes}})
	if err != nil {
		t.Fatalf("retry de reembolso: %v", err)
	}
	if refundRetry.TxID != refundReceipt.TxID {
		t.Fatal("reembolso repetido não foi idempotente")
	}
	cancelled, err := adapter.ConsultarEscrow(ctx, cancelReserveID)
	if err != nil {
		t.Fatal(err)
	}
	if cancelled.Estado != "CANCELLED" || cancelled.Restante != 0 || cancelled.Reembolsado != 5000 {
		t.Fatalf("cancelamento não devolveu todo o valor ainda bloqueado: %+v", cancelled)
	}
	balance, err = adapter.ConsultarSaldo(ctx, passenger)
	if err != nil {
		t.Fatal(err)
	}
	if balance.Disponivel != 20000 || balance.Bloqueado != 0 {
		t.Fatalf("saldo do passageiro após reembolso: %+v; esperado disponível=20000 e bloqueado=0", balance)
	}
	balanceA, err = adapter.ConsultarSaldo(ctx, driverA)
	if err != nil {
		t.Fatal(err)
	}
	balanceB, err = adapter.ConsultarSaldo(ctx, driverB)
	if err != nil {
		t.Fatal(err)
	}
	if balanceA.Disponivel != 6000 || balanceB.Disponivel != 4000 {
		t.Fatalf("cancelamento pagou trecho parcialmente confirmado: A=%+v B=%+v", balanceA, balanceB)
	}

	// 3) Transferência comum assinada, com nonce e idempotência.
	transferNonce, err := getNonce(ctx, client, driverA)
	if err != nil {
		t.Fatal(err)
	}
	transferID := "op-transferencia-A-B-" + suffix
	transferSignature, err := driverASigner.SignTransfer(transferID, driverA, driverB, 500, transferNonce)
	if err != nil {
		t.Fatal(err)
	}
	transferBytes, _ := hex.DecodeString(transferSignature)
	transferRequest := ledgerdomain.Transferencia{
		IDOperacao: transferID,
		Destino:    driverB,
		Valor:      500,
		Autorizacao: ledgerdomain.AutorizacaoUsuario{
			Carteira: driverA, Nonce: transferNonce, Assinatura: transferBytes,
		},
	}
	transferReceipt, err := adapter.Transferir(ctx, transferRequest)
	if err != nil {
		t.Fatalf("transferência assinada: %v", err)
	}
	transferRetry, err := adapter.Transferir(ctx, transferRequest)
	if err != nil {
		t.Fatalf("retry idempotente da transferência: %v", err)
	}
	if transferReceipt.TxID == "" || transferRetry.TxID != transferReceipt.TxID {
		t.Fatalf("recibo de transferência inconsistente: primeiro=%+v retry=%+v", transferReceipt, transferRetry)
	}
	balanceA, err = adapter.ConsultarSaldo(ctx, driverA)
	if err != nil {
		t.Fatal(err)
	}
	balanceB, err = adapter.ConsultarSaldo(ctx, driverB)
	if err != nil {
		t.Fatal(err)
	}
	if balanceA.Disponivel != 7500 || balanceB.Disponivel != 4500 {
		t.Fatalf("saldos após transferência incorretos: A=%+v B=%+v", balanceA, balanceB)
	}
	history, err := adapter.ConsultarHistorico(ctx, ledgerdomain.ConsultaHistorico{Carteira: driverA, Limite: 20})
	if err != nil {
		t.Fatalf("consultar histórico: %v", err)
	}
	if len(history) == 0 {
		t.Fatal("histórico da carteira deveria conter versões")
	}

	t.Log("MVP Fabric validado: cadastro PoP, Mint de laboratório, transferência assinada, escrow multi-perna, liquidação conjunta, idempotência, reembolso e histórico")
}

func getNonce(ctx context.Context, client GatewayClient, address string) (uint64, error) {
	data, err := client.EvaluateTransaction(ctx, "GetNextNonce", address)
	if err != nil {
		return 0, err
	}
	return strconv.ParseUint(string(data), 10, 64)
}
