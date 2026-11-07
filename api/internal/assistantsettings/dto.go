package assistantsettings

// settingsRequest não tem campo de chave. O ponteiro não é usado: ausente
// falha em required, e o service confere de novo a combinação com o modelo.
type settingsRequest struct {
	Provider string `json:"provider" validate:"required"`
	Model    string `json:"model" validate:"max=128"`
}

// integrationResponse diz a verdade sobre o estado: se o servidor tem chave
// do provedor escolhido e que o canal não está ativo. Não carrega chave.
type integrationResponse struct {
	State         State `json:"state"`
	ChannelActive bool  `json:"channel_active"`
}

// settingsResponse devolve a escolha e o estado. Não há chave nem segredo.
type settingsResponse struct {
	Provider    string              `json:"provider"`
	Model       string              `json:"model"`
	Integration integrationResponse `json:"integration"`
}

func toResponse(s Selection, state State) settingsResponse {
	return settingsResponse{
		Provider:    s.Provider,
		Model:       s.Model,
		Integration: integrationResponse{State: state, ChannelActive: channelActive},
	}
}
