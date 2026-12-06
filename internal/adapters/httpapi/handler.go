package httpapi

import (
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"github.com/kol-oss/http-frametrace-backend/internal/adapters/postgres"
	"github.com/kol-oss/http-frametrace-backend/internal/app"
	"github.com/kol-oss/http-frametrace-backend/internal/domain"
)

type Config struct {
	SessionCookieName string
	SessionSecret     string
	SessionTTL        time.Duration
	SessionSecure     bool
	SessionSameSite   string
	FrontendURL       string
}

type OIDCIdentity struct {
	Provider  string
	Subject   string
	Email     string
	Name      string
	AvatarURL *string
}
type AuthService interface {
	AuthURL(provider, state, nonce string) (string, error)
	Exchange(ctx context.Context, provider, code string) (OIDCIdentity, error)
}

type Handler struct {
	Cfg  Config
	Log  *slog.Logger
	Svc  *app.Service
	DB   *postgres.Store
	Auth AuthService
}

type ctxKey string

const userCtxKey ctxKey = "user"

func New(h *Handler) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/v1/auth/login/{provider}", h.startOIDCLogin)
	mux.HandleFunc("GET /api/v1/auth/callback/{provider}", h.oidcCallback)
	mux.HandleFunc("POST /api/v1/auth/logout", h.auth(h.logout))
	mux.HandleFunc("GET /api/v1/me", h.auth(h.me))
	mux.HandleFunc("GET /api/v1/scenarios", h.auth(h.listScenarios))
	mux.HandleFunc("POST /api/v1/scenarios", h.auth(h.createScenario))
	mux.HandleFunc("GET /api/v1/scenarios/{scenarioId}", h.auth(h.getScenario))
	mux.HandleFunc("PUT /api/v1/scenarios/{scenarioId}", h.auth(h.updateScenario))
	mux.HandleFunc("DELETE /api/v1/scenarios/{scenarioId}", h.auth(h.deleteScenario))
	mux.HandleFunc("POST /api/v1/runs", h.auth(h.createRun))
	mux.HandleFunc("GET /api/v1/runs/current", h.auth(h.getCurrentRun))
	mux.HandleFunc("GET /api/v1/runs/{runId}", h.auth(h.getRun))
	mux.HandleFunc("POST /api/v1/runs/{runId}/cancel", h.auth(h.cancelRun))
	mux.HandleFunc("GET /api/v1/runs/{runId}/result", h.auth(h.getRunResult))
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
	})
	return withRequestID(withLogging(h.Log, mux))
}

func withRequestID(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		rid := r.Header.Get("X-Request-Id")
		if rid == "" {
			rid = newToken(12)
		}
		w.Header().Set("X-Request-Id", rid)
		ctx := context.WithValue(r.Context(), ctxKey("request_id"), rid)
		next.ServeHTTP(w, r.WithContext(ctx))
	})
}
func requestID(r *http.Request) string {
	v, _ := r.Context().Value(ctxKey("request_id")).(string)
	return v
}
func withLogging(log *slog.Logger, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		sw := &statusWriter{ResponseWriter: w, status: 200}
		start := time.Now()
		next.ServeHTTP(sw, r)
		log.Info("http_request", "method", r.Method, "path", r.URL.Path, "status", sw.status, "duration_ms", time.Since(start).Milliseconds(), "request_id", requestID(r))
	})
}

type statusWriter struct {
	http.ResponseWriter
	status int
}

func (w *statusWriter) WriteHeader(code int) { w.status = code; w.ResponseWriter.WriteHeader(code) }

func (h *Handler) auth(next func(http.ResponseWriter, *http.Request, domain.User)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		c, err := r.Cookie(h.Cfg.SessionCookieName)
		if err != nil || c.Value == "" {
			writeErr(w, r, http.StatusUnauthorized, "unauthorized", "Authentication required", nil)
			return
		}
		userID, expiresAt, revoked, err := h.DB.GetSession(r.Context(), c.Value)
		if err != nil || revoked || time.Now().UTC().After(expiresAt) {
			h.clearSessionCookie(w)
			writeErr(w, r, http.StatusUnauthorized, "unauthorized", "Authentication required", nil)
			return
		}
		user, err := h.DB.GetByID(r.Context(), userID)
		if err != nil {
			h.clearSessionCookie(w)
			writeErr(w, r, http.StatusUnauthorized, "unauthorized", "Authentication required", nil)
			return
		}
		next(w, r, user)
	}
}

