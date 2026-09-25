package br

import "strings"

// NormalizeCNPJ devolve o CNPJ sem pontuação, em maiúsculas, e se ele é
// válido. Aceita o CNPJ numérico e o alfanumérico (IN RFB 2.229/2024,
// emitido desde julho de 2026): 12 caracteres [0-9A-Z] e 2 dígitos
// verificadores. Ex.: "11.222.333/0001-81", "12.ABC.345/01DE-35".
func NormalizeCNPJ(s string) (string, bool) {
	d := strings.ToUpper(stripSeparators(s))
	if len(d) != 14 || !isCNPJBase(d[:12]) || !isDigits(d[12:]) || allSame(d) {
		return d, false
	}
	return d, d[12] == cnpjDigit(d[:12]) && d[13] == cnpjDigit(d[:13])
}

func isCNPJBase(s string) bool {
	for _, c := range s {
		if (c < '0' || c > '9') && (c < 'A' || c > 'Z') {
			return false
		}
	}
	return true
}

// cnpjDigit calcula o próximo dígito verificador. Cada caractere vale seu
// código ASCII menos 48 (dígitos 0–9, letras A=17 … Z=42); pesos de 2 a 9,
// da direita para a esquerda, recomeçando em 2; resto < 2 vira 0.
func cnpjDigit(d string) byte {
	sum, weight := 0, 2
	for i := len(d) - 1; i >= 0; i-- {
		sum += int(d[i]-'0') * weight
		weight++
		if weight > 9 {
			weight = 2
		}
	}
	if r := sum % 11; r >= 2 {
		return byte('0' + 11 - r)
	}
	return '0'
}
