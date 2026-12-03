package money

import (
	"math/big"
	"sort"

	"github.com/shopspring/decimal"
)

// Split reparte total entre as partes, proporcional ao peso de cada uma, em
// centavos inteiros: a soma das partes é sempre o total (arredondado por
// Round).
//
// Usa o método do maior resto: cada parte leva o piso da sua fatia, e os
// centavos que sobram vão, um a um, para as partes com a maior fração perdida.
// No empate, leva o centavo a parte que vem antes na lista, então o mesmo
// pedido dá sempre o mesmo resultado.
//
// Os pesos também são dinheiro e contam em centavos (arredondados por Round).
// Peso negativo conta como zero. Sem nenhum peso positivo não há como
// repartir, e todas as partes saem zero. Total negativo é repartido como
// positivo, e as partes saem negativas. Quando o total não passa da soma dos
// pesos, nenhuma parte passa do seu peso.
//
// Mora aqui porque a venda (desconto geral e formas de pagamento por linha) e
// o repasse da equipe (o pote) repartem do mesmo jeito: duas cópias do
// mecanismo divergem num centavo mais cedo ou mais tarde.
func Split(total decimal.Decimal, weights []decimal.Decimal) []decimal.Decimal {
	parts := make([]decimal.Decimal, len(weights))
	for i := range parts {
		parts[i] = fromCents(new(big.Int))
	}

	totalCents := toCents(total)
	sign := totalCents.Sign()
	if sign == 0 {
		return parts
	}
	totalCents.Abs(totalCents)

	bases := make([]*big.Int, len(weights))
	sum := new(big.Int)
	for i, weight := range weights {
		bases[i] = toCents(weight)
		if bases[i].Sign() < 0 {
			bases[i].SetInt64(0)
		}
		sum.Add(sum, bases[i])
	}
	if sum.Sign() <= 0 {
		return parts
	}

	shares := make([]*big.Int, len(bases))
	remainders := make([]*big.Int, len(bases))
	given := new(big.Int)
	for i, base := range bases {
		shares[i], remainders[i] = new(big.Int).QuoRem(new(big.Int).Mul(totalCents, base), sum, new(big.Int))
		given.Add(given, shares[i])
	}

	order := make([]int, len(bases))
	for i := range order {
		order[i] = i
	}
	sort.SliceStable(order, func(a, b int) bool { return remainders[order[a]].Cmp(remainders[order[b]]) > 0 })
	// Sobra menos de um centavo por parte, então cada uma recebe no máximo um.
	left := new(big.Int).Sub(totalCents, given).Int64()
	for _, i := range order[:left] {
		shares[i].Add(shares[i], big.NewInt(1))
	}

	for i, share := range shares {
		if sign < 0 {
			share.Neg(share)
		}
		parts[i] = fromCents(share)
	}
	return parts
}

func toCents(value decimal.Decimal) *big.Int {
	return Round(value).Shift(Scale).BigInt()
}

func fromCents(value *big.Int) decimal.Decimal {
	return decimal.NewFromBigInt(value, -Scale)
}
