package br

import (
	"time"
	_ "time/tzdata" // fusos embutidos: a imagem de produção pode não ter /usr/share/zoneinfo
)

// SaoPaulo é o fuso padrão das clínicas (clinics.timezone).
var SaoPaulo = mustLoad("America/Sao_Paulo")

func mustLoad(name string) *time.Location {
	loc, err := time.LoadLocation(name)
	if err != nil {
		panic(err)
	}
	return loc
}

// Day devolve o início do dia local de t e o início do dia seguinte, em UTC:
// o intervalo [start, end) para filtrar instantes (created_at >= start and
// created_at < end).
func Day(t time.Time, loc *time.Location) (start, end time.Time) {
	y, m, d := t.In(loc).Date()
	return startOfDate(y, m, d, loc), startOfDate(y, m, d+1, loc)
}

// Month devolve o início do mês local de t e o início do mês seguinte, em UTC.
func Month(t time.Time, loc *time.Location) (start, end time.Time) {
	y, m, _ := t.In(loc).Date()
	return startOfDate(y, m, 1, loc), startOfDate(y, m+1, 1, loc)
}

// startOfDate devolve, em UTC, o primeiro instante da data local (d e m
// podem transbordar, como em time.Date). Se a meia-noite não existe (início
// de horário de verão à 00:00, como no Brasil até 2019), o time.Date cai no
// dia anterior; o dia começa então na virada do fuso.
func startOfDate(y int, m time.Month, d int, loc *time.Location) time.Time {
	y, m, d = time.Date(y, m, d, 12, 0, 0, 0, loc).Date()
	t := time.Date(y, m, d, 0, 0, 0, 0, loc)
	if t.Day() != d {
		_, t = t.ZoneBounds()
	}
	return t.UTC()
}
