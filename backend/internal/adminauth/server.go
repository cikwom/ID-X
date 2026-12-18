package adminauth

import (
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"database/sql"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"net/mail"
	"os"
	"strings"
	"time"

	"github.com/cikwom/id-x/backend/internal/complaints"
)

const (
	sessionCookie = "id_x_admin_session"
	csrfCookie    = "id_x_admin_csrf"
	sessionTTL    = 12 * time.Hour
	maxLoginBody  = 8 * 1024
)

type Server struct {
	db          *sql.DB
	logger      *slog.Logger
	appOrigin   string
	secureCookie bool
	complaintCipher *complaints.Cipher
	mfaCipher       *mfaCipher
}

type adminIdentity struct {
	ID    string `json:"id"`
	Email string `json:"email"`
	Role  string `json:"role"`
}

func New(db *sql.DB, logger *slog.Logger) http.Handler {
	return NewWithSecurityKeys(db, logger, nil, nil)
}

func NewWithComplaintEncryptionKey(db *sql.DB, logger *slog.Logger, encryptionKey []byte) http.Handler {
	return NewWithSecurityKeys(db, logger, encryptionKey, nil)
}

func NewWithSecurityKeys(db *sql.DB, logger *slog.Logger, complaintEncryptionKey, mfaEncryptionKey []byte) http.Handler {
	if logger == nil {
		logger = slog.Default()
	}
	secure := strings.EqualFold(os.Getenv("AUTH_COOKIE_SECURE"), "true")
	if os.Getenv("AUTH_COOKIE_SECURE") == "" {
		secure = true
	}
	var complaintCipher *complaints.Cipher
	if len(complaintEncryptionKey) > 0 {
		var err error
		complaintCipher, err = complaints.NewCipher(complaintEncryptionKey)
		if err != nil {
			logger.Error("complaint encryption configuration invalid", "error", err)
		}
	}
	var mfaCipherValue *mfaCipher
	if len(mfaEncryptionKey) == 32 {
		var err error
		mfaCipherValue, err = newMFACipher(mfaEncryptionKey)
		if err != nil {
			logger.Error("administrator MFA encryption configuration invalid", "error", err)
		}
	}
	s := &Server{db: db, logger: logger, appOrigin: strings.TrimRight(strings.TrimSpace(os.Getenv("APP_ORIGIN")), "/"), secureCookie: secure, complaintCipher: complaintCipher, mfaCipher: mfaCipherValue}
	mux := http.NewServeMux()
	mux.HandleFunc("POST /api/v1/admin/login", s.login)
	mux.Handle("POST /api/v1/admin/mfa/enrollment/start", s.withPendingSession(http.HandlerFunc(s.startMFAEnrollment)))
	mux.Handle("POST /api/v1/admin/mfa/enrollment/verify", s.withPendingSession(http.HandlerFunc(s.verifyMFAEnrollment)))
	mux.Handle("POST /api/v1/admin/mfa/verify", s.withPendingSession(http.HandlerFunc(s.verifyMFA)))
	mux.HandleFunc("POST /api/v1/admin/logout", s.logout)
	mux.HandleFunc("GET /api/v1/admin/me", s.me)
	mux.Handle("POST /api/v1/admin/sources", s.withRoles([]string{"platform_admin", "directory_manager"}, http.HandlerFunc(s.createSource)))
	mux.Handle("POST /api/v1/admin/agencies", s.withRoles([]string{"platform_admin", "directory_manager"}, http.HandlerFunc(s.createAgency)))
	mux.Handle("GET /api/v1/admin/agencies/review-queue", s.withRoles([]string{"platform_admin", "verifier"}, http.HandlerFunc(s.agencyReviewQueue)))
	mux.Handle("POST /api/v1/admin/agencies/{agencyID}/review", s.withRoles([]string{"platform_admin", "verifier"}, http.HandlerFunc(s.reviewAgency)))
	mux.Handle("POST /api/v1/admin/agencies/{agencyID}/publish", s.withRoles([]string{"platform_admin", "directory_manager"}, http.HandlerFunc(s.publishAgency)))
	mux.Handle("POST /api/v1/admin/commands", s.withRoles([]string{"platform_admin", "directory_manager"}, http.HandlerFunc(s.createCommand)))
	mux.Handle("GET /api/v1/admin/commands/review-queue", s.withRoles([]string{"platform_admin", "verifier"}, http.HandlerFunc(s.commandReviewQueue)))
	mux.Handle("POST /api/v1/admin/commands/{commandID}/review", s.withRoles([]string{"platform_admin", "verifier"}, http.HandlerFunc(s.reviewCommand)))
	mux.Handle("POST /api/v1/admin/commands/{commandID}/publish", s.withRoles([]string{"platform_admin", "directory_manager"}, http.HandlerFunc(s.publishCommand)))
	mux.Handle("POST /api/v1/admin/officers", s.withRoles([]string{"platform_admin", "directory_manager"}, http.HandlerFunc(s.createOfficer)))
	mux.Handle("GET /api/v1/admin/officers/review-queue", s.withRoles([]string{"platform_admin", "verifier"}, http.HandlerFunc(s.officerReviewQueue)))
	mux.Handle("POST /api/v1/admin/officers/{officerID}/review", s.withRoles([]string{"platform_admin", "verifier"}, http.HandlerFunc(s.reviewOfficer)))
	mux.Handle("POST /api/v1/admin/officers/{officerID}/publish", s.withRoles([]string{"platform_admin", "directory_manager"}, http.HandlerFunc(s.publishOfficer)))
	mux.Handle("GET /api/v1/admin/agencies/publication-queue", s.withRoles([]string{"platform_admin", "directory_manager"}, http.HandlerFunc(s.agencyPublicationQueue)))
	mux.Handle("GET /api/v1/admin/commands/publication-queue", s.withRoles([]string{"platform_admin", "directory_manager"}, http.HandlerFunc(s.commandPublicationQueue)))
	mux.Handle("GET /api/v1/admin/officers/publication-queue", s.withRoles([]string{"platform_admin", "directory_manager"}, http.HandlerFunc(s.officerPublicationQueue)))
	mux.Handle("GET /api/v1/admin/dashboard/summary", s.withRoles([]string{"platform_admin", "directory_manager", "verifier", "auditor"}, http.HandlerFunc(s.dashboardSummary)))
	mux.Handle("GET /api/v1/admin/complaints/review-queue", s.withRoles([]string{"platform_admin", "case_manager", "privacy_officer", "auditor"}, http.HandlerFunc(s.complaintReviewQueue)))
	mux.Handle("GET /api/v1/admin/complaints/{complaintID}", s.withRoles([]string{"platform_admin", "case_manager"}, http.HandlerFunc(s.complaintDetail)))
	mux.Handle("POST /api/v1/admin/complaints/{complaintID}/status", s.withRoles([]string{"platform_admin", "case_manager"}, http.HandlerFunc(s.updateComplaintStatus)))
	mux.Handle("POST /api/v1/admin/complaints/{complaintID}/contact", s.withRoles([]string{"platform_admin", "privacy_officer"}, http.HandlerFunc(s.viewComplaintContact)))
	mux.Handle("GET /api/v1/admin/complaints/{complaintID}/audit", s.withRoles([]string{"platform_admin", "case_manager", "privacy_officer", "auditor"}, http.HandlerFunc(s.complaintAuditTrail)))
	return securityHeaders(mux)
}

