package adminauth

import (
	"net/http"
)

func (s *Server) dashboardSummary(w http.ResponseWriter, r *http.Request) {
	var summary struct {
		PendingAgencies  int64 `json:"pending_agencies"`
		PendingCommands  int64 `json:"pending_commands"`
		PendingOfficers  int64 `json:"pending_officers"`
		PublishedAgencies int64 `json:"published_agencies"`
		PublishedCommands int64 `json:"published_commands"`
		PublishedOfficers int64 `json:"published_officers"`
	}
	err := s.db.QueryRowContext(r.Context(), `
		SELECT
			(SELECT count(*) FROM agencies a JOIN directory_sources d ON d.id=a.source_id
			 WHERE a.verification_status IN ('unverified','pending') AND d.review_status='pending'),
			(SELECT count(*) FROM agency_commands c JOIN directory_sources d ON d.id=c.source_id
			 WHERE c.verification_status IN ('unverified','pending') AND d.review_status='pending'),
			(SELECT count(*) FROM officers o JOIN directory_sources d ON d.id=o.source_id
			 WHERE o.verification_status IN ('unverified','pending') AND d.review_status='pending'),
			(SELECT count(*) FROM agencies WHERE is_enabled=TRUE AND verification_status='verified'),
			(SELECT count(*) FROM agency_commands WHERE is_enabled=TRUE AND verification_status='verified'),
			(SELECT count(*) FROM officers WHERE public_listing_enabled=TRUE AND verification_status='verified')
	`).Scan(&summary.PendingAgencies, &summary.PendingCommands, &summary.PendingOfficers,
		&summary.PublishedAgencies, &summary.PublishedCommands, &summary.PublishedOfficers)
	if err != nil {
		s.logger.Error("administrator dashboard summary failed", "error", err)
		writeError(w, http.StatusInternalServerError, "directory_unavailable")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"data": summary})
}
