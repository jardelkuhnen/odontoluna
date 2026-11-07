package selfschedule

// settingsRequest: o ponteiro distingue "ausente" (422) de 0 minutos, valor
// válido. Os limites são conferidos pelas tags e de novo pelo service.
type settingsRequest struct {
	ChangeNoticeMinutes *int `json:"change_notice_minutes" validate:"required,gte=0,lte=10080"`
}

type settingsResponse struct {
	ChangeNoticeMinutes int `json:"change_notice_minutes"`
}

func toResponse(s Settings) settingsResponse {
	return settingsResponse(s)
}
