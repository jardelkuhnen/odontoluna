// Package br tem as regras brasileiras usadas pelo produto (AGENTS.md §1):
// CPF, CNPJ, CEP, telefone, UF, dinheiro em centavos e fuso horário.
// Funções Normalize* aceitam o valor digitado (com ou sem máscara) e devolvem
// o formato guardado no banco, sem pontuação (AGENTS.md §8).
package br

import "strings"

// stripSeparators remove a pontuação de máscaras comuns. Qualquer outro
// caractere fica, para a validação recusar o valor.
var stripSeparators = strings.NewReplacer(".", "", "-", "", "/", "", " ", "", "(", "", ")", "", "+", "").Replace

// Digits tira a pontuação de máscara e diz se sobraram só dígitos (ex.: o
// termo de busca "529.982.247-25" ou "(11) 98765-4321").
func Digits(s string) (string, bool) {
	d := stripSeparators(s)
	return d, isDigits(d)
}

func isDigits(s string) bool {
	for _, c := range s {
		if c < '0' || c > '9' {
			return false
		}
	}
	return s != ""
}

// allSame diz se todos os caracteres são iguais (ex.: 111.111.111-11), o que
// passa no cálculo do dígito verificador mas não é documento real.
func allSame(s string) bool {
	return strings.Count(s, s[:1]) == len(s)
}
