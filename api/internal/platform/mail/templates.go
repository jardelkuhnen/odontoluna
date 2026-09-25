package mail

import (
	"bytes"
	"embed"
	htmltemplate "html/template"
	texttemplate "text/template"
)

//go:embed templates
var templateFS embed.FS

var (
	textTemplates = texttemplate.Must(texttemplate.ParseFS(templateFS, "templates/*.txt"))
	htmlTemplates = htmltemplate.Must(htmltemplate.ParseFS(templateFS, "templates/*.html"))
)

// VerifyEmailData preenche o e-mail de confirmação de endereço.
type VerifyEmailData struct {
	Name string
	URL  string
}

// ResetPasswordData preenche o e-mail de recuperação de senha.
type ResetPasswordData struct {
	Name string
	URL  string
}

// VerifyEmail monta o e-mail que confirma o endereço de um usuário novo.
func VerifyEmail(to string, d VerifyEmailData) (Message, error) {
	return render("verify_email", to, "Confirme seu e-mail no OdontoLuna", d)
}

// ResetPassword monta o e-mail com o link para criar uma senha nova.
func ResetPassword(to string, d ResetPasswordData) (Message, error) {
	return render("reset_password", to, "Redefinição de senha do OdontoLuna", d)
}

// render executa as versões texto (name.txt) e HTML (name.html).
func render(name, to, subject string, data any) (Message, error) {
	var text, html bytes.Buffer
	if err := textTemplates.ExecuteTemplate(&text, name+".txt", data); err != nil {
		return Message{}, err
	}
	if err := htmlTemplates.ExecuteTemplate(&html, name+".html", data); err != nil {
		return Message{}, err
	}
	return Message{To: to, Subject: subject, Text: text.String(), HTML: html.String()}, nil
}
