package occupancy

import (
	"net/url"
	"strconv"

	"github.com/google/uuid"

	"github.com/jardelkuhnen/odontoluna/api/internal/platform/httpx"
)

const dateLayout = "2006-01-02"

// parseWeeks lê ?weeks= (opcional, com o padrão `def` da consulta).
func parseWeeks(q url.Values, def int) (int, error) {
	v := q.Get("weeks")
	if v == "" {
		return def, nil
	}
	n, err := strconv.Atoi(v)
	if err != nil {
		return 0, httpx.ValidationError(map[string]string{"weeks": "Número inteiro inválido"})
	}
	return n, nil
}

type weekResponse struct {
	Start           string `json:"start"` // segunda-feira, YYYY-MM-DD
	CapacityMinutes int    `json:"capacity_minutes"`
	BookedMinutes   int    `json:"booked_minutes"`
	Partial         bool   `json:"partial"`
}

type roomResponse struct {
	ID              uuid.UUID `json:"id"`
	Name            string    `json:"name"`
	CapacityMinutes int       `json:"capacity_minutes"`
	BookedMinutes   int       `json:"booked_minutes"`
}

type occupancyResponse struct {
	Through string         `json:"through"` // último dia contado (hoje), YYYY-MM-DD
	Weeks   []weekResponse `json:"weeks"`
	Rooms   []roomResponse `json:"rooms"`
}

func toResponse(o Occupancy) occupancyResponse {
	out := occupancyResponse{
		Through: o.Through.Format(dateLayout),
		Weeks:   make([]weekResponse, len(o.Weeks)),
		Rooms:   make([]roomResponse, len(o.Rooms)),
	}
	for i, w := range o.Weeks {
		out.Weeks[i] = weekResponse{Start: w.Start.Format(dateLayout), CapacityMinutes: w.CapacityMinutes, BookedMinutes: w.BookedMinutes, Partial: w.Partial}
	}
	for i, r := range o.Rooms {
		out.Rooms[i] = roomResponse(r)
	}
	return out
}

type heatCellResponse struct {
	Weekday         int `json:"weekday"` // 0 = domingo, como em /clinic/hours
	Hour            int `json:"hour"`    // 0–23, hora cheia local
	CapacityMinutes int `json:"capacity_minutes"`
	BookedMinutes   int `json:"booked_minutes"`
}

type heatmapResponse struct {
	From  string             `json:"from"` // primeiro dia contado, YYYY-MM-DD
	To    string             `json:"to"`   // último dia contado, YYYY-MM-DD
	Weeks int                `json:"weeks"`
	Cells []heatCellResponse `json:"cells"`
}

func toHeatmapResponse(h Heatmap) heatmapResponse {
	out := heatmapResponse{From: h.From.Format(dateLayout), To: h.To.Format(dateLayout), Weeks: h.Weeks, Cells: make([]heatCellResponse, len(h.Cells))}
	for i, c := range h.Cells {
		out.Cells[i] = heatCellResponse{Weekday: int(c.Weekday), Hour: c.Hour, CapacityMinutes: c.CapacityMinutes, BookedMinutes: c.BookedMinutes}
	}
	return out
}
