// Package server monta o router e injeta as dependências (AGENTS.md §5):
// pool → repositories → services → handlers → router.
package server

import (
	"log/slog"
	"net/http"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/newrelic/go-agent/v3/newrelic"

	"github.com/jardelkuhnen/odontoluna/api/internal/appointments"
	"github.com/jardelkuhnen/odontoluna/api/internal/assistantsettings"
	"github.com/jardelkuhnen/odontoluna/api/internal/authhttp"
	"github.com/jardelkuhnen/odontoluna/api/internal/clinicaldocs"
	"github.com/jardelkuhnen/odontoluna/api/internal/clinichours"
	"github.com/jardelkuhnen/odontoluna/api/internal/clinics"
	"github.com/jardelkuhnen/odontoluna/api/internal/db"
	"github.com/jardelkuhnen/odontoluna/api/internal/documents"
	"github.com/jardelkuhnen/odontoluna/api/internal/inventory"
	"github.com/jardelkuhnen/odontoluna/api/internal/occupancy"
	"github.com/jardelkuhnen/odontoluna/api/internal/odontogram"
	"github.com/jardelkuhnen/odontoluna/api/internal/patients"
	"github.com/jardelkuhnen/odontoluna/api/internal/payables"
	"github.com/jardelkuhnen/odontoluna/api/internal/payments"
	"github.com/jardelkuhnen/odontoluna/api/internal/platform/auth"
	"github.com/jardelkuhnen/odontoluna/api/internal/platform/config"
	"github.com/jardelkuhnen/odontoluna/api/internal/platform/mail"
	"github.com/jardelkuhnen/odontoluna/api/internal/platform/storage"
	"github.com/jardelkuhnen/odontoluna/api/internal/procedures"
	"github.com/jardelkuhnen/odontoluna/api/internal/quotes"
	"github.com/jardelkuhnen/odontoluna/api/internal/receivables"
	"github.com/jardelkuhnen/odontoluna/api/internal/reports"
	"github.com/jardelkuhnen/odontoluna/api/internal/rooms"
	"github.com/jardelkuhnen/odontoluna/api/internal/selfschedule"
	"github.com/jardelkuhnen/odontoluna/api/internal/signatures"
	"github.com/jardelkuhnen/odontoluna/api/internal/signup"
	"github.com/jardelkuhnen/odontoluna/api/internal/treatmentplans"
	"github.com/jardelkuhnen/odontoluna/api/internal/users"
	"github.com/jardelkuhnen/odontoluna/api/internal/visitcharges"
	"github.com/jardelkuhnen/odontoluna/api/internal/visitnotes"
)

// Option ajusta a montagem do servidor sem mudar a assinatura de New, que
// os testes de todos os domínios chamam.
type Option func(*options)

type options struct{ app *newrelic.Application }

// WithNewRelic instrumenta as rotas com o agente. Sem a opção (ou com app
// nil), o servidor roda sem observabilidade.
func WithNewRelic(app *newrelic.Application) Option {
	return func(o *options) { o.app = app }
}

