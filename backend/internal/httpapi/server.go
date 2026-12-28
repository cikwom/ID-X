package httpapi

import (
	"database/sql"
	"encoding/json"
	"log/slog"
	"net/http"
	"strings"

	"github.com/cikwom/id-x/backend/internal/complaints"
	"github.com/cikwom/id-x/backend/internal/evidence"
	"github.com/cikwom/id-x/backend/internal/ratelimit"
)

type Server struct {
	db             *sql.DB
	logger         *slog.Logger
	complaintCipher *complaints.Cipher
	complaintIntakeEnabled bool
	complaintLimiter       *ratelimit.Limiter
	evidenceProcessor     *evidence.Processor
}

func New(db *sql.DB, logger *slog.Logger) http.Handler {
	return NewWithComplaintSettings(db, logger, nil, false)
}

func NewWithComplaintSettings(db *sql.DB, logger *slog.Logger, encryptionKey []byte, intakeEnabled bool) http.Handler {
	return NewWithSecuritySettings(db, logger, encryptionKey, nil, intakeEnabled)
}

func NewWithSecuritySettings(db *sql.DB, logger *slog.Logger, encryptionKey, rateLimitKey []byte, intakeEnabled bool) http.Handler {
	return NewWithEvidenceSettings(db, logger, encryptionKey, rateLimitKey, intakeEnabled, nil)
}

func NewWithEvidenceSettings(db *sql.DB, logger *slog.Logger, encryptionKey, rateLimitKey []byte, intakeEnabled bool, processor *evidence.Processor) http.Handler {
	if logger == nil {
		logger = slog.Default()
	}
	var complaintCipher *complaints.Cipher
	if len(encryptionKey) > 0 {
		var err error
		complaintCipher, err = complaints.NewCipher(encryptionKey)
		if err != nil {
			logger.Error("complaint encryption configuration invalid", "error", err)
		}
	}
	var complaintLimiter *ratelimit.Limiter
	if len(rateLimitKey) > 0 {
		var err error
		complaintLimiter, err = ratelimit.NewPostgres(db, rateLimitKey)
		if err != nil {
			logger.Error("complaint rate-limit configuration invalid", "error", err)
		}
	}
	s := &Server{db: db, logger: logger, complaintCipher: complaintCipher, complaintIntakeEnabled: intakeEnabled, complaintLimiter: complaintLimiter, evidenceProcessor: processor}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", s.health)
	mux.HandleFunc("GET /readyz", s.ready)
	mux.HandleFunc("GET /api/v1/agencies", s.listAgencies)
	mux.HandleFunc("GET /api/v1/jurisdictions/states", s.listStates)
	mux.HandleFunc("GET /api/v1/jurisdictions/states/{stateID}/lgas", s.listStateLGAs)
	mux.HandleFunc("GET /api/v1/agencies/{agencyID}/commands", s.listCommands)
	mux.HandleFunc("GET /api/v1/officers", s.listOfficers)
	mux.Handle("POST /api/v1/complaints", s.rateLimitedComplaintHandler("complaint-submit", 5, http.HandlerFunc(s.submitComplaint)))
	mux.Handle("POST /api/v1/complaints/status", s.rateLimitedComplaintHandler("complaint-status", 30, http.HandlerFunc(s.getComplaintStatus)))
	mux.Handle("POST /api/v1/complaints/evidence", s.rateLimitedComplaintHandler("complaint-evidence", 5, http.HandlerFunc(s.uploadComplaintEvidence)))
	return securityHeaders(mux)
}

func securityHeaders(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("Referrer-Policy", "no-referrer")
		w.Header().Set("Cache-Control", "no-store")
		next.ServeHTTP(w, r)
	})
}

func (s *Server) health(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

func (s *Server) ready(w http.ResponseWriter, r *http.Request) {
	if err := s.db.PingContext(r.Context()); err != nil {
		writeError(w, http.StatusServiceUnavailable, "database_unavailable")
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "ready"})
}


type jurisdictionResponse struct {
	ID   string `json:"id"`
	Code string `json:"code"`
	Name string `json:"name"`
}

