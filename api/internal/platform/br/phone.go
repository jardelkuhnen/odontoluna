package br

import (
	"slices"
	"strings"
)

// DDDs em uso no Brasil (Anatel).
var ddds = []string{
	"11", "12", "13", "14", "15", "16", "17", "18", "19",
	"21", "22", "24", "27", "28",
	"31", "32", "33", "34", "35", "37", "38",
	"41", "42", "43", "44", "45", "46", "47", "48", "49",
	"51", "53", "54", "55",
	"61", "62", "63", "64", "65", "66", "67", "68", "69",
	"71", "73", "74", "75", "77", "79",
	"81", "82", "83", "84", "85", "86", "87", "88", "89",
	"91", "92", "93", "94", "95", "96", "97", "98", "99",
}

// NormalizePhone devolve o telefone com código do país, só com dígitos
// ("5511987654321", pronto para links do WhatsApp), e se ele é válido: DDD
// em uso e número de celular (9 dígitos, começando por 9) ou fixo (8 dígitos,
// começando de 2 a 5). Aceita "(11) 98765-4321", "11987654321" e
// "+55 11 98765-4321".
func NormalizePhone(s string) (string, bool) {
	d := stripSeparators(s)
	if !isDigits(d) {
		return d, false
	}
	// 10 ou 11 dígitos: nacional; 12 ou 13 começando por 55: com o país.
	if (len(d) == 12 || len(d) == 13) && strings.HasPrefix(d, "55") {
		d = d[2:]
	}
	if len(d) != 10 && len(d) != 11 {
		return d, false
	}
	ddd, number := d[:2], d[2:]
	if !slices.Contains(ddds, ddd) {
		return d, false
	}
	switch len(number) {
	case 9:
		if number[0] != '9' {
			return d, false
		}
	case 8:
		if number[0] < '2' || number[0] > '5' {
			return d, false
		}
	}
	return "55" + d, true
}
