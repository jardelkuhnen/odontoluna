package server

import (
	"context"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
	"github.com/newrelic/go-agent/v3/newrelic"

	"github.com/jardelkuhnen/odontoluna/api/internal/appointments"
	"github.com/jardelkuhnen/odontoluna/api/internal/assistantsettings"
	"github.com/jardelkuhnen/odontoluna/api/internal/authhttp"
	"github.com/jardelkuhnen/odontoluna/api/internal/clinicaldocs"
	"github.com/jardelkuhnen/odontoluna/api/internal/clinichours"
	"github.com/jardelkuhnen/odontoluna/api/internal/clinics"
	"github.com/jardelkuhnen/odontoluna/api/internal/documents"
	"github.com/jardelkuhnen/odontoluna/api/internal/inventory"
	"github.com/jardelkuhnen/odontoluna/api/internal/occupancy"
	"github.com/jardelkuhnen/odontoluna/api/internal/odontogram"
	"github.com/jardelkuhnen/odontoluna/api/internal/patients"
	"github.com/jardelkuhnen/odontoluna/api/internal/payables"
	"github.com/jardelkuhnen/odontoluna/api/internal/payments"
	"github.com/jardelkuhnen/odontoluna/api/internal/platform/auth"
	"github.com/jardelkuhnen/odontoluna/api/internal/platform/config"
	"github.com/jardelkuhnen/odontoluna/api/internal/platform/httpx"
	"github.com/jardelkuhnen/odontoluna/api/internal/platform/logging"
	"github.com/jardelkuhnen/odontoluna/api/internal/platform/observability"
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

const (
	requestTimeout = 30 * time.Second
	healthTimeout  = 2 * time.Second

	// healthPath é o healthcheck do Render; não entra no APM (ruído).
	healthPath = "/healthz"
)

var errUnavailable = &httpx.Error{Status: http.StatusServiceUnavailable, Code: "unavailable", Message: "Serviço indisponível"}

// deps são os handlers de cada domínio, montados em server.New.
type deps struct {
	ping         func(context.Context) error
	jwt          *auth.JWT
	auth         *authhttp.Handler
	clinics      *clinics.Handler
	hours        *clinichours.Handler
	selfSchedule *selfschedule.Handler
	assistant    *assistantsettings.Handler
	users        *users.Handler
	patients     *patients.Handler
	rooms        *rooms.Handler
	procedures   *procedures.Handler
	signup       *signup.Handler
	appointments *appointments.Handler
	visitNotes   *visitnotes.Handler
	documents    *documents.Handler
	signatures   *signatures.Handler
	clinicalDocs *clinicaldocs.Handler
	odontogram   *odontogram.Handler
	quotes       *quotes.Handler
	payments     *payments.Handler
	payables     *payables.Handler
	receivables  *receivables.Handler
	plans        *treatmentplans.Handler
	charges      *visitcharges.Handler
	reports      *reports.Handler
	occupancy    *occupancy.Handler
	inventory    *inventory.Handler
}

func routes(cfg config.Config, logger *slog.Logger, app *newrelic.Application, d deps) http.Handler {
	r := chi.NewRouter()
	r.Use(
		logging.RequestIDMiddleware,
		// Antes do AccessLog, para o log de acesso já sair com trace.id, e
		// por fora do Recover, que reporta o pânico na transação.
		observability.Middleware(app, healthPath),
		logging.AccessLog(logger),
		httpx.ClientMiddleware(),
		logging.Recover(logger), // dentro do AccessLog, que assim registra o 500
		cors(allowedOrigins(cfg.AppURL, cfg.CORSOrigins)),
		middleware.Timeout(requestTimeout),
	)
	r.NotFound(func(w http.ResponseWriter, _ *http.Request) { httpx.WriteError(w, httpx.ErrNotFound) })
	r.MethodNotAllowed(func(w http.ResponseWriter, _ *http.Request) { httpx.WriteError(w, httpx.ErrMethodNotAllowed) })

	r.Get(healthPath, healthz(d.ping))

	r.Route("/api/v1", func(r chi.Router) {
		// /auth reúne sessão (authhttp) e cadastro (signup); o chi não monta
		// dois routers no mesmo prefixo.
		authRoutes := authhttp.Routes(d.auth)
		authRoutes.Mount("/", signup.Routes(d.signup))
		r.Mount("/auth", authRoutes)

		// Rotas autenticadas: o clinic_id vem só do token (AGENTS.md §6).
		r.Group(func(r chi.Router) {
			r.Use(auth.Authenticate(d.jwt))
			r.Get("/me", d.auth.Me)
			// Um r.Mount por domínio.
			r.Mount("/clinic", clinics.Routes(d.clinics))
			// Rota estática: o chi a prefere ao "/clinic/*" do Mount acima.
			r.Mount("/clinic/hours", clinichours.Routes(d.hours))
			r.Mount("/clinic/self-service", selfschedule.Routes(d.selfSchedule))
			r.Mount("/clinic/assistant", assistantsettings.Routes(d.assistant))
			r.Mount("/users", users.Routes(d.users))
			r.Get("/professionals", d.users.Professionals)
			r.Mount("/patients", patients.Routes(d.patients))
			r.Mount("/rooms", rooms.Routes(d.rooms))
			r.Mount("/procedure-categories", procedures.CategoryRoutes(d.procedures))
			r.Mount("/procedures", procedures.Routes(d.procedures))
			r.Mount("/appointments", appointments.Routes(d.appointments))
			r.Mount("/quotes", quotes.Routes(d.quotes))
			r.Mount("/treatment-plans", treatmentplans.Routes(d.plans))
			r.Mount("/visit-charges", visitcharges.Routes(d.charges))
			// Fora de patients.Routes porque patients não importa appointments
			// (AGENTS.md §5). O chi prefere esta rota ao "/patients/*" do Mount.
			r.Get("/patients/{id}/appointments", d.appointments.ListByPatient)
			r.Group(visitnotes.Routes(d.visitNotes))
			r.Group(documents.Routes(d.documents))
			r.Group(signatures.Routes(d.signatures))
			r.Group(clinicaldocs.Routes(d.clinicalDocs))
			r.Group(odontogram.Routes(d.odontogram))
			r.Group(payments.Routes(d.payments))
			r.Mount("/payables", payables.Routes(d.payables))
			r.Group(receivables.Routes(d.receivables))
			// Materiais e a ficha técnica, que fica sob /procedures.
			r.Group(inventory.Routes(d.inventory))
			r.Mount("/reports", reports.Routes(d.reports))
			r.Mount("/occupancy", occupancy.Routes(d.occupancy))
		})
	})
	return r
}

// healthz responde 200 com o banco no ar e 503 sem ele.
func healthz(ping func(context.Context) error) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		ctx, cancel := context.WithTimeout(r.Context(), healthTimeout)
		defer cancel()
		if err := ping(ctx); err != nil {
			httpx.WriteError(w, errUnavailable)
			return
		}
		httpx.WriteJSON(w, http.StatusOK, map[string]string{"status": "ok"})
	}
}