func (h *Handler) startOIDCLogin(w http.ResponseWriter, r *http.Request) {
	provider := r.PathValue("provider")
	if provider != "google" && provider != "github" {
		writeErr(w, r, http.StatusBadRequest, "validation_error", "Unsupported provider", nil)
		return
	}
	state := newToken(24)
	nonce := newToken(24)
	returnTo := r.URL.Query().Get("return_to")
	if returnTo == "" || !strings.HasPrefix(returnTo, "/") {
		returnTo = "/"
	}
	val := provider + "|" + state + "|" + nonce + "|" + returnTo
	h.setTempCookie(w, "hft_oidc_state", h.sign(val), 10*time.Minute)
	url, err := h.Auth.AuthURL(provider, state, nonce)
	if err != nil {
		h.Log.Error("oidc auth url failed", "provider", provider, "error", err)
		writeErr(w, r, http.StatusBadRequest, "oidc_not_configured", "OIDC provider is not configured", nil)
		return
	}
	http.Redirect(w, r, url, http.StatusFound)
}

func (h *Handler) oidcCallback(w http.ResponseWriter, r *http.Request) {
	provider := r.PathValue("provider")
	if provider != "google" && provider != "github" {
		writeErr(w, r, http.StatusBadRequest, "validation_error", "Unsupported provider", nil)
		return
	}
	c, err := r.Cookie("hft_oidc_state")
	if err != nil {
		writeErr(w, r, http.StatusUnauthorized, "unauthorized", "Invalid OIDC state", nil)
		return
	}
	payload, ok := h.verify(c.Value)
	if !ok {
		writeErr(w, r, http.StatusUnauthorized, "unauthorized", "Invalid OIDC state", nil)
		return
	}
	parts := strings.SplitN(payload, "|", 4)
	if len(parts) != 4 || parts[0] != provider {
		writeErr(w, r, http.StatusUnauthorized, "unauthorized", "Invalid OIDC state", nil)
		return
	}
	state := parts[1]
	_ = parts[2]
	returnTo := parts[3]
	if r.URL.Query().Get("state") != state {
		writeErr(w, r, http.StatusUnauthorized, "unauthorized", "Invalid OIDC state", nil)
		return
	}
	code := r.URL.Query().Get("code")
	if code == "" {
		writeErr(w, r, http.StatusUnauthorized, "unauthorized", "Missing OIDC code", nil)
		return
	}
	identity, err := h.Auth.Exchange(r.Context(), provider, code)
	if err != nil {
		h.Log.Error("oidc exchange failed", "provider", provider, "error", err)
		writeErr(w, r, http.StatusUnauthorized, "unauthorized", "OIDC authentication failed", nil)
		return
	}
	user, err := h.DB.UpsertOIDCUser(r.Context(), identity.Provider, identity.Subject, identity.Email, identity.Name, identity.AvatarURL)
	if err != nil {
		h.Log.Error("upsert user failed", "error", err)
		writeErr(w, r, http.StatusInternalServerError, "internal_error", "Failed to create session", nil)
		return
	}
	sessionID := newToken(32)
	expiresAt := time.Now().UTC().Add(h.Cfg.SessionTTL)
	if err := h.DB.CreateSession(r.Context(), sessionID, user.ID, expiresAt); err != nil {
		h.Log.Error("create session failed", "error", err)
		writeErr(w, r, http.StatusInternalServerError, "internal_error", "Failed to create session", nil)
		return
	}
	h.setSessionCookie(w, sessionID, h.Cfg.SessionTTL)
	http.SetCookie(w, &http.Cookie{Name: "hft_oidc_state", Path: "/api/v1/auth", MaxAge: -1, HttpOnly: true, Secure: h.Cfg.SessionSecure, SameSite: h.sameSite()})
	target := strings.TrimRight(h.Cfg.FrontendURL, "/") + returnTo
	http.Redirect(w, r, target, http.StatusFound)
}

