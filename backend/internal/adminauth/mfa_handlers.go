package adminauth

import (
	"database/sql"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"
	"time"
)

const (
	maxMFARequestBody = 4 * 1024
	mfaFailureLimit  = 5
	mfaLockDuration  = 15 * time.Minute
)

func readMFAJSON(w http.ResponseWriter, r *http.Request, target any) bool {
	r.Body = http.MaxBytesReader(w, r.Body, maxMFARequestBody)
	decoder := json.NewDecoder(r.Body)
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(target); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_request")
		return false
	}
	var extra any
	if err := decoder.Decode(&extra); !errors.Is(err, io.EOF) {
		writeError(w, http.StatusBadRequest, "invalid_request")
		return false
	}
	return true
}

func (s *Server) startMFAEnrollment(w http.ResponseWriter, r *http.Request) {
	if s.mfaCipher == nil {
		writeError(w, http.StatusServiceUnavailable, "mfa_not_configured")
		return
	}
	user, _, _, ok := s.authenticatePending(r)
	if !ok {
		writeError(w, http.StatusUnauthorized, "authentication_required")
		return
	}
	var input struct{}
	if !readMFAJSON(w, r, &input) {
		return
	}

	tx, err := s.db.BeginTx(r.Context(), nil)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "mfa_enrollment_unavailable")
		return
	}
	defer tx.Rollback()

	var enabledAt sql.NullTime
	var ciphertext []byte
	if err := tx.QueryRowContext(r.Context(), `
		SELECT mfa_enabled_at, mfa_secret_ciphertext
		FROM admin_users WHERE id = $1::uuid FOR UPDATE
	`, user.ID).Scan(&enabledAt, &ciphertext); err != nil {
		writeError(w, http.StatusInternalServerError, "mfa_enrollment_unavailable")
		return
	}
	if enabledAt.Valid {
		writeError(w, http.StatusConflict, "mfa_already_enabled")
		return
	}

	var secret string
	if len(ciphertext) > 0 {
		secret, err = s.mfaCipher.decrypt(user.ID, ciphertext)
		if err != nil {
			s.logger.Error("pending administrator MFA secret could not be decrypted", "error", err)
			writeError(w, http.StatusServiceUnavailable, "mfa_enrollment_unavailable")
			return
		}
	} else {
		secret, err = generateTOTPSecret()
		if err != nil {
			writeError(w, http.StatusInternalServerError, "mfa_enrollment_unavailable")
			return
		}
		ciphertext, err = s.mfaCipher.encrypt(user.ID, secret)
		if err != nil {
			writeError(w, http.StatusInternalServerError, "mfa_enrollment_unavailable")
			return
		}
		if _, err := tx.ExecContext(r.Context(), `
			UPDATE admin_users SET mfa_secret_ciphertext = $2, updated_at = now()
			WHERE id = $1::uuid AND mfa_enabled_at IS NULL
		`, user.ID, ciphertext); err != nil {
			writeError(w, http.StatusInternalServerError, "mfa_enrollment_unavailable")
			return
		}
	}
	if err := s.audit(r, tx, user.ID, "admin.mfa.enrollment_started", "admin_user", user.ID, "success"); err != nil {
		writeError(w, http.StatusInternalServerError, "mfa_enrollment_unavailable")
		return
	}
	if err := tx.Commit(); err != nil {
		writeError(w, http.StatusInternalServerError, "mfa_enrollment_unavailable")
		return
	}

	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, http.StatusOK, map[string]any{"data": map[string]string{
		"account": user.Email, "secret": secret, "otpauth_uri": totpProvisioningURI(secret, user.Email),
	}})
}