func (s *Server) listStates(w http.ResponseWriter, r *http.Request) {
	rows, err := s.db.QueryContext(r.Context(), `
		SELECT j.id::text, j.code, j.name
		FROM jurisdictions j
		JOIN directory_sources src ON src.id = j.source_id AND src.review_status = 'approved'
		WHERE j.jurisdiction_type = 'state'
		  AND j.country_code = 'NG'
		  AND j.verification_status = 'verified'
		ORDER BY j.name
	`)
	if err != nil {
		s.logger.Error("jurisdiction state query failed", "error", err)
		writeError(w, http.StatusInternalServerError, "jurisdictions_unavailable")
		return
	}
	defer rows.Close()

	items := make([]jurisdictionResponse, 0, 37)
	for rows.Next() {
		var item jurisdictionResponse
		if err := rows.Scan(&item.ID, &item.Code, &item.Name); err != nil {
			s.logger.Error("jurisdiction state scan failed", "error", err)
			writeError(w, http.StatusInternalServerError, "jurisdictions_unavailable")
			return
		}
		items = append(items, item)
	}
	if err := rows.Err(); err != nil {
		s.logger.Error("jurisdiction state rows failed", "error", err)
		writeError(w, http.StatusInternalServerError, "jurisdictions_unavailable")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"data": items})
}

func (s *Server) listStateLGAs(w http.ResponseWriter, r *http.Request) {
	stateID := strings.TrimSpace(r.PathValue("stateID"))
	if stateID == "" {
		writeError(w, http.StatusBadRequest, "invalid_state_id")
		return
	}

	rows, err := s.db.QueryContext(r.Context(), `
		SELECT lga.id::text, lga.code, lga.name
		FROM jurisdictions AS state
		JOIN directory_sources AS state_source
		  ON state_source.id = state.source_id AND state_source.review_status = 'approved'
		JOIN jurisdictions AS lga
		  ON lga.parent_id = state.id
		 AND lga.jurisdiction_type = 'lga'
		 AND lga.country_code = 'NG'
		 AND lga.verification_status = 'verified'
		JOIN directory_sources AS lga_source
		  ON lga_source.id = lga.source_id AND lga_source.review_status = 'approved'
		WHERE state.id::text = $1
		  AND state.jurisdiction_type = 'state'
		  AND state.country_code = 'NG'
		  AND state.verification_status = 'verified'
		ORDER BY lga.name
	`, stateID)
	if err != nil {
		s.logger.Error("jurisdiction LGA query failed", "error", err)
		writeError(w, http.StatusInternalServerError, "jurisdictions_unavailable")
		return
	}
	defer rows.Close()

	items := make([]jurisdictionResponse, 0)
	for rows.Next() {
		var item jurisdictionResponse
		if err := rows.Scan(&item.ID, &item.Code, &item.Name); err != nil {
			s.logger.Error("jurisdiction LGA scan failed", "error", err)
			writeError(w, http.StatusInternalServerError, "jurisdictions_unavailable")
			return
		}
		items = append(items, item)
	}
	if err := rows.Err(); err != nil {
		s.logger.Error("jurisdiction LGA rows failed", "error", err)
		writeError(w, http.StatusInternalServerError, "jurisdictions_unavailable")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"data": items})
}

type agencyResponse struct {
	ID      string  `json:"id"`
	Code    string  `json:"code"`
	Name    string  `json:"name"`
	Acronym *string `json:"acronym"`
}

func (s *Server) listAgencies(w http.ResponseWriter, r *http.Request) {
	rows, err := s.db.QueryContext(r.Context(), `
		SELECT a.id::text, a.code, a.name, a.acronym
		FROM agencies a
		JOIN directory_sources src ON src.id = a.source_id AND src.review_status = 'approved'
		WHERE a.is_enabled = TRUE AND a.verification_status = 'verified'
		ORDER BY a.name
	`)
	if err != nil {
		s.logger.Error("directory agency query failed", "error", err)
		writeError(w, http.StatusInternalServerError, "directory_unavailable")
		return
	}
	defer rows.Close()

	items := make([]agencyResponse, 0)
	for rows.Next() {
		var item agencyResponse
		if err := rows.Scan(&item.ID, &item.Code, &item.Name, &item.Acronym); err != nil {
			s.logger.Error("directory agency scan failed", "error", err)
			writeError(w, http.StatusInternalServerError, "directory_unavailable")
			return
		}
		items = append(items, item)
	}
	if err := rows.Err(); err != nil {
		s.logger.Error("directory agency rows failed", "error", err)
		writeError(w, http.StatusInternalServerError, "directory_unavailable")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"data": items})
}

