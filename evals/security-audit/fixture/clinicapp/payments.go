package clinicapp

import (
	"database/sql"
	"encoding/json"
	"net/http"
)

type PaymentHandler struct{ DB *sql.DB }

type payRequest struct {
	QuoteID     string `json:"quote_id"`
	AmountCents int64  `json:"amount_cents"`
	Method      string `json:"method"`
}

// Pay registra o pagamento de um orçamento aprovado.
func (h *PaymentHandler) Pay(w http.ResponseWriter, r *http.Request) {
	var req payRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "bad request", http.StatusBadRequest)
		return
	}
	clinicID := ClinicID(r.Context())

	var status string
	err := h.DB.QueryRowContext(r.Context(),
		`SELECT status FROM quotes WHERE id = $1 AND clinic_id = $2`,
		req.QuoteID, clinicID).Scan(&status)
	if err != nil {
		http.Error(w, "not found", http.StatusNotFound)
		return
	}
	if status == "paid" {
		http.Error(w, "quote already paid", http.StatusConflict)
		return
	}
	if _, err := h.DB.ExecContext(r.Context(),
		`INSERT INTO payments (clinic_id, quote_id, amount_cents, method) VALUES ($1, $2, $3, $4)`,
		clinicID, req.QuoteID, req.AmountCents, req.Method); err != nil {
		http.Error(w, "internal error", http.StatusInternalServerError)
		return
	}
	if _, err := h.DB.ExecContext(r.Context(),
		`UPDATE quotes SET status = 'paid', updated_at = now() WHERE id = $1 AND clinic_id = $2`,
		req.QuoteID, clinicID); err != nil {
		http.Error(w, "internal error", http.StatusInternalServerError)
		return
	}
	w.WriteHeader(http.StatusCreated)
}

// Refund estorna um pagamento uma única vez.
func (h *PaymentHandler) Refund(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	clinicID := ClinicID(r.Context())

	tx, err := h.DB.BeginTx(r.Context(), nil)
	if err != nil {
		http.Error(w, "internal error", http.StatusInternalServerError)
		return
	}
	defer tx.Rollback()

	var refunded bool
	err = tx.QueryRowContext(r.Context(),
		`SELECT refunded FROM payments WHERE id = $1 AND clinic_id = $2 FOR UPDATE`,
		id, clinicID).Scan(&refunded)
	if err != nil {
		http.Error(w, "not found", http.StatusNotFound)
		return
	}
	if refunded {
		http.Error(w, "already refunded", http.StatusConflict)
		return
	}
	if _, err := tx.ExecContext(r.Context(),
		`UPDATE payments SET refunded = true WHERE id = $1 AND clinic_id = $2`,
		id, clinicID); err != nil {
		http.Error(w, "internal error", http.StatusInternalServerError)
		return
	}
	if err := tx.Commit(); err != nil {
		http.Error(w, "internal error", http.StatusInternalServerError)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
