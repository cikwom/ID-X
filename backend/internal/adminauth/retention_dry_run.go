package adminauth

import (
	"database/sql"
	"encoding/json"
	"net/http"
	"strconv"
	"time"
)

var retentionCategories = []string{
	"complaint_content",
	"reporter_contact",
	"status_events",
	"complaint_audit",
	"rate_limit_fingerprints",
	"evidence",
	"infrastructure_logs",
}

type retentionPolicySnapshot struct {
	Category       string    `json:"category"`
	PolicyVersion  int       `json:"policy_version"`
	RetentionDays  int64     `json:"retention_days"`
	EffectiveFrom  time.Time `json:"effective_from"`
}

type retentionCategoryPreview struct {
	Category        string     `json:"category"`
	PolicyStatus    string     `json:"policy_status"`
	PolicyVersion   *int       `json:"policy_version,omitempty"`
	RetentionDays   *int64     `json:"retention_days,omitempty"`
	CutoffAt        *time.Time `json:"cutoff_at,omitempty"`
	CandidateCount  int64      `json:"candidate_count"`
	PurgeableCount  int64      `json:"purgeable_count"`
	Blocker         string     `json:"blocker"`
}

type retentionPolicyRow struct {
	version int
	days    sql.NullInt64
	effectiveFrom sql.NullTime
}

func (s *Server) runRetentionDryRun(w http.ResponseWriter, r *http.Request) {
	if !s.validOrigin(r) || !s.validCSRF(r) {
		writeError(w, http.StatusForbidden, "csrf_validation_failed")
		return
	}
	user, _, ok := s.authenticate(r)
	if !ok {
		writeError(w, http.StatusUnauthorized, "authentication_required")
		return
	}

	tx, err := s.db.BeginTx(r.Context(), nil)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "retention_review_unavailable")
		return
	}
	defer tx.Rollback()

	policies := make(map[string]retentionPolicyRow)
	policyRows, err := tx.QueryContext(r.Context(), `
		SELECT data_category, policy_version, retention_days, effective_from
		FROM complaint_retention_policies
		WHERE is_active = TRUE
		ORDER BY data_category
	`)
	if err != nil {
		s.logger.Error("retention policy preview query failed", "error", err)
		writeError(w, http.StatusInternalServerError, "retention_review_unavailable")
		return
	}
	policySnapshot := make([]retentionPolicySnapshot, 0)
	for policyRows.Next() {
		var category string
		var policy retentionPolicyRow
		if err := policyRows.Scan(&category, &policy.version, &policy.days, &policy.effectiveFrom); err != nil {
			policyRows.Close()
			writeError(w, http.StatusInternalServerError, "retention_review_unavailable")
			return
		}
		if !policy.days.Valid || policy.days.Int64 <= 0 || !policy.effectiveFrom.Valid {
			policyRows.Close()
			writeError(w, http.StatusInternalServerError, "retention_policy_invalid")
			return
		}
		policies[category] = policy
		policySnapshot = append(policySnapshot, retentionPolicySnapshot{
			Category: category, PolicyVersion: policy.version,
			RetentionDays: policy.days.Int64, EffectiveFrom: policy.effectiveFrom.Time,
		})
	}
	if err := policyRows.Err(); err != nil {
		policyRows.Close()
		writeError(w, http.StatusInternalServerError, "retention_review_unavailable")
		return
	}
	policyRows.Close()

	var activeHolds int64
	if err := tx.QueryRowContext(r.Context(), `
		SELECT count(*) FROM complaint_legal_holds WHERE released_at IS NULL
	`).Scan(&activeHolds); err != nil {
		s.logger.Error("active legal hold count failed", "error", err)
		writeError(w, http.StatusInternalServerError, "retention_review_unavailable")
		return
	}

	now := time.Now().UTC()
	results := make([]retentionCategoryPreview, 0, len(retentionCategories))
	for _, category := range retentionCategories {
		result := retentionCategoryPreview{
			Category: category,
			PolicyStatus: "no_approved_policy",
			PurgeableCount: 0,
			Blocker: "No active, legally approved retention policy exists. No retention duration is inferred.",
		}
		policy, exists := policies[category]
		if exists {
			version := policy.version
			days := policy.days.Int64
			result.PolicyVersion = &version
			result.RetentionDays = &days
			if policy.effectiveFrom.Time.After(now) {
				result.PolicyStatus = "not_yet_effective"
				result.Blocker = "The approved policy effective date is in the future."
			} else if category == "infrastructure_logs" {
				result.PolicyStatus = "external_source_not_connected"
				result.Blocker = "Infrastructure logs are managed outside this database; no provider integration or purge workflow is connected."
			} else {
				cutoff := now.AddDate(0, 0, -int(days))
				result.CutoffAt = &cutoff
				count, countErr := countRetentionCandidates(r, tx, category, cutoff)
				if countErr != nil {
					s.logger.Error("retention candidate preview failed", "category", category, "error", countErr)
					writeError(w, http.StatusInternalServerError, "retention_review_unavailable")
					return
				}
				result.CandidateCount = count
				if count == 0 {
					result.PolicyStatus = "no_candidates"
				} else {
					result.PolicyStatus = "candidates_need_manual_review"
				}
				result.Blocker = retentionPurgeBlocker(category)
			}
		}
		results = append(results, result)
	}

	policyJSON, err := json.Marshal(policySnapshot)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "retention_review_unavailable")
		return
	}
	resultsJSON, err := json.Marshal(results)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "retention_review_unavailable")
		return
	}
	var runID int64
	var createdAt time.Time
	err = tx.QueryRowContext(r.Context(), `
		INSERT INTO complaint_retention_review_runs
			(requested_by_admin_user_id, mode, policy_snapshot, category_results, active_legal_hold_count)
		VALUES ($1::uuid, 'dry_run', $2::jsonb, $3::jsonb, $4)
		RETURNING id, created_at
	`, user.ID, policyJSON, resultsJSON, activeHolds).Scan(&runID, &createdAt)
	if err != nil {
		s.logger.Error("retention review run insert failed", "error", err)
		writeError(w, http.StatusInternalServerError, "retention_review_unavailable")
		return
	}
	if err := s.audit(r, tx, user.ID, "complaint.retention.dry_run", "retention_review", strconv.FormatInt(runID, 10), "success"); err != nil {
		writeError(w, http.StatusInternalServerError, "retention_review_unavailable")
		return
	}
	if err := tx.Commit(); err != nil {
		writeError(w, http.StatusInternalServerError, "retention_review_unavailable")
		return
	}

	writeJSON(w, http.StatusOK, map[string]any{"data": map[string]any{
		"run_id": runID,
		"mode": "dry_run",
		"created_at": createdAt,
		"active_legal_hold_count": activeHolds,
		"automatic_deletion_enabled": false,
		"deletion_performed": false,
		"categories": results,
	}})
}

