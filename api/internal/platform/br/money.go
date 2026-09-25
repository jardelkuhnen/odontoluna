package br

// Cents é um valor em centavos de real (AGENTS.md §8). Nunca float.
type Cents int64

// Sum soma os valores.
func Sum(values ...Cents) Cents {
	var total Cents
	for _, v := range values {
		total += v
	}
	return total
}

// Percent devolve basisPoints centésimos de por cento do valor (1250 =
// 12,50%), arredondando meio centavo para cima (para longe do zero em valor
// negativo). Ex.: 10% de R$ 19,95 = R$ 2,00. Valores até R$ 9 trilhões.
func (c Cents) Percent(basisPoints int64) Cents {
	const whole = 10_000 // 100,00%
	n := int64(c) * basisPoints
	q, r := n/whole, n%whole
	if r < 0 {
		r = -r
	}
	if 2*r >= whole {
		if n < 0 {
			q--
		} else {
			q++
		}
	}
	return Cents(q)
}