func (s *Server) verifyMFAEnrollment(w http.ResponseWriter, r *http.Request) {
	if s.mfaCipher == nil {
		writeError(w, http.StatusServiceUnavailable, "mfa_not_configured")
		return
	}
	user, _, sessionID, ok := s.authenticatePending(r)
	if !ok {
		writeError(w, http.StatusUnauthorized, "authentication_required")
		return
	}
	var input struct {
		Code string `json:"code"`
	}
	if !readMFAJSON(w, r, &input) {
		return
	}
	input.Code = strings.TrimSpace(input.Code)
	tx, err := s.db.BeginTx(r.Context(), nil)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "mfa_verification_unavailable")
		return
	}
	defer tx.Rollback()

	var ciphertext []byte
	var enabledAt, lockedUntil sql.NullTime
	var failed int
	var lastStep int64
	if err := tx.QueryRowContext(r.Context(), `
		SELECT mfa_secret_ciphertext, mfa_enabled_at, failed_mfa_attempts, mfa_locked_until, mfa_last_used_step
		FROM admin_users WHERE id = $1::uuid FOR UPDATE
	`, user.ID).Scan(&ciphertext, &enabledAt, &failed, &lockedUntil, &lastStep); err != nil {
		writeError(w, http.StatusInternalServerError, "mfa_verification_unavailable")
		return
	}
	now := time.Now().UTC()
	if enabledAt.Valid {
		writeError(w, http.StatusConflict, "mfa_already_enabled")
		return
	}
	if lockedUntil.Valid && lockedUntil.Time.After(now) {
		writeError(w, http.StatusTooManyRequests, "mfa_temporarily_locked")
		return
	}
	if len(ciphertext) == 0 {
		writeError(w, http.StatusConflict, "mfa_enrollment_not_started")
		return
	}
	secret, err := s.mfaCipher.decrypt(user.ID, ciphertext)
	if err != nil {
		s.logger.Error("administrator MFA secret could not be decrypted", "error", err)
		writeError(w, http.StatusServiceUnavailable, "mfa_verification_unavailable")
		return
	}
	step, valid := verifyTOTP(secret, input.Code, now)
	if valid && int64(step) <= lastStep {
		valid = false
	}
	if !valid {
		if err := s.recordMFAFailure(r, tx, user.ID, "admin.mfa.enrollment", failed, now); err != nil {
			writeError(w, http.StatusInternalServerError, "mfa_verification_unavailable")
			return
		}
		if err := tx.Commit(); err != nil {
			writeError(w, http.StatusInternalServerError, "mfa_verification_unavailable")
			return
		}
		if failed+1 >= mfaFailureLimit {
			writeError(w, http.StatusTooManyRequests, "mfa_temporarily_locked")
		} else {
			writeError(w, http.StatusUnauthorized, "invalid_mfa_code")
		}
		return
	}

	codes, hashes, err := generateRecoveryCodes(recoveryCodeCount)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "mfa_verification_unavailable")
		return
	}
	if _, err := tx.ExecContext(r.Context(), `
		UPDATE admin_users
		SET mfa_enabled_at = $2, mfa_last_used_step = $3, failed_mfa_attempts = 0,
		    mfa_locked_until = NULL, updated_at = now()
		WHERE id = $1::uuid
	`, user.ID, now, int64(step)); err != nil {
		writeError(w, http.StatusInternalServerError, "mfa_verification_unavailable")
		return
	}
	for _, hash := range hashes {
		if _, err := tx.ExecContext(r.Context(), `
			INSERT INTO admin_mfa_recovery_codes (admin_user_id, code_hash)
			VALUES ($1::uuid, $2)
		`, user.ID, hash); err != nil {
			writeError(w, http.StatusInternalServerError, "mfa_verification_unavailable")
			return
		}
	}
	if _, err := tx.ExecContext(r.Context(), `
		UPDATE admin_sessions SET mfa_verified_at = $2
		WHERE id = $1::uuid AND revoked_at IS NULL AND expires_at > $2
	`, sessionID, now); err != nil {
		writeError(w, http.StatusInternalServerError, "mfa_verification_unavailable")
		return
	}
	if err := s.audit(r, tx, user.ID, "admin.mfa.enabled", "admin_user", user.ID, "success"); err != nil {
		writeError(w, http.StatusInternalServerError, "mfa_verification_unavailable")
		return
	}
	if err := s.audit(r, tx, user.ID, "admin.login.mfa", "admin_user", user.ID, "success"); err != nil {
		writeError(w, http.StatusInternalServerError, "mfa_verification_unavailable")
		return
	}
	if err := tx.Commit(); err != nil {
		writeError(w, http.StatusInternalServerError, "mfa_verification_unavailable")
		return
	}

	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, http.StatusOK, map[string]any{"data": map[string]any{"verified": true, "recovery_codes": codes}})
}

