package money_test

import (
	"testing"

	"github.com/felipedenardo/chameleon-common/pkg/money"
	"github.com/shopspring/decimal"
	"github.com/stretchr/testify/require"
)

func decs(values ...string) []decimal.Decimal {
	out := make([]decimal.Decimal, len(values))
	for i, v := range values {
		out[i] = dec(v)
	}
	return out
}

func requireParts(t *testing.T, got []decimal.Decimal, expected ...string) {
	t.Helper()
	require.Len(t, got, len(expected))
	for i := range expected {
		require.True(t, got[i].Equal(dec(expected[i])), "parte %d: esperava %s, veio %s", i, expected[i], got[i])
	}
}

func TestSplit(t *testing.T) {
	for _, tc := range []struct {
		nome     string
		total    string
		pesos    []string
		esperado []string
	}{
		{"proporcional exato", "30", []string{"10", "20"}, []string{"10", "20"}},
		{"centavo que sobra vai para o maior resto", "10", []string{"1", "2"}, []string{"3.33", "6.67"}},
		{"empate leva quem vem antes", "0.01", []string{"5", "5"}, []string{"0.01", "0"}},
		{"tres partes iguais", "100", []string{"1", "1", "1"}, []string{"33.34", "33.33", "33.33"}},
		{"peso zero nao recebe", "10", []string{"0", "4", "6"}, []string{"0", "4", "6"}},
		{"peso negativo conta como zero", "10", []string{"-5", "4", "6"}, []string{"0", "4", "6"}},
		{"sem peso positivo todas zero", "10", []string{"0", "0"}, []string{"0", "0"}},
		{"total zero", "0", []string{"3", "7"}, []string{"0", "0"}},
		{"total negativo sai negativo", "-10", []string{"1", "2"}, []string{"-3.33", "-6.67"}},
		{"total arredonda meio para cima", "10.005", []string{"1", "1"}, []string{"5.01", "5"}},
		{"nenhuma parte passa do peso", "0.05", []string{"0.01", "0.01", "0.03"}, []string{"0.01", "0.01", "0.03"}},
		{"sem partes", "10", nil, nil},
	} {
		t.Run(tc.nome, func(t *testing.T) {
			requireParts(t, money.Split(dec(tc.total), decs(tc.pesos...)), tc.esperado...)
		})
	}
}

// A soma das partes é o total em qualquer combinação, inclusive com valor alto
// o bastante para total vezes peso estourar int64 em centavos.
func TestSplit_SomaEOTotal(t *testing.T) {
	for _, tc := range []struct {
		total string
		pesos []string
	}{
		{"1234.56", []string{"0.07", "13.13", "999.99", "1", "0.01"}},
		{"0.99", []string{"1", "1", "1", "1", "1", "1", "1"}},
		{"98765432109.87", []string{"12345678901.23", "98765432109.87", "0.01"}},
	} {
		sum := decimal.Zero
		for _, part := range money.Split(dec(tc.total), decs(tc.pesos...)) {
			require.False(t, part.IsNegative())
			sum = sum.Add(part)
		}
		require.True(t, sum.Equal(dec(tc.total)), "esperava %s, veio %s", tc.total, sum)
	}
}