func (s *Server) login(w http.ResponseWriter, r *http.Request) {
	if s.mfaCipher == nil {
		writeError(w, http.StatusServiceUnavailable, "mfa_not_configured")
		return
	}
	if s.appOrigin == "" {
		writeError(w, http.StatusServiceUnavailable, "authentication_not_configured")
		return
	}
	if !s.validOrigin(r) {
		writeError(w, http.StatusForbidden, "origin_not_allowed")
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, maxLoginBody)
	var input struct {
		Email    string `json:"email"`
		Password string `json:"password"`
	}
	if err := json.NewDecoder(r.Body).Decode(&input); err != nil || input.Password == "" {
		writeError(w, http.StatusBadRequest, "invalid_request")
		return
	}
	address, err := mail.ParseAddress(strings.TrimSpace(input.Email))
	if err != nil || address.Address != strings.TrimSpace(input.Email) || len(input.Password) > 1024 {
		writeError(w, http.StatusBadRequest, "invalid_request")
		return
	}
	email := strings.ToLower(address.Address)

	tx, err := s.db.BeginTx(r.Context(), nil)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "authentication_unavailable")
		return
	}
	defer tx.Rollback()

	var user adminIdentity
	var passwordHash string
	var active bool
	var failed int
	var lockedUntil, mfaEnabledAt sql.NullTime
	err = tx.QueryRowContext(r.Context(), `
		SELECT id::text, email, role, password_hash, is_active, failed_login_attempts, locked_until, mfa_enabled_at
		FROM admin_users WHERE email = $1 FOR UPDATE
	`, email).Scan(&user.ID, &user.Email, &user.Role, &passwordHash, &active, &failed, &lockedUntil, &mfaEnabledAt)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		s.logger.Error("administrator lookup failed", "error", err)
		writeError(w, http.StatusInternalServerError, "authentication_unavailable")
		return
	}
	if errors.Is(err, sql.ErrNoRows) {
		// Spend comparable password-hash work for unknown accounts without revealing account existence.
		dummyPasswordWork(input.Password)
		if err := s.audit(r, tx, "", "admin.login", "admin_user", "", "denied"); err != nil {
			writeError(w, http.StatusInternalServerError, "authentication_unavailable")
			return
		}
		if err := tx.Commit(); err != nil {
			writeError(w, http.StatusInternalServerError, "authentication_unavailable")
			return
		}
		writeError(w, http.StatusUnauthorized, "invalid_credentials")
		return
	}

	now := time.Now().UTC()
	if !active || (lockedUntil.Valid && lockedUntil.Time.After(now)) || !VerifyPassword(passwordHash, input.Password) {
		failed++
		var lock any
		if failed >= 5 {
			lock = now.Add(15 * time.Minute)
		}
		if _, err := tx.ExecContext(r.Context(), `
			UPDATE admin_users SET failed_login_attempts = $2, locked_until = COALESCE($3, locked_until), updated_at = now()
			WHERE id = $1
		`, user.ID, failed, lock); err != nil {
			writeError(w, http.StatusInternalServerError, "authentication_unavailable")
			return
		}
		if err := s.audit(r, tx, user.ID, "admin.login", "admin_user", user.ID, "denied"); err != nil {
			writeError(w, http.StatusInternalServerError, "authentication_unavailable")
			return
		}
		if err := tx.Commit(); err != nil {
			writeError(w, http.StatusInternalServerError, "authentication_unavailable")
			return
		}
		writeError(w, http.StatusUnauthorized, "invalid_credentials")
		return
	}

	rawSession, err := randomToken(32)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "authentication_unavailable")
		return
	}
	rawCSRF, err := randomToken(32)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "authentication_unavailable")
		return
	}
	sessionHash := sha256.Sum256([]byte(rawSession))
	csrfHash := sha256.Sum256([]byte(rawCSRF))
	expires := now.Add(sessionTTL)
	if _, err := tx.ExecContext(r.Context(), `
		UPDATE admin_users SET failed_login_attempts = 0, locked_until = NULL, updated_at = now() WHERE id = $1
	`, user.ID); err != nil {
		writeError(w, http.StatusInternalServerError, "authentication_unavailable")
		return
	}
	if _, err := tx.ExecContext(r.Context(), `
		INSERT INTO admin_sessions (admin_user_id, token_hash, csrf_token_hash, expires_at)
		VALUES ($1, $2, $3, $4)
	`, user.ID, sessionHash[:], csrfHash[:], expires); err != nil {
		s.logger.Error("administrator session creation failed", "error", err)
		writeError(w, http.StatusInternalServerError, "authentication_unavailable")
		return
	}
	if err := s.audit(r, tx, user.ID, "admin.login.password", "admin_user", user.ID, "success"); err != nil {
		writeError(w, http.StatusInternalServerError, "authentication_unavailable")
		return
	}
	if err := tx.Commit(); err != nil {
		writeError(w, http.StatusInternalServerError, "authentication_unavailable")
		return
	}
	s.setCookies(w, rawSession, rawCSRF, expires)
	writeJSON(w, http.StatusOK, map[string]any{"data": map[string]any{"user": user, "mfa_required": mfaEnabledAt.Valid, "enrollment_required": !mfaEnabledAt.Valid}, "csrf_header": "X-ID-X-CSRF-Token"})
}