func countRetentionCandidates(r *http.Request, tx *sql.Tx, category string, cutoff time.Time) (int64, error) {
	queries := map[string]string{
		"complaint_content": `
			SELECT count(*) FROM complaints c
			WHERE c.created_at <= $1
			  AND NOT EXISTS (SELECT 1 FROM complaint_legal_holds h WHERE h.complaint_id = c.id AND h.released_at IS NULL)
			  AND NOT EXISTS (SELECT 1 FROM complaint_privacy_requests p WHERE p.complaint_id = c.id AND p.status IN ('received','identity_review','under_review','paused_legal_hold'))
		`,
		"reporter_contact": `
			SELECT count(*) FROM complaint_reporter_contacts rc
			JOIN complaints c ON c.id = rc.complaint_id
			WHERE rc.created_at <= $1
			  AND NOT EXISTS (SELECT 1 FROM complaint_legal_holds h WHERE h.complaint_id = c.id AND h.released_at IS NULL)
			  AND NOT EXISTS (SELECT 1 FROM complaint_privacy_requests p WHERE p.complaint_id = c.id AND p.status IN ('received','identity_review','under_review','paused_legal_hold'))
		`,
		"status_events": `
			SELECT count(*) FROM complaint_status_events e
			JOIN complaints c ON c.id = e.complaint_id
			WHERE e.created_at <= $1
			  AND NOT EXISTS (SELECT 1 FROM complaint_legal_holds h WHERE h.complaint_id = c.id AND h.released_at IS NULL)
			  AND NOT EXISTS (SELECT 1 FROM complaint_privacy_requests p WHERE p.complaint_id = c.id AND p.status IN ('received','identity_review','under_review','paused_legal_hold'))
		`,
		"complaint_audit": `
			SELECT count(*) FROM complaint_audit_events e
			JOIN complaints c ON c.id = e.complaint_id
			WHERE e.created_at <= $1
			  AND NOT EXISTS (SELECT 1 FROM complaint_legal_holds h WHERE h.complaint_id = c.id AND h.released_at IS NULL)
			  AND NOT EXISTS (SELECT 1 FROM complaint_privacy_requests p WHERE p.complaint_id = c.id AND p.status IN ('received','identity_review','under_review','paused_legal_hold'))
		`,
		"rate_limit_fingerprints": `
			SELECT count(*) FROM complaint_rate_limit_buckets WHERE window_started_at <= $1
		`,
		"evidence": `
			SELECT count(*) FROM complaint_evidence_objects e
			JOIN complaints c ON c.id = e.complaint_id
			WHERE e.created_at <= $1
			  AND NOT EXISTS (SELECT 1 FROM complaint_legal_holds h WHERE h.complaint_id = c.id AND h.released_at IS NULL)
			  AND NOT EXISTS (SELECT 1 FROM complaint_privacy_requests p WHERE p.complaint_id = c.id AND p.status IN ('received','identity_review','under_review','paused_legal_hold'))
		`,
	}
	query, ok := queries[category]
	if !ok {
		return 0, nil
	}
	var count int64
	err := tx.QueryRowContext(r.Context(), query, cutoff).Scan(&count)
	return count, err
}

func retentionPurgeBlocker(category string) string {
	switch category {
	case "complaint_content":
		return "Complaint deletion is blocked by retained append-only audit references; an approved archival/tombstone workflow is not implemented."
	case "reporter_contact":
		return "A separately audited confidential-contact erasure workflow is not implemented."
	case "status_events":
		return "Status events are append-only; an approved archival strategy is not implemented."
	case "complaint_audit":
		return "Complaint audit events are append-only and cannot be purged by this application."
	case "rate_limit_fingerprints":
		return "Existing expiry cleanup is separate; this preview does not perform retention cleanup."
	case "evidence":
		return "Encrypted object and immutable manifest purge coordination is not implemented."
	default:
		return "No retention purge operation is implemented."
	}
}