type commandResponse struct {
	ID             string  `json:"id"`
	Name           string  `json:"name"`
	Type           string  `json:"type"`
	Jurisdiction   *string `json:"jurisdiction"`
	PublicContact  *string `json:"public_contact_url"`
	PublicPhone    *string `json:"public_phone"`
}

func (s *Server) listCommands(w http.ResponseWriter, r *http.Request) {
	agencyID := strings.TrimSpace(r.PathValue("agencyID"))
	if agencyID == "" {
		writeError(w, http.StatusBadRequest, "invalid_agency_id")
		return
	}

	rows, err := s.db.QueryContext(r.Context(), `
		SELECT c.id::text, c.name, c.command_type, j.name, c.public_contact_url, c.public_phone
		FROM agency_commands c
		JOIN agencies a ON a.id = c.agency_id
		JOIN directory_sources src ON src.id = c.source_id AND src.review_status = 'approved'
		JOIN directory_sources agency_src ON agency_src.id = a.source_id AND agency_src.review_status = 'approved'
		LEFT JOIN jurisdictions j ON j.id = c.jurisdiction_id
		WHERE c.agency_id::text = $1
		  AND c.is_enabled = TRUE AND c.verification_status = 'verified'
		  AND a.is_enabled = TRUE AND a.verification_status = 'verified'
		ORDER BY c.name
	`, agencyID)
	if err != nil {
		s.logger.Error("directory command query failed", "error", err)
		writeError(w, http.StatusInternalServerError, "directory_unavailable")
		return
	}
	defer rows.Close()

	items := make([]commandResponse, 0)
	for rows.Next() {
		var item commandResponse
		if err := rows.Scan(&item.ID, &item.Name, &item.Type, &item.Jurisdiction, &item.PublicContact, &item.PublicPhone); err != nil {
			s.logger.Error("directory command scan failed", "error", err)
			writeError(w, http.StatusInternalServerError, "directory_unavailable")
			return
		}
		items = append(items, item)
	}
	if err := rows.Err(); err != nil {
		s.logger.Error("directory command rows failed", "error", err)
		writeError(w, http.StatusInternalServerError, "directory_unavailable")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"data": items})
}

type officerResponse struct {
	ID              string  `json:"id"`
	Name            string  `json:"name"`
	RankOrTitle     *string `json:"rank_or_title"`
	Agency          string  `json:"agency"`
	Command         *string `json:"command"`
	Jurisdiction    *string `json:"jurisdiction"`
	Verification    string  `json:"verification_status"`
}