func (s *Server) me(w http.ResponseWriter, r *http.Request) {
	user, _, ok := s.authenticate(r)
	if !ok {
		writeError(w, http.StatusUnauthorized, "authentication_required")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"data": user})
}

func (s *Server) logout(w http.ResponseWriter, r *http.Request) {
	if !s.validOrigin(r) || !s.validCSRFPending(r) {
		writeError(w, http.StatusForbidden, "csrf_validation_failed")
		return
	}
	cookie, err := r.Cookie(sessionCookie)
	if err == nil && cookie.Value != "" {
		hash := sha256.Sum256([]byte(cookie.Value))
		_, err = s.db.ExecContext(r.Context(), `
			UPDATE admin_sessions SET revoked_at = now()
			WHERE token_hash = $1 AND revoked_at IS NULL
		`, hash[:])
		if err != nil {
			writeError(w, http.StatusInternalServerError, "logout_failed")
			return
		}
	}
	s.clearCookies(w)
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) authenticatePending(r *http.Request) (adminIdentity, []byte, string, bool) {
	cookie, err := r.Cookie(sessionCookie)
	if err != nil || cookie.Value == "" {
		return adminIdentity{}, nil, "", false
	}
	hash := sha256.Sum256([]byte(cookie.Value))
	var user adminIdentity
	var csrfHash []byte
	var sessionID string
	err = s.db.QueryRowContext(r.Context(), `
		SELECT u.id::text, u.email, u.role, s.csrf_token_hash, s.id::text
		FROM admin_sessions s
		JOIN admin_users u ON u.id = s.admin_user_id
		WHERE s.token_hash = $1 AND s.revoked_at IS NULL AND s.expires_at > now() AND u.is_active = TRUE
	`, hash[:]).Scan(&user.ID, &user.Email, &user.Role, &csrfHash, &sessionID)
	if err != nil {
		return adminIdentity{}, nil, "", false
	}
	return user, csrfHash, sessionID, true
}