func (h *Handler) logout(w http.ResponseWriter, r *http.Request, _ domain.User) {
	c, err := r.Cookie(h.Cfg.SessionCookieName)
	if err == nil && c.Value != "" {
		_ = h.DB.RevokeSession(r.Context(), c.Value)
	}
	h.clearSessionCookie(w)
	w.WriteHeader(http.StatusNoContent)
}

func (h *Handler) me(w http.ResponseWriter, r *http.Request, user domain.User) {
	writeJSON(w, http.StatusOK, user)
}

func (h *Handler) listScenarios(w http.ResponseWriter, r *http.Request, user domain.User) {
	items, err := h.Svc.ListScenarios(r.Context(), user.ID)
	if err != nil {
		writeDomainErr(w, r, err)
		return
	}
	if items == nil {
		items = []domain.SavedScenario{}
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items})
}
func (h *Handler) createScenario(w http.ResponseWriter, r *http.Request, user domain.User) {
	var in domain.SavedScenarioInput
	if err := decodeJSON(r, &in); err != nil {
		writeErr(w, r, http.StatusBadRequest, "validation_error", "Invalid JSON body", nil)
		return
	}
	sc, err := h.Svc.CreateScenario(r.Context(), user.ID, in)
	if err != nil {
		writeDomainErr(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, sc)
}
func (h *Handler) getScenario(w http.ResponseWriter, r *http.Request, user domain.User) {
	sc, err := h.Svc.GetScenario(r.Context(), user.ID, r.PathValue("scenarioId"))
	if err != nil {
		writeDomainErr(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, sc)
}
func (h *Handler) updateScenario(w http.ResponseWriter, r *http.Request, user domain.User) {
	var in domain.SavedScenarioInput
	if err := decodeJSON(r, &in); err != nil {
		writeErr(w, r, http.StatusBadRequest, "validation_error", "Invalid JSON body", nil)
		return
	}
	sc, err := h.Svc.UpdateScenario(r.Context(), user.ID, r.PathValue("scenarioId"), in)
	if err != nil {
		writeDomainErr(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, sc)
}
func (h *Handler) deleteScenario(w http.ResponseWriter, r *http.Request, user domain.User) {
	if err := h.Svc.DeleteScenario(r.Context(), user.ID, r.PathValue("scenarioId")); err != nil {
		writeDomainErr(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *Handler) createRun(w http.ResponseWriter, r *http.Request, user domain.User) {
	var req domain.CreateRunRequest
	if err := decodeJSON(r, &req); err != nil {
		writeErr(w, r, http.StatusBadRequest, "validation_error", "Invalid JSON body", nil)
		return
	}
	run, err := h.Svc.CreateRun(r.Context(), user.ID, req)
	if err != nil {
		writeDomainErr(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, run)
}
func (h *Handler) getCurrentRun(w http.ResponseWriter, r *http.Request, user domain.User) {
	run, err := h.Svc.GetCurrentRun(r.Context(), user.ID)
	if err != nil {
		writeDomainErr(w, r, err)
		return
	}
	if run == nil {
		w.WriteHeader(http.StatusNoContent)
		return
	}
	writeJSON(w, http.StatusOK, run)
}
func (h *Handler) getRun(w http.ResponseWriter, r *http.Request, user domain.User) {
	run, err := h.Svc.GetRun(r.Context(), user.ID, r.PathValue("runId"))
	if err != nil {
		writeDomainErr(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, run)
}
func (h *Handler) cancelRun(w http.ResponseWriter, r *http.Request, user domain.User) {
	run, err := h.Svc.CancelRun(r.Context(), user.ID, r.PathValue("runId"))
	if err != nil {
		writeDomainErr(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, run)
}
func (h *Handler) getRunResult(w http.ResponseWriter, r *http.Request, user domain.User) {
	res, err := h.Svc.GetRunResult(r.Context(), user.ID, r.PathValue("runId"))
	if err != nil {
		writeDomainErr(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, res)
}

func decodeJSON(r *http.Request, dst any) error {
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	return dec.Decode(dst)
}
func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}
func writeErr(w http.ResponseWriter, r *http.Request, status int, code, message string, details []domain.ValidationError) {
	writeJSON(w, status, domain.ErrorResponse{Error: domain.ErrorBody{Code: code, Message: message, RequestID: requestID(r), Details: details}})
}
func writeDomainErr(w http.ResponseWriter, r *http.Request, err error) {
	var vErrs domain.ValidationErrors
	switch {
	case errors.As(err, &vErrs):
		writeErr(w, r, http.StatusBadRequest, "validation_error", "Validation failed", []domain.ValidationError(vErrs))
	case errors.Is(err, domain.ErrNotFound):
		writeErr(w, r, http.StatusNotFound, "not_found", "Resource not found", nil)
	case errors.Is(err, domain.ErrUnauthorized):
		writeErr(w, r, http.StatusUnauthorized, "unauthorized", "Authentication required", nil)
	case errors.Is(err, domain.ErrQueueFull):
		writeErr(w, r, http.StatusTooManyRequests, "queue_full", "Run queue is full", nil)
	case errors.Is(err, domain.ErrConflict):
		writeErr(w, r, http.StatusConflict, "conflict", sanitizeConflict(err), nil)
	default:
		slog.Default().Error("internal error", "error", err, "request_id", requestID(r))
		writeErr(w, r, http.StatusInternalServerError, "internal_error", "Internal server error", nil)
	}
}
func sanitizeConflict(err error) string {
	msg := err.Error()

	// strip wrapped prefix
	msg = strings.TrimPrefix(msg, "conflict: ")
	msg = strings.TrimPrefix(msg, "queue_full: ")
	if strings.Contains(msg, "active run") {
		return "User already has an active run"
	}
	if strings.Contains(msg, "cancelled only while queued") {
		return "Run can be cancelled only while queued"
	}
	if strings.Contains(msg, "not completed") {
		return "Run result is not available"
	}
	return "Conflict"
}

func (h *Handler) setSessionCookie(w http.ResponseWriter, value string, ttl time.Duration) {
	http.SetCookie(w, &http.Cookie{Name: h.Cfg.SessionCookieName, Value: value, Path: "/", HttpOnly: true, Secure: h.Cfg.SessionSecure, SameSite: h.sameSite(), MaxAge: int(ttl.Seconds())})
}
func (h *Handler) clearSessionCookie(w http.ResponseWriter) {
	http.SetCookie(w, &http.Cookie{Name: h.Cfg.SessionCookieName, Value: "", Path: "/", HttpOnly: true, Secure: h.Cfg.SessionSecure, SameSite: h.sameSite(), MaxAge: -1})
}
func (h *Handler) setTempCookie(w http.ResponseWriter, name, value string, ttl time.Duration) {
	http.SetCookie(w, &http.Cookie{Name: name, Value: value, Path: "/api/v1/auth", HttpOnly: true, Secure: h.Cfg.SessionSecure, SameSite: h.sameSite(), MaxAge: int(ttl.Seconds())})
}
func (h *Handler) sameSite() http.SameSite {
	if strings.EqualFold(h.Cfg.SessionSameSite, "Strict") {
		return http.SameSiteStrictMode
	}
	return http.SameSiteLaxMode
}

func (h *Handler) sign(payload string) string {
	mac := hmac.New(sha256.New, []byte(h.Cfg.SessionSecret))
	mac.Write([]byte(payload))
	sig := base64.RawURLEncoding.EncodeToString(mac.Sum(nil))
	return base64.RawURLEncoding.EncodeToString([]byte(payload)) + "." + sig
}
func (h *Handler) verify(token string) (string, bool) {
	parts := strings.SplitN(token, ".", 2)
	if len(parts) != 2 {
		return "", false
	}
	payloadBytes, err := base64.RawURLEncoding.DecodeString(parts[0])
	if err != nil {
		return "", false
	}
	mac := hmac.New(sha256.New, []byte(h.Cfg.SessionSecret))
	mac.Write(payloadBytes)
	expected := base64.RawURLEncoding.EncodeToString(mac.Sum(nil))
	if !hmac.Equal([]byte(parts[1]), []byte(expected)) {
		return "", false
	}
	return string(payloadBytes), true
}

func newToken(nBytes int) string {
	b := make([]byte, nBytes)
	_, _ = rand.Read(b)
	return base64.RawURLEncoding.EncodeToString(b)
}
