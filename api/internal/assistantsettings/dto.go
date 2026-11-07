package assistantsettings

// settingsRequest não tem campo de chave. O ponteiro não é usado: ausente
// falha em required, e o service confere de novo a combinação com o modelo.
type settingsRequest struct {
	Provider string `json:"provider" validate:"required"`
	Model    string `json:"model" validate:"max=128"`
}

// settingsResponse só devolve a escolha. Não há chave, segredo nem sinal
// de que o atendimento foi ligado.
type settingsResponse struct {
	Provider string `json:"provider"`
	Model    string `json:"model"`
}

func toResponse(s Selection) settingsResponse {
	return settingsResponse(s)
}