func (s *Server) listOfficers(w http.ResponseWriter, r *http.Request) {
	agencyID := strings.TrimSpace(r.URL.Query().Get("agency_id"))
	jurisdictionID := strings.TrimSpace(r.URL.Query().Get("jurisdiction_id"))
	commandID := strings.TrimSpace(r.URL.Query().Get("command_id"))
	query := strings.TrimSpace(r.URL.Query().Get("q"))
	if len(query) > 100 {
		writeError(w, http.StatusBadRequest, "search_query_too_long")
		return
	}

	rows, err := s.db.QueryContext(r.Context(), `
		SELECT o.id::text, o.full_name, o.official_rank_or_title, a.name,
		       c.name, CASE WHEN j.jurisdiction_type = 'lga' AND parent_state.name IS NOT NULL THEN parent_state.name || ' · ' || j.name ELSE j.name END, o.verification_status
		FROM officers o
		JOIN agencies a ON a.id = o.agency_id
		JOIN directory_sources officer_src ON officer_src.id = o.source_id AND officer_src.review_status = 'approved'
		JOIN directory_sources agency_src ON agency_src.id = a.source_id AND agency_src.review_status = 'approved'
		LEFT JOIN agency_commands c
		  ON c.id = o.command_id
		 AND c.is_enabled = TRUE
		 AND c.verification_status = 'verified'
		 AND EXISTS (
		   SELECT 1 FROM directory_sources command_source
		   WHERE command_source.id = c.source_id
		     AND command_source.review_status = 'approved'
		 )
		LEFT JOIN jurisdictions j
		  ON j.id = o.jurisdiction_id
		 AND j.verification_status = 'verified'
		 AND EXISTS (
		   SELECT 1 FROM directory_sources jurisdiction_source
		   WHERE jurisdiction_source.id = j.source_id
		     AND jurisdiction_source.review_status = 'approved'
		 )
		LEFT JOIN jurisdictions parent_state
		  ON parent_state.id = CASE WHEN j.jurisdiction_type = 'lga' THEN j.parent_id ELSE j.id END
		 AND parent_state.jurisdiction_type = 'state'
		 AND parent_state.verification_status = 'verified'
		 AND EXISTS (
		   SELECT 1 FROM directory_sources parent_state_source
		   WHERE parent_state_source.id = parent_state.source_id
		     AND parent_state_source.review_status = 'approved'
		 )
		WHERE o.public_listing_enabled = TRUE
		  AND o.verification_status = 'verified'
		  AND a.is_enabled = TRUE AND a.verification_status = 'verified'
		  AND ($1 = '' OR o.agency_id::text = $1)
		  AND ($2 = '' OR EXISTS (
			  SELECT 1
			  FROM jurisdictions selected
			  JOIN directory_sources selected_source
			    ON selected_source.id = selected.source_id
			   AND selected_source.review_status = 'approved'
			  WHERE selected.id::text = $2
			    AND selected.country_code = 'NG'
			    AND selected.verification_status = 'verified'
			    AND selected.jurisdiction_type IN ('state', 'lga')
			    AND (
			      o.jurisdiction_id = selected.id
			      OR (
			        selected.jurisdiction_type = 'state'
			        AND EXISTS (
			          SELECT 1
			          FROM jurisdictions officer_lga
			          JOIN directory_sources lga_source
			            ON lga_source.id = officer_lga.source_id
			           AND lga_source.review_status = 'approved'
			          WHERE officer_lga.id = o.jurisdiction_id
			            AND officer_lga.parent_id = selected.id
			            AND officer_lga.jurisdiction_type = 'lga'
			            AND officer_lga.verification_status = 'verified'
			        )
			      )
			    )
		  ))
		  AND ($3 = '' OR EXISTS (
			  SELECT 1
			  FROM agency_commands selected_command
			  JOIN directory_sources selected_command_source
			    ON selected_command_source.id = selected_command.source_id
			   AND selected_command_source.review_status = 'approved'
			  WHERE selected_command.id::text = $3
			    AND selected_command.id = o.command_id
			    AND selected_command.is_enabled = TRUE
			    AND selected_command.verification_status = 'verified'
		  ))
		  AND ($4 = '' OR o.full_name ILIKE '%' || $4 || '%')
		ORDER BY o.full_name
		LIMIT 50
	`, agencyID, jurisdictionID, commandID, query)
	if err != nil {
		s.logger.Error("directory officer query failed", "error", err)
		writeError(w, http.StatusInternalServerError, "directory_unavailable")
		return
	}
	defer rows.Close()

	items := make([]officerResponse, 0)
	for rows.Next() {
		var item officerResponse
		if err := rows.Scan(&item.ID, &item.Name, &item.RankOrTitle, &item.Agency, &item.Command, &item.Jurisdiction, &item.Verification); err != nil {
			s.logger.Error("directory officer scan failed", "error", err)
			writeError(w, http.StatusInternalServerError, "directory_unavailable")
			return
		}
		items = append(items, item)
	}
	if err := rows.Err(); err != nil {
		s.logger.Error("directory officer rows failed", "error", err)
		writeError(w, http.StatusInternalServerError, "directory_unavailable")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"data": items})
}

func writeJSON(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(value)
}

func writeError(w http.ResponseWriter, status int, code string) {
	writeJSON(w, status, map[string]string{"error": code})
}
