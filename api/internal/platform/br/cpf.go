package br

// NormalizeCPF devolve o CPF só com dígitos e se ele é válido (tamanho e
// dígitos verificadores). Aceita "529.982.247-25" e "52998224725".
func NormalizeCPF(s string) (string, bool) {
	d := stripSeparators(s)
	if len(d) != 11 || !isDigits(d) || allSame(d) {
		return d, false
	}
	return d, d[9] == cpfDigit(d[:9]) && d[10] == cpfDigit(d[:10])
}

// cpfDigit calcula o próximo dígito verificador: pesos decrescentes a partir
// de len+1 até 2, resto de (soma*10)/11, com 10 virando 0.
func cpfDigit(d string) byte {
	sum, weight := 0, len(d)+1
	for i := range len(d) {
		sum += int(d[i]-'0') * weight
		weight--
	}
	return byte('0' + sum*10%11%10)
}