func (s *Server) verifyMFA(w http.ResponseWriter, r *http.Request) {
	if s.mfaCipher == nil {
		writeError(w, http.StatusServiceUnavailable, "mfa_not_configured")
		return
	}
	user, _, sessionID, ok := s.authenticatePending(r)
	if !ok {
		writeError(w, http.StatusUnauthorized, "authentication_required")
		return
	}
	var input struct {
		Code string `json:"code"`
	}
	if !readMFAJSON(w, r, &input) {
		return
	}
	input.Code = strings.TrimSpace(input.Code)
	tx, err := s.db.BeginTx(r.Context(), nil)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "mfa_verification_unavailable")
		return
	}
	defer tx.Rollback()

	var ciphertext []byte
	var enabledAt, lockedUntil sql.NullTime
	var failed int
	var lastStep int64
	if err := tx.QueryRowContext(r.Context(), `
		SELECT mfa_secret_ciphertext, mfa_enabled_at, failed_mfa_attempts, mfa_locked_until, mfa_last_used_step
		FROM admin_users WHERE id = $1::uuid FOR UPDATE
	`, user.ID).Scan(&ciphertext, &enabledAt, &failed, &lockedUntil, &lastStep); err != nil {
		writeError(w, http.StatusInternalServerError, "mfa_verification_unavailable")
		return
	}
	now := time.Now().UTC()
	if !enabledAt.Valid || len(ciphertext) == 0 {
		writeError(w, http.StatusConflict, "mfa_enrollment_required")
		return
	}
	if lockedUntil.Valid && lockedUntil.Time.After(now) {
		writeError(w, http.StatusTooManyRequests, "mfa_temporarily_locked")
		return
	}
	secret, err := s.mfaCipher.decrypt(user.ID, ciphertext)
	if err != nil {
		s.logger.Error("administrator MFA secret could not be decrypted", "error", err)
		writeError(w, http.StatusServiceUnavailable, "mfa_verification_unavailable")
		return
	}

	step, valid := verifyTOTP(secret, input.Code, now)
	if valid && int64(step) <= lastStep {
		valid = false
	}
	recoveryUsed := false
	if !valid {
		if digest, ok := hashRecoveryCode(input.Code); ok {
			var recoveryID string
			err := tx.QueryRowContext(r.Context(), `
				UPDATE admin_mfa_recovery_codes SET used_at = $3
				WHERE admin_user_id = $1::uuid AND code_hash = $2 AND used_at IS NULL
				RETURNING id::text
			`, user.ID, digest, now).Scan(&recoveryID)
			if err == nil {
				valid = true
				recoveryUsed = true
			} else if !errors.Is(err, sql.ErrNoRows) {
				writeError(w, http.StatusInternalServerError, "mfa_verification_unavailable")
				return
			}
		}
	}
	if !valid {
		if err := s.recordMFAFailure(r, tx, user.ID, "admin.mfa.verify", failed, now); err != nil {
			writeError(w, http.StatusInternalServerError, "mfa_verification_unavailable")
			return
		}
		if err := tx.Commit(); err != nil {
			writeError(w, http.StatusInternalServerError, "mfa_verification_unavailable")
			return
		}
		if failed+1 >= mfaFailureLimit {
			writeError(w, http.StatusTooManyRequests, "mfa_temporarily_locked")
		} else {
			writeError(w, http.StatusUnauthorized, "invalid_mfa_code")
		}
		return
	}

	if recoveryUsed {
		if err := s.audit(r, tx, user.ID, "admin.mfa.recovery_code_used", "admin_user", user.ID, "success"); err != nil {
			writeError(w, http.StatusInternalServerError, "mfa_verification_unavailable")
			return
		}
	}
	if !recoveryUsed {
		if _, err := tx.ExecContext(r.Context(), `
			UPDATE admin_users SET mfa_last_used_step = $2, failed_mfa_attempts = 0,
			    mfa_locked_until = NULL, updated_at = now()
			WHERE id = $1::uuid
		`, user.ID, int64(step)); err != nil {
			writeError(w, http.StatusInternalServerError, "mfa_verification_unavailable")
			return
		}
	} else {
		if _, err := tx.ExecContext(r.Context(), `
			UPDATE admin_users SET failed_mfa_attempts = 0, mfa_locked_until = NULL, updated_at = now()
			WHERE id = $1::uuid
		`, user.ID); err != nil {
			writeError(w, http.StatusInternalServerError, "mfa_verification_unavailable")
			return
		}
	}
	if _, err := tx.ExecContext(r.Context(), `
		UPDATE admin_sessions SET mfa_verified_at = $2
		WHERE id = $1::uuid AND revoked_at IS NULL AND expires_at > $2
	`, sessionID, now); err != nil {
		writeError(w, http.StatusInternalServerError, "mfa_verification_unavailable")
		return
	}
	if err := s.audit(r, tx, user.ID, "admin.login.mfa", "admin_user", user.ID, "success"); err != nil {
		writeError(w, http.StatusInternalServerError, "mfa_verification_unavailable")
		return
	}
	if err := tx.Commit(); err != nil {
		writeError(w, http.StatusInternalServerError, "mfa_verification_unavailable")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"data": map[string]bool{"verified": true}})
}

func (s *Server) recordMFAFailure(r *http.Request, tx *sql.Tx, userID, action string, failed int, now time.Time) error {
	next := failed + 1
	var lockedUntil any
	if next >= mfaFailureLimit {
		lockedUntil = now.Add(mfaLockDuration)
	}
	_, err := tx.ExecContext(r.Context(), `
		UPDATE admin_users
		SET failed_mfa_attempts = $2, mfa_locked_until = COALESCE($3, mfa_locked_until), updated_at = now()
		WHERE id = $1::uuid
	`, userID, next, lockedUntil)
	if err != nil {
		s.logger.Error("administrator MFA failure counter update failed", "error", err)
		return err
	}
	if err := s.audit(r, tx, userID, action, "admin_user", userID, "denied"); err != nil {
		return err
	}
	return nil
}
