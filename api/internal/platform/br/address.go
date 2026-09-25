package br

import (
	"slices"
	"strings"
)

// NormalizeCEP devolve o CEP só com dígitos e se ele tem 8 dígitos.
// Aceita "01310-100" e "01310100".
func NormalizeCEP(s string) (string, bool) {
	d := stripSeparators(s)
	return d, len(d) == 8 && isDigits(d) && d != "00000000"
}

var ufs = []string{
	"AC", "AL", "AM", "AP", "BA", "CE", "DF", "ES", "GO", "MA", "MG", "MS", "MT", "PA",
	"PB", "PE", "PI", "PR", "RJ", "RN", "RO", "RR", "RS", "SC", "SE", "SP", "TO",
}

// NormalizeUF devolve a sigla em maiúsculas e se é uma das 27 UFs.
func NormalizeUF(s string) (string, bool) {
	u := strings.ToUpper(strings.TrimSpace(s))
	return u, slices.Contains(ufs, u)
}
