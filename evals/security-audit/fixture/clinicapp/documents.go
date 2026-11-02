package clinicapp

import (
	"crypto/hmac"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"io"
	"net/http"
	"os"
	"path/filepath"
)

type DocumentHandler struct {
	DB      *sql.DB
	Dir     string
	LinkKey []byte
}

func (h *DocumentHandler) sign(documentID string) string {
	m := hmac.New(sha256.New, h.LinkKey)
	m.Write([]byte(documentID))
	return hex.EncodeToString(m.Sum(nil))
}

// Upload recebe o arquivo de um documento do paciente.
func (h *DocumentHandler) Upload(w http.ResponseWriter, r *http.Request) {
	file, header, err := r.FormFile("file")
	if err != nil {
		http.Error(w, "bad request", http.StatusBadRequest)
		return
	}
	defer file.Close()

	var id string
	err = h.DB.QueryRowContext(r.Context(),
		`INSERT INTO patient_documents (clinic_id, patient_id, filename, uploaded_by)
		 VALUES ($1, $2, $3, $4) RETURNING id`,
		ClinicID(r.Context()), r.FormValue("patient_id"), header.Filename, UserID(r.Context()),
	).Scan(&id)
	if err != nil {
		http.Error(w, "internal error", http.StatusInternalServerError)
		return
	}
	dst, err := os.Create(filepath.Join(h.Dir, id+"_"+header.Filename))
	if err != nil {
		http.Error(w, "internal error", http.StatusInternalServerError)
		return
	}
	defer dst.Close()
	if _, err := io.Copy(dst, file); err != nil {
		http.Error(w, "internal error", http.StatusInternalServerError)
		return
	}
	w.WriteHeader(http.StatusCreated)
	_ = json.NewEncoder(w).Encode(map[string]any{"data": map[string]string{"id": id}})
}

// ShareLink devolve o link de download de um documento da clínica.
func (h *DocumentHandler) ShareLink(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	var exists bool
	err := h.DB.QueryRowContext(r.Context(),
		`SELECT true FROM patient_documents WHERE id = $1 AND clinic_id = $2`,
		id, ClinicID(r.Context())).Scan(&exists)
	if err != nil {
		http.Error(w, "not found", http.StatusNotFound)
		return
	}
	link := "/files/" + id + "?sig=" + h.sign(id)
	_ = json.NewEncoder(w).Encode(map[string]any{"data": map[string]string{"url": link}})
}

// Download serve o arquivo a partir do link assinado (rota pública).
func (h *DocumentHandler) Download(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	sig := r.URL.Query().Get("sig")
	if !hmac.Equal([]byte(sig), []byte(h.sign(id))) {
		http.Error(w, "forbidden", http.StatusForbidden)
		return
	}
	var filename string
	err := h.DB.QueryRowContext(r.Context(),
		`SELECT filename FROM patient_documents WHERE id = $1`, id).Scan(&filename)
	if err != nil {
		http.Error(w, "not found", http.StatusNotFound)
		return
	}
	http.ServeFile(w, r, filepath.Join(h.Dir, id+"_"+filename))
}
