package adminauth

import (
	"database/sql"
	"net/http"
)

// Publication queues are deliberately separate from verification queues. Only
// verified records with approved sources appear here; commands and officers
// wait until their parent agency has been published.
func (s *Server) agencyPublicationQueue(w http.ResponseWriter, r *http.Request) {
	rows, err := s.db.QueryContext(r.Context(), `
		SELECT a.id::text, a.code, a.name, a.acronym, src.title, src.source_url
		FROM agencies a JOIN directory_sources src ON src.id=a.source_id
		WHERE a.verification_status='verified' AND a.is_enabled=FALSE
		  AND src.review_status='approved'
		ORDER BY a.updated_at LIMIT 100
	`)
	if err != nil { s.logger.Error("agency publication queue failed", "error", err); writeError(w, 500, "directory_unavailable"); return }
	defer rows.Close()
	items := make([]map[string]any, 0)
	for rows.Next() {
		var id, code, name, sourceTitle string
		var acronym, sourceURL sql.NullString
		if err = rows.Scan(&id, &code, &name, &acronym, &sourceTitle, &sourceURL); err != nil { writeError(w, 500, "directory_unavailable"); return }
		items = append(items, map[string]any{"id": id, "code": code, "name": name, "acronym": nullableString(acronym), "source_title": sourceTitle, "source_url": nullableString(sourceURL)})
	}
	if err = rows.Err(); err != nil { writeError(w, 500, "directory_unavailable"); return }
	writeJSON(w, 200, map[string]any{"data": items})
}

func (s *Server) commandPublicationQueue(w http.ResponseWriter, r *http.Request) {
	rows, err := s.db.QueryContext(r.Context(), `
		SELECT c.id::text, c.name, c.command_type, a.name, src.title, src.source_url
		FROM agency_commands c
		JOIN agencies a ON a.id=c.agency_id
		JOIN directory_sources src ON src.id=c.source_id
		WHERE c.verification_status='verified' AND c.is_enabled=FALSE
		  AND src.review_status='approved' AND a.verification_status='verified' AND a.is_enabled=TRUE
		ORDER BY c.updated_at LIMIT 100
	`)
	if err != nil { s.logger.Error("command publication queue failed", "error", err); writeError(w, 500, "directory_unavailable"); return }
	defer rows.Close()
	items := make([]map[string]any, 0)
	for rows.Next() {
		var id, name, kind, agencyName, sourceTitle string
		var sourceURL sql.NullString
		if err = rows.Scan(&id, &name, &kind, &agencyName, &sourceTitle, &sourceURL); err != nil { writeError(w, 500, "directory_unavailable"); return }
		items = append(items, map[string]any{"id": id, "name": name, "command_type": kind, "agency_name": agencyName, "source_title": sourceTitle, "source_url": nullableString(sourceURL)})
	}
	if err = rows.Err(); err != nil { writeError(w, 500, "directory_unavailable"); return }
	writeJSON(w, 200, map[string]any{"data": items})
}

func (s *Server) officerPublicationQueue(w http.ResponseWriter, r *http.Request) {
	rows, err := s.db.QueryContext(r.Context(), `
		SELECT o.id::text, o.full_name, o.official_rank_or_title, a.name, src.title, src.source_url
		FROM officers o
		JOIN agencies a ON a.id=o.agency_id
		JOIN directory_sources src ON src.id=o.source_id
		WHERE o.verification_status='verified' AND o.public_listing_enabled=FALSE
		  AND src.review_status='approved' AND a.verification_status='verified' AND a.is_enabled=TRUE
		ORDER BY o.updated_at LIMIT 100
	`)
	if err != nil { s.logger.Error("officer publication queue failed", "error", err); writeError(w, 500, "directory_unavailable"); return }
	defer rows.Close()
	items := make([]map[string]any, 0)
	for rows.Next() {
		var id, name, agencyName, sourceTitle string
		var rank, sourceURL sql.NullString
		if err = rows.Scan(&id, &name, &rank, &agencyName, &sourceTitle, &sourceURL); err != nil { writeError(w, 500, "directory_unavailable"); return }
		items = append(items, map[string]any{"id": id, "full_name": name, "official_rank_or_title": nullableString(rank), "agency_name": agencyName, "source_title": sourceTitle, "source_url": nullableString(sourceURL)})
	}
	if err = rows.Err(); err != nil { writeError(w, 500, "directory_unavailable"); return }
	writeJSON(w, 200, map[string]any{"data": items})
}