// New devolve o handler HTTP da API. Cada domínio cria aqui seu repository,
// service e handler e os coloca em deps. sender entrega os e-mails (SMTP em
// execução, mail.FakeSender nos testes).
func New(cfg config.Config, logger *slog.Logger, pool *pgxpool.Pool, sender mail.Sender, opts ...Option) http.Handler {
	var o options
	for _, opt := range opts {
		opt(&o)
	}
	q := db.New(pool)
	jwt := auth.NewJWT([]byte(cfg.JWTSecret))

	usersSvc := users.NewService(pool, users.NewRepository(q))
	authSvc := authhttp.NewService(pool, authhttp.NewRepository(q), usersSvc, jwt)
	clinicsSvc := clinics.NewService(clinics.NewRepository(q))
	patientsSvc := patients.NewService(patients.NewRepository(q))
	roomsSvc := rooms.NewService(rooms.NewRepository(q))
	proceduresSvc := procedures.NewService(pool, procedures.NewRepository(q))
	hoursSvc := clinichours.NewService(pool, clinichours.NewRepository(q))
	inventorySvc := inventory.NewService(pool, inventory.NewRepository(q), proceduresSvc)
	appointmentsSvc := appointments.NewService(pool, appointments.NewRepository(q), patientsSvc, roomsSvc, usersSvc, proceduresSvc, inventorySvc)
	documentsSvc := documents.NewService(pool, documents.NewRepository(q), patientsSvc, storage.NewS3(cfg.Storage()))
	visitNotesSvc := visitnotes.NewService(visitnotes.NewRepository(q), appointmentsSvc, patientsSvc)
	odontogramSvc := odontogram.NewService(pool, odontogram.NewRepository(q), patientsSvc, appointmentsSvc)
	quotesSvc := quotes.NewService(pool, quotes.NewRepository(q), patientsSvc, proceduresSvc, usersSvc)
	chargesSvc := visitcharges.NewService(pool, visitcharges.NewRepository(q), patientsSvc)
	plansSvc := treatmentplans.NewService(pool, treatmentplans.NewRepository(q), patientsSvc, proceduresSvc, usersSvc, quotesSvc, appointmentsSvc, chargesSvc)
	// O orçamento gerado de um plano leva o plano junto, na mesma transação
	// (docs/adr/0005-plano-orcamento.md).
	quotesSvc.OnPlanQuote(plansSvc.QuoteDecided)
	// Concluir a consulta gera a cobrança das manutenções feitas nela, na mesma transação.
	appointmentsSvc.OnStatus(plansSvc.AppointmentStatusChanged)
	// Em consulta avulsa, concluir cobra os procedimentos registrados e reabrir cancela a cobrança.
	appointmentsSvc.OnStatus(chargesSvc.AppointmentStatusChanged)
	// Por último: o PDF vai ao storage, então nenhum hook depois dele pode falhar a transação.
	signaturesSvc := signatures.NewService(documentsSvc, appointmentsSvc, clinicsSvc, usersSvc, signatures.NewRepository(q))
	appointmentsSvc.OnStatus(signaturesSvc.AppointmentStatusChanged)
	clinicalDocsSvc := clinicaldocs.NewService(pool, clinicaldocs.NewRepository(q), documentsSvc, patientsSvc, clinicsSvc, usersSvc, appointmentsSvc)
	// Base do autoatendimento de agenda: ainda sem adaptador de canal; só a
	// configuração tem rota. Usa o mesmo appointmentsSvc, com os hooks acima.
	selfScheduleSvc := selfschedule.NewService(selfschedule.NewRepository(q), clinicsSvc, patientsSvc, appointmentsSvc, roomsSvc, usersSvc, hoursSvc)
	// As chaves de IA vêm só do ambiente e decidem o estado mostrado na tela e
	// o que o orquestrador pode abrir (docs/adr/0009). Sem transporte de
	// WhatsApp, nada instancia o orquestrador aqui ainda.
	assistantSvc := assistantsettings.NewService(
		assistantsettings.NewRepository(q),
		assistantsettings.NewCredentials(cfg.AIClaudeAPIKey, cfg.AIGeminiAPIKey),
	)
	paymentsSvc := payments.NewService(pool, payments.NewRepository(q), quotesSvc, patientsSvc, chargesSvc)
	payablesSvc := payables.NewService(pool, payables.NewRepository(q), storage.NewS3(cfg.Storage()))
	receivablesSvc := receivables.NewService(pool, receivables.NewRepository(q), paymentsSvc)
	reportsSvc := reports.NewService(reports.NewRepository(q))
	occupancySvc := occupancy.NewService(occupancy.NewRepository(q))
	signupSvc := signup.NewService(pool, signup.NewRepository(q), usersSvc, proceduresSvc, sender, cfg.AppURL)

	return routes(cfg, logger, o.app, deps{
		ping:         pool.Ping,
		jwt:          jwt,
		auth:         authhttp.NewHandler(authSvc),
		clinics:      clinics.NewHandler(clinicsSvc),
		hours:        clinichours.NewHandler(hoursSvc),
		selfSchedule: selfschedule.NewHandler(selfScheduleSvc),
		assistant:    assistantsettings.NewHandler(assistantSvc),
		users:        users.NewHandler(usersSvc),
		patients:     patients.NewHandler(patientsSvc),
		rooms:        rooms.NewHandler(roomsSvc),
		procedures:   procedures.NewHandler(proceduresSvc),
		signup:       signup.NewHandler(signupSvc),
		appointments: appointments.NewHandler(appointmentsSvc),
		visitNotes:   visitnotes.NewHandler(visitNotesSvc),
		documents:    documents.NewHandler(documentsSvc),
		signatures:   signatures.NewHandler(signaturesSvc),
		clinicalDocs: clinicaldocs.NewHandler(clinicalDocsSvc),
		odontogram:   odontogram.NewHandler(odontogramSvc),
		quotes:       quotes.NewHandler(quotesSvc),
		payments:     payments.NewHandler(paymentsSvc),
		payables:     payables.NewHandler(payablesSvc),
		receivables:  receivables.NewHandler(receivablesSvc),
		charges:      visitcharges.NewHandler(chargesSvc),
		plans:        treatmentplans.NewHandler(plansSvc),
		reports:      reports.NewHandler(reportsSvc),
		occupancy:    occupancy.NewHandler(occupancySvc),
		inventory:    inventory.NewHandler(inventorySvc),
	})
}
