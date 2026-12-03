package fabric

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"

	ledgerdomain "vaijunto/internal/ledger"
)

type fakeGateway struct {
	submitResult  []byte
	submitErr     error
	evaluations   map[string][]byte
	evaluateErr   map[string]error
	definitiveErr bool
	calls         []string
}

func (f *fakeGateway) SubmitTransaction(_ context.Context, function string, args ...string) ([]byte, error) {
	f.calls = append(f.calls, "submit:"+function)
	return f.submitResult, f.submitErr
}
func (f *fakeGateway) IsDefinitiveFailure(error) bool { return f.definitiveErr }
func (f *fakeGateway) EvaluateTransaction(_ context.Context, function string, args ...string) ([]byte, error) {
	f.calls = append(f.calls, "evaluate:"+function)
	key := function
	if len(args) > 0 {
		key += ":" + args[0]
	}
	if err := f.evaluateErr[key]; err != nil {
		return nil, err
	}
	data, ok := f.evaluations[key]
	if !ok {
		return nil, errors.New("registro não encontrado")
	}
	return data, nil
}
func operationJSON(id string) []byte {
	b, _ := json.Marshal(operationWire{IDOperacao: id, Tipo: "create_escrow", Estado: "CONFIRMADA", TxID: "tx-123", ConfirmadoEm: time.Date(2026, 12, 3, 12, 0, 0, 0, time.UTC).Format(time.RFC3339Nano)})
	return b
}

func TestFabricLedgerBloqueioValidaSomaDasPernas(t *testing.T) {
	fake := &fakeGateway{}
	adapter, _ := NewFabricLedger(fake)
	_, err := adapter.BloquearReserva(context.Background(), ledgerdomain.BloqueioReserva{
		IDOperacao: "op-1", IDReserva: "res-1", ValorTotal: 100,
		Pernas:      []ledgerdomain.PernaFinanceira{{IDTrecho: "t1", EmpresaID: "A", CarteiraMotorista: "vjc_a", Valor: 60}},
		Autorizacao: ledgerdomain.AutorizacaoUsuario{Carteira: "vjc_passageiro", Assinatura: make([]byte, 64)},
	})
	if err == nil || !strings.Contains(err.Error(), "difere do total") {
		t.Fatalf("esperava rejeição da soma; obtido %v", err)
	}
	if len(fake.calls) != 0 {
		t.Fatalf("operação inválida chegou ao Gateway: %v", fake.calls)
	}
}

func TestFabricLedgerRecuperaCommitPeloIDIdempotente(t *testing.T) {
	fake := &fakeGateway{
		submitErr:   errors.New("timeout aguardando status de commit"),
		evaluations: map[string][]byte{"GetOperation:op-42": operationJSON("op-42")},
		evaluateErr: map[string]error{},
	}
	adapter, _ := NewFabricLedger(fake)
	receipt, err := adapter.submitOperation(context.Background(), "op-42", "Transfer", "op-42")
	if err != nil {
		t.Fatalf("a operação existente deveria resolver o timeout: %v", err)
	}
	if receipt.TxID != "tx-123" || receipt.IDOperacao != "op-42" {
		t.Fatalf("recibo inesperado: %+v", receipt)
	}
}

func TestFabricLedgerSinalizaResultadoDesconhecido(t *testing.T) {
	fake := &fakeGateway{submitErr: errors.New("gateway indisponível"), evaluations: map[string][]byte{}, evaluateErr: map[string]error{"GetOperation:op-unknown": errors.New("consulta indisponível")}}
	adapter, _ := NewFabricLedger(fake)
	_, err := adapter.submitOperation(context.Background(), "op-unknown", "Transfer", "op-unknown")
	var unknown *CommitDesconhecidoError
	if !errors.As(err, &unknown) {
		t.Fatalf("esperava CommitDesconhecidoError; obtido %T: %v", err, err)
	}
}

func TestFabricLedgerConsultaSaldo(t *testing.T) {
	fake := &fakeGateway{evaluations: map[string][]byte{"GetBalance:vjc_1": []byte("disponivel=1250 bloqueado=250")}, evaluateErr: map[string]error{}}
	adapter, _ := NewFabricLedger(fake)
	balance, err := adapter.ConsultarSaldo(context.Background(), "vjc_1")
	if err != nil {
		t.Fatal(err)
	}
	if balance.Disponivel != 1250 || balance.Bloqueado != 250 {
		t.Fatalf("saldo inesperado: %+v", balance)
	}
}

func TestFabricLedgerReturnsDefinitiveFailure(t *testing.T) {
	definitive := errors.New("transação inválida pelo chaincode")
	fake := &fakeGateway{submitErr: definitive, definitiveErr: true, evaluations: map[string][]byte{}, evaluateErr: map[string]error{}}
	adapter, _ := NewFabricLedger(fake)
	_, err := adapter.submitOperation(context.Background(), "op-invalid", "Transfer", "op-invalid")
	if !errors.Is(err, definitive) {
		t.Fatalf("esperava rejeição definitiva, obtido: %v", err)
	}
	if len(fake.calls) != 1 || fake.calls[0] != "submit:Transfer" {
		t.Fatalf("falha definitiva não deveria iniciar consulta de recuperação: %v", fake.calls)
	}
}

func TestFabricLedgerTranslatesMissingOperationToSentinel(t *testing.T) {
	fake := &fakeGateway{
		evaluations: map[string][]byte{},
		evaluateErr: map[string]error{
			"GetOperation:op-missing": errors.New("registro op:op-missing não encontrado"),
		},
	}
	adapter, _ := NewFabricLedger(fake)
	_, err := adapter.ConsultarOperacao(context.Background(), "op-missing")
	if !errors.Is(err, ledgerdomain.ErrRegistroNaoEncontrado) {
		t.Fatalf("esperava ErrRegistroNaoEncontrado; obtido %v", err)
	}
}