// allowedOrigins junta APP_URL e CORS_ORIGINS, sem barra final nem repetição.
func allowedOrigins(appURL string, extra []string) map[string]bool {
	set := map[string]bool{}
	for _, o := range append([]string{appURL}, extra...) {
		if o = strings.TrimRight(strings.TrimSpace(o), "/"); o != "" {
			set[o] = true
		}
	}
	return set
}

// cors libera só as origens do frontend. O token vai no header Authorization,
// sem cookies, então não há Allow-Credentials.
func cors(origins map[string]bool) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			reqOrigin := r.Header.Get("Origin")
			if reqOrigin == "" {
				next.ServeHTTP(w, r)
				return
			}
			h := w.Header()
			h.Add("Vary", "Origin")
			if !origins[reqOrigin] {
				next.ServeHTTP(w, r)
				return
			}
			h.Set("Access-Control-Allow-Origin", reqOrigin)
			h.Set("Access-Control-Expose-Headers", logging.RequestIDHeader)
			if r.Method == http.MethodOptions && r.Header.Get("Access-Control-Request-Method") != "" {
				h.Set("Access-Control-Allow-Methods", "GET, POST, PUT, PATCH, DELETE")
				h.Set("Access-Control-Allow-Headers", "Authorization, Content-Type")
				h.Set("Access-Control-Max-Age", "600")
				w.WriteHeader(http.StatusNoContent)
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}
