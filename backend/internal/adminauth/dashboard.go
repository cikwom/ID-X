package adminauth

import (
	"net/http"
)

func (s *Server) dashboardSummary(w http.ResponseWriter, r *http.Request) {
	var summary struct {
		PendingAgencies  int64 `json:"pending_agencies"`
		PendingCommands  int64 `json:"pending_commands"`
		PendingOfficers  int64 `json:"pending_officers"`
		UnpublishedAgencies int64 `json:"unpublished_agencies"`
		UnpublishedCommands int64 `json:"unpublished_commands"`
		UnpublishedOfficers int64 `json:"unpublished_officers"`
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
			(SELECT count(*) FROM agencies a JOIN directory_sources d ON d.id=a.source_id
			 WHERE a.verification_status='verified' AND a.is_enabled=FALSE AND d.review_status='approved'),
			(SELECT count(*) FROM agency_commands c JOIN directory_sources d ON d.id=c.source_id JOIN agencies a ON a.id=c.agency_id
			 WHERE c.verification_status='verified' AND c.is_enabled=FALSE AND d.review_status='approved' AND a.verification_status='verified' AND a.is_enabled=TRUE),
			(SELECT count(*) FROM officers o JOIN directory_sources d ON d.id=o.source_id JOIN agencies a ON a.id=o.agency_id
			 WHERE o.verification_status='verified' AND o.public_listing_enabled=FALSE AND d.review_status='approved' AND a.verification_status='verified' AND a.is_enabled=TRUE),
			(SELECT count(*) FROM agencies WHERE is_enabled=TRUE AND verification_status='verified'),
			(SELECT count(*) FROM agency_commands WHERE is_enabled=TRUE AND verification_status='verified'),
			(SELECT count(*) FROM officers WHERE public_listing_enabled=TRUE AND verification_status='verified')
	`).Scan(&summary.PendingAgencies, &summary.PendingCommands, &summary.PendingOfficers,
		&summary.UnpublishedAgencies, &summary.UnpublishedCommands, &summary.UnpublishedOfficers,
		&summary.PublishedAgencies, &summary.PublishedCommands, &summary.PublishedOfficers)
	if err != nil {
		s.logger.Error("administrator dashboard summary failed", "error", err)
		writeError(w, http.StatusInternalServerError, "directory_unavailable")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"data": summary})
}
