package occupancy

import (
	"net/http"
	"time"

	"github.com/jardelkuhnen/odontoluna/api/internal/platform/auth"
	"github.com/jardelkuhnen/odontoluna/api/internal/platform/httpx"
)

type Handler struct {
	svc *Service
}

func NewHandler(svc *Service) *Handler {
	return &Handler{svc: svc}
}

// Get atende GET /occupancy?weeks=8.
func (h *Handler) Get(w http.ResponseWriter, r *http.Request) {
	weeks, err := parseWeeks(r.URL.Query(), defaultWeeks)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	occ, err := h.svc.Get(r.Context(), auth.ClinicID(r.Context()), time.Now(), weeks)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, toResponse(occ))
}

// Heatmap atende GET /occupancy/heatmap?weeks=4.
func (h *Handler) Heatmap(w http.ResponseWriter, r *http.Request) {
	weeks, err := parseWeeks(r.URL.Query(), defaultHeatmapWeeks)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	hm, err := h.svc.Heatmap(r.Context(), auth.ClinicID(r.Context()), time.Now(), weeks)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, toHeatmapResponse(hm))
}
