package dominio

import "math"

// maxCentavosPrecisos limita o valor a uma faixa em que float64 consegue
// representar cada centavo inteiro sem perda de precisão.
const maxCentavosPrecisos = int64(1<<53 - 1)

// NormalizarPreco valida um preço não negativo e o arredonda para centavos.
// O retorno bool indica se o valor pode ser representado com segurança.
func NormalizarPreco(preco float64) (float64, bool) {
	if math.IsNaN(preco) || math.IsInf(preco, 0) || preco < 0 || preco > float64(maxCentavosPrecisos)/100 {
		return 0, false
	}
	return math.Round(preco*100) / 100, true
}

// PrecosPorTrecho distribui o preço total da carona igualmente entre todos
// os trechos da rota. Como os valores representam dinheiro, a distribuição
// é feita em centavos inteiros; o último trecho recebe o eventual centavo
// restante. Assim, a soma dos trechos é exatamente o preço total publicado.
func PrecosPorTrecho(precoTotal float64, quantidadeTrechos int) []float64 {
	precoNormalizado, valido := NormalizarPreco(precoTotal)
	if quantidadeTrechos <= 0 || !valido {
		return nil
	}

	// A carona é apresentada em reais com duas casas decimais. Converter para
	// centavos antes de dividir evita que cada trecho carregue frações de
	// centavo e que a soma exibida seja diferente do preço da carona.
	centavosTotais := int64(math.Round(precoNormalizado * 100))
	centavosPorTrecho := centavosTotais / int64(quantidadeTrechos)
	centavosUltimoTrecho := centavosTotais - centavosPorTrecho*int64(quantidadeTrechos-1)

	precos := make([]float64, quantidadeTrechos)
	for i := 0; i < quantidadeTrechos-1; i++ {
		precos[i] = float64(centavosPorTrecho) / 100
	}
	precos[quantidadeTrechos-1] = float64(centavosUltimoTrecho) / 100

	return precos
}

// PrecoTotalItinerario soma os preços dos trechos que compõem o itinerário.
// A soma também ocorre em centavos para evitar erros de acumulação float64.
func PrecoTotalItinerario(itinerario Itinerario) float64 {
	var totalCentavos int64
	for _, trecho := range itinerario.Passos {
		totalCentavos += int64(math.Round(trecho.Preco * 100))
	}
	return float64(totalCentavos) / 100
}

// TrechosDaRotaComPrecos transforma a rota em trechos e distribui o preço
// total igualmente entre eles.
func TrechosDaRotaComPrecos(
	empresaID string,
	idCarona string,
	rota []Cidade,
	precoTotal float64,
) []Trecho {
	trechos := TrechosDaRota(empresaID, idCarona, rota)
	precos := PrecosPorTrecho(precoTotal, len(trechos))
	if len(precos) != len(trechos) {
		return trechos
	}
	for i := range trechos {
		trechos[i].Preco = precos[i]
	}
	return trechos
}
