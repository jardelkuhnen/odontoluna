package signatures

import (
	"time"

	"github.com/google/uuid"
)

// auditResponse é a trilha de auditoria do termo (GET
// /documents/{id}/signature-audit). Audited false: termo anterior à trilha,
// sem os demais campos.
type auditResponse struct {
	Audited         bool       `json:"audited"`
	DocumentID      *uuid.UUID `json:"document_id,omitempty"`
	AppointmentID   *uuid.UUID `json:"appointment_id,omitempty"`
	SignedAt        *time.Time `json:"signed_at,omitempty"`
	UserID          *uuid.UUID `json:"user_id,omitempty"`
	UserName        string     `json:"user_name,omitempty"`
	UserRole        string     `json:"user_role,omitempty"`
	SessionID       string     `json:"session_id,omitempty"`
	ClientIP        string     `json:"client_ip,omitempty"`
	ClientPort      *int       `json:"client_port,omitempty"`
	UserAgent       string     `json:"user_agent,omitempty"`
	UserAgentShort  string     `json:"user_agent_summary,omitempty"`
	SignatureSHA256 string     `json:"signature_sha256,omitempty"`
	TermVersion     string     `json:"term_version,omitempty"`
	ConsentText     string     `json:"consent_text,omitempty"`
	ConsentAt       *time.Time `json:"consent_at,omitempty"`
	PDFSHA256       string     `json:"pdf_sha256,omitempty"`
}

func toAuditResponse(v AuditView) auditResponse {
	if !v.Audited {
		return auditResponse{}
	}
	r := v.Record
	signedAt, consentAt := r.SignedAt.UTC(), r.ConsentAt.UTC()
	res := auditResponse{
		Audited: true, DocumentID: &r.DocumentID, AppointmentID: &r.AppointmentID, SignedAt: &signedAt,
		UserID: &r.UserID, UserName: r.UserName, UserRole: r.UserRole, SessionID: r.SessionID,
		ClientIP: r.ClientIP.String(), UserAgent: r.UserAgentFull, UserAgentShort: SummarizeUserAgent(r.UserAgentFull),
		SignatureSHA256: r.SignatureSHA256, TermVersion: r.TermVersion, ConsentText: r.ConsentText,
		ConsentAt: &consentAt, PDFSHA256: r.PDFSHA256,
	}
	if r.ClientPort > 0 {
		res.ClientPort = &r.ClientPort
	}
	return res
}