func (s *Server) authenticate(r *http.Request) (adminIdentity, []byte, bool) {
	user, csrfHash, _, ok := s.authenticatePending(r)
	if !ok {
		return adminIdentity{}, nil, false
	}
	cookie, err := r.Cookie(sessionCookie)
	if err != nil || cookie.Value == "" {
		return adminIdentity{}, nil, false
	}
	hash := sha256.Sum256([]byte(cookie.Value))
	var verified bool
	err = s.db.QueryRowContext(r.Context(), `
		SELECT mfa_verified_at IS NOT NULL
		FROM admin_sessions
		WHERE token_hash = $1 AND revoked_at IS NULL AND expires_at > now()
	`, hash[:]).Scan(&verified)
	if err != nil || !verified {
		return adminIdentity{}, nil, false
	}
	return user, csrfHash, true
}

func (s *Server) validCSRF(r *http.Request) bool {
	user, expectedHash, ok := s.authenticate(r)
	_ = user
	if !ok {
		return false
	}
	cookie, err := r.Cookie(csrfCookie)
	if err != nil || cookie.Value == "" {
		return false
	}
	header := r.Header.Get("X-ID-X-CSRF-Token")
	if header == "" || subtle.ConstantTimeCompare([]byte(header), []byte(cookie.Value)) != 1 {
		return false
	}
	actual := sha256.Sum256([]byte(cookie.Value))
	return subtle.ConstantTimeCompare(actual[:], expectedHash) == 1
}

func (s *Server) validCSRFPending(r *http.Request) bool {
	_, expectedHash, _, ok := s.authenticatePending(r)
	if !ok {
		return false
	}
	cookie, err := r.Cookie(csrfCookie)
	if err != nil || cookie.Value == "" {
		return false
	}
	header := r.Header.Get("X-ID-X-CSRF-Token")
	if header == "" || subtle.ConstantTimeCompare([]byte(header), []byte(cookie.Value)) != 1 {
		return false
	}
	actual := sha256.Sum256([]byte(cookie.Value))
	return subtle.ConstantTimeCompare(actual[:], expectedHash) == 1
}

func (s *Server) withPendingSession(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if _, _, _, ok := s.authenticatePending(r); !ok {
			writeError(w, http.StatusUnauthorized, "authentication_required")
			return
		}
		if !s.validOrigin(r) || !s.validCSRFPending(r) {
			writeError(w, http.StatusForbidden, "csrf_validation_failed")
			return
		}
		next.ServeHTTP(w, r)
	})
}

func (s *Server) validOrigin(r *http.Request) bool {
	return s.appOrigin != "" && strings.TrimRight(r.Header.Get("Origin"), "/") == s.appOrigin
}

func (s *Server) setCookies(w http.ResponseWriter, session, csrf string, expires time.Time) {
	http.SetCookie(w, &http.Cookie{Name: sessionCookie, Value: session, Path: "/", Expires: expires, MaxAge: int(sessionTTL.Seconds()), HttpOnly: true, Secure: s.secureCookie, SameSite: http.SameSiteStrictMode})
	http.SetCookie(w, &http.Cookie{Name: csrfCookie, Value: csrf, Path: "/", Expires: expires, MaxAge: int(sessionTTL.Seconds()), HttpOnly: false, Secure: s.secureCookie, SameSite: http.SameSiteStrictMode})
}

func (s *Server) clearCookies(w http.ResponseWriter) {
	for _, name := range []string{sessionCookie, csrfCookie} {
		http.SetCookie(w, &http.Cookie{Name: name, Value: "", Path: "/", MaxAge: -1, HttpOnly: name == sessionCookie, Secure: s.secureCookie, SameSite: http.SameSiteStrictMode})
	}
}

func (s *Server) audit(r *http.Request, tx *sql.Tx, actor, action, resourceType, resourceID, outcome string) error {
	_, err := tx.ExecContext(r.Context(), `
		INSERT INTO admin_audit_events (actor_admin_id, action, resource_type, resource_id, outcome, metadata)
		VALUES (NULLIF($1, '')::uuid, $2, $3, NULLIF($4, ''), $5, '{}'::jsonb)
	`, actor, action, resourceType, resourceID, outcome)
	if err != nil {
		s.logger.Error("administrator audit insert failed", "error", err)
	}
	return err
}

func randomToken(size int) (string, error) {
	b := make([]byte, size)
	if _, err := rand.Read(b); err != nil {
		return "", fmt.Errorf("generate token: %w", err)
	}
	return base64.RawURLEncoding.EncodeToString(b), nil
}
