package adminauth

import (
	"database/sql"
	"errors"
	"net/http"
	"strings"
	"time"
)

func (s *Server) createCommand(w http.ResponseWriter, r *http.Request) {
	in, ok := readDirectoryInput(w, r)
	if !ok { return }
	agencyID := strings.TrimSpace(in["agency_id"])
	sourceID := strings.TrimSpace(in["source_id"])
	name := strings.TrimSpace(in["name"])
	kind := strings.TrimSpace(in["command_type"])
	parentID := strings.TrimSpace(in["parent_command_id"])
	jurisdictionID := strings.TrimSpace(in["jurisdiction_id"])
	contactURL := strings.TrimSpace(in["public_contact_url"])
	phone := strings.TrimSpace(in["public_phone"])
	validKind := kind == "headquarters" || kind == "state" || kind == "area" || kind == "sector" || kind == "unit" || kind == "other"
	if agencyID == "" || sourceID == "" || name == "" || len(name) > 200 || !validKind || len(contactURL) > 2048 || len(phone) > 40 {
		writeError(w, http.StatusBadRequest, "invalid_command")
		return
	}
	if contactURL != "" {
		if !strings.HasPrefix(contactURL, "https://") && !strings.HasPrefix(contactURL, "http://") {
			writeError(w, http.StatusBadRequest, "invalid_command_url")
			return
		}
	}
	tx, err := s.db.BeginTx(r.Context(), nil)
	if err != nil { writeError(w, 500, "directory_unavailable"); return }
	defer tx.Rollback()
	var id string
	err = tx.QueryRowContext(r.Context(), `
		INSERT INTO agency_commands
			(agency_id, parent_command_id, jurisdiction_id, command_type, name, public_contact_url, public_phone, verification_status, source_id, is_enabled)
		SELECT a.id, NULLIF($2, '')::uuid, NULLIF($3, '')::uuid, $4, $5, NULLIF($6, ''), NULLIF($7, ''), 'unverified', src.id, FALSE
		FROM agencies a CROSS JOIN directory_sources src
		WHERE a.id = $1::uuid AND a.verification_status = 'verified'
		  AND src.id = $8::uuid AND src.review_status = 'pending'
		  AND ($2 = '' OR EXISTS (SELECT 1 FROM agency_commands parent WHERE parent.id = NULLIF($2, '')::uuid AND parent.agency_id = a.id))
		  AND ($3 = '' OR EXISTS (
			  SELECT 1
			  FROM jurisdictions j
			  JOIN directory_sources jurisdiction_source
			    ON jurisdiction_source.id = j.source_id
			   AND jurisdiction_source.review_status = 'approved'
			  WHERE j.id = NULLIF($3, '')::uuid
			    AND j.country_code = 'NG'
			    AND j.jurisdiction_type IN ('state', 'lga')
			    AND j.verification_status = 'verified'
		  ))
		RETURNING id::text
	`, agencyID, parentID, jurisdictionID, kind, name, contactURL, phone, sourceID).Scan(&id)
	if errors.Is(err, sql.ErrNoRows) { writeError(w, 400, "verified_agency_and_pending_source_required"); return }
	if err != nil { s.logger.Error("command submission failed", "error", err); writeError(w, 409, "command_creation_conflict"); return }
	user, _, _ := s.authenticate(r)
	if err = s.audit(r, tx, user.ID, "directory.command.submit", "agency_command", id, "success"); err != nil { writeError(w, 500, "directory_unavailable"); return }
	if err = tx.Commit(); err != nil { writeError(w, 500, "directory_unavailable"); return }
	writeJSON(w, 201, map[string]string{"id": id, "verification_status": "unverified", "is_enabled": "false"})
}

func (s *Server) commandReviewQueue(w http.ResponseWriter, r *http.Request) {
	rows, err := s.db.QueryContext(r.Context(), `
		SELECT c.id::text, c.agency_id::text, a.name, c.command_type, c.name,
		       c.parent_command_id::text, c.jurisdiction_id::text, src.id::text, src.title, src.source_url
		FROM agency_commands c
		JOIN agencies a ON a.id = c.agency_id
		JOIN directory_sources src ON src.id = c.source_id
		WHERE c.verification_status IN ('unverified', 'pending') AND c.is_enabled = FALSE
		  AND src.review_status = 'pending'
		ORDER BY c.created_at LIMIT 100
	`)
	if err != nil { s.logger.Error("command review queue failed", "error", err); writeError(w, 500, "directory_unavailable"); return }
	defer rows.Close()
	items := make([]map[string]any, 0)
	for rows.Next() {
		var id, agencyID, agencyName, kind, name, sourceID, sourceTitle string
		var parentID, jurisdictionID, sourceURL sql.NullString
		if err = rows.Scan(&id, &agencyID, &agencyName, &kind, &name, &parentID, &jurisdictionID, &sourceID, &sourceTitle, &sourceURL); err != nil {
			writeError(w, 500, "directory_unavailable"); return
		}
		items = append(items, map[string]any{"id": id, "agency_id": agencyID, "agency_name": agencyName, "command_type": kind, "name": name, "parent_command_id": nullableString(parentID), "jurisdiction_id": nullableString(jurisdictionID), "source_id": sourceID, "source_title": sourceTitle, "source_url": nullableString(sourceURL)})
	}
	if err = rows.Err(); err != nil { writeError(w, 500, "directory_unavailable"); return }
	writeJSON(w, 200, map[string]any{"data": items})
}

func (s *Server) reviewCommand(w http.ResponseWriter, r *http.Request) {
	id := strings.TrimSpace(r.PathValue("commandID"))
	if id == "" { writeError(w, 400, "invalid_command_id"); return }
	in, ok := readDirectoryInput(w, r)
	if !ok { return }
	decision, note := strings.TrimSpace(in["decision"]), strings.TrimSpace(in["note"])
	if (decision != "approved" && decision != "rejected") || len(note) > 2000 { writeError(w, 400, "invalid_review"); return }
	user, _, _ := s.authenticate(r)
	tx, err := s.db.BeginTx(r.Context(), nil)
	if err != nil { writeError(w, 500, "directory_unavailable"); return }
	defer tx.Rollback()
	var sourceID, submitterID string
	err = tx.QueryRowContext(r.Context(), "SELECT source_id::text FROM agency_commands WHERE id=$1::uuid FOR UPDATE", id).Scan(&sourceID)
	if errors.Is(err, sql.ErrNoRows) { writeError(w, 404, "command_not_found"); return }
	if err != nil { writeError(w, 500, "directory_unavailable"); return }
	err = tx.QueryRowContext(r.Context(), "SELECT actor_admin_id::text FROM admin_audit_events WHERE action='directory.command.submit' AND resource_type='agency_command' AND resource_id=$1 ORDER BY created_at DESC LIMIT 1", id).Scan(&submitterID)
	if err != nil || submitterID == user.ID { writeError(w, 403, "independent_review_required"); return }
	result, err := tx.ExecContext(r.Context(), "UPDATE directory_sources SET review_status=$2, checked_at=now(), checked_by=$3, internal_review_note=NULLIF($4,'') WHERE id=$1::uuid AND review_status='pending'", sourceID, decision, user.ID, note)
	if err != nil { writeError(w, 500, "directory_unavailable"); return }
	count, _ := result.RowsAffected()
	if count != 1 { writeError(w, 409, "source_already_reviewed"); return }
	status := "disputed"
	var verifiedAt any
	if decision == "approved" { status = "verified"; verifiedAt = time.Now().UTC() }
	_, err = tx.ExecContext(r.Context(), "UPDATE agency_commands SET verification_status=$2, verified_at=$3, is_enabled=FALSE, updated_at=now() WHERE id=$1::uuid", id, status, verifiedAt)
	if err != nil { writeError(w, 500, "directory_unavailable"); return }
	action, outcome := "directory.command.reject", "failure"
	if decision == "approved" { action, outcome = "directory.command.verify", "success" }
	if err = s.audit(r, tx, user.ID, action, "agency_command", id, outcome); err != nil { writeError(w, 500, "directory_unavailable"); return }
	if err = tx.Commit(); err != nil { writeError(w, 500, "directory_unavailable"); return }
	writeJSON(w, 200, map[string]string{"command_id": id, "verification_status": status, "is_enabled": "false"})
}

func (s *Server) publishCommand(w http.ResponseWriter, r *http.Request) {
	id := strings.TrimSpace(r.PathValue("commandID"))
	if id == "" { writeError(w, 400, "invalid_command_id"); return }
	user, _, _ := s.authenticate(r)
	tx, err := s.db.BeginTx(r.Context(), nil)
	if err != nil { writeError(w, 500, "directory_unavailable"); return }
	defer tx.Rollback()
	result, err := tx.ExecContext(r.Context(), `
		UPDATE agency_commands c SET is_enabled=TRUE, updated_at=now()
		FROM directory_sources src, agencies a
		WHERE c.id=$1::uuid AND src.id=c.source_id AND a.id=c.agency_id
		  AND c.verification_status='verified' AND src.review_status='approved'
		  AND a.verification_status='verified' AND a.is_enabled=TRUE AND c.is_enabled=FALSE
	`, id)
	if err != nil { writeError(w, 500, "directory_unavailable"); return }
	count, _ := result.RowsAffected()
	if count != 1 { writeError(w, 409, "command_not_verified_or_agency_unpublished"); return }
	if err = s.audit(r, tx, user.ID, "directory.command.publish", "agency_command", id, "success"); err != nil { writeError(w, 500, "directory_unavailable"); return }
	if err = tx.Commit(); err != nil { writeError(w, 500, "directory_unavailable"); return }
	writeJSON(w, 200, map[string]string{"command_id": id, "is_enabled": "true"})
}

func (s *Server) createOfficer(w http.ResponseWriter, r *http.Request) {
	in, ok := readDirectoryInput(w, r)
	if !ok { return }
	agencyID := strings.TrimSpace(in["agency_id"])
	commandID := strings.TrimSpace(in["command_id"])
	jurisdictionID := strings.TrimSpace(in["jurisdiction_id"])
	sourceID := strings.TrimSpace(in["source_id"])
	name := strings.TrimSpace(in["full_name"])
	rank := strings.TrimSpace(in["official_rank_or_title"])
	role := strings.TrimSpace(in["public_role_description"])
	if agencyID == "" || sourceID == "" || name == "" || len(name) > 200 || len(rank) > 100 || len(role) > 1000 {
		writeError(w, 400, "invalid_officer"); return
	}
	tx, err := s.db.BeginTx(r.Context(), nil)
	if err != nil { writeError(w, 500, "directory_unavailable"); return }
	defer tx.Rollback()
	var id string
	err = tx.QueryRowContext(r.Context(), `
		INSERT INTO officers (agency_id, command_id, jurisdiction_id, full_name, official_rank_or_title, public_role_description, verification_status, source_id, public_listing_enabled)
		SELECT a.id, NULLIF($2,'')::uuid, NULLIF($3,'')::uuid, $4, NULLIF($5,''), NULLIF($6,''), 'unverified', src.id, FALSE
		FROM agencies a CROSS JOIN directory_sources src
		WHERE a.id=$1::uuid AND a.verification_status='verified'
		  AND src.id=$7::uuid AND src.review_status='pending'
		  AND ($3 = '' OR EXISTS (
			  SELECT 1
			  FROM jurisdictions j
			  JOIN directory_sources jurisdiction_source
			    ON jurisdiction_source.id = j.source_id
			   AND jurisdiction_source.review_status = 'approved'
			  WHERE j.id = NULLIF($3, '')::uuid
			    AND j.country_code = 'NG'
			    AND j.jurisdiction_type IN ('state', 'lga')
			    AND j.verification_status = 'verified'
		  ))
		RETURNING id::text
	`, agencyID, commandID, jurisdictionID, name, rank, role, sourceID).Scan(&id)
	if errors.Is(err, sql.ErrNoRows) { writeError(w, 400, "verified_agency_and_pending_source_required"); return }
	if err != nil { s.logger.Error("officer submission failed", "error", err); writeError(w, 409, "officer_creation_conflict"); return }
	if _, err = tx.ExecContext(r.Context(), "INSERT INTO officer_source_links (officer_id, source_id, relationship) VALUES ($1::uuid, $2::uuid, 'supports_record')", id, sourceID); err != nil {
		writeError(w, 500, "directory_unavailable"); return
	}
	user, _, _ := s.authenticate(r)
	if err = s.audit(r, tx, user.ID, "directory.officer.submit", "officer", id, "success"); err != nil { writeError(w, 500, "directory_unavailable"); return }
	if err = tx.Commit(); err != nil { writeError(w, 500, "directory_unavailable"); return }
	writeJSON(w, 201, map[string]string{"id": id, "verification_status": "unverified", "public_listing_enabled": "false"})
}

func (s *Server) officerReviewQueue(w http.ResponseWriter, r *http.Request) {
	rows, err := s.db.QueryContext(r.Context(), `
		SELECT o.id::text, o.agency_id::text, a.name, o.command_id::text, o.jurisdiction_id::text,
		       o.full_name, o.official_rank_or_title, o.public_role_description, src.id::text, src.title, src.source_url
		FROM officers o JOIN agencies a ON a.id=o.agency_id
		JOIN directory_sources src ON src.id=o.source_id
		WHERE o.verification_status IN ('unverified', 'pending') AND o.public_listing_enabled=FALSE
		  AND src.review_status='pending'
		ORDER BY o.created_at LIMIT 100
	`)
	if err != nil { s.logger.Error("officer review queue failed", "error", err); writeError(w, 500, "directory_unavailable"); return }
	defer rows.Close()
	items := make([]map[string]any, 0)
	for rows.Next() {
		var id, agencyID, agencyName, fullName, sourceID, sourceTitle string
		var commandID, jurisdictionID, rank, role, sourceURL sql.NullString
		if err = rows.Scan(&id, &agencyID, &agencyName, &commandID, &jurisdictionID, &fullName, &rank, &role, &sourceID, &sourceTitle, &sourceURL); err != nil {
			writeError(w, 500, "directory_unavailable"); return
		}
		items = append(items, map[string]any{"id": id, "agency_id": agencyID, "agency_name": agencyName, "command_id": nullableString(commandID), "jurisdiction_id": nullableString(jurisdictionID), "full_name": fullName, "official_rank_or_title": nullableString(rank), "public_role_description": nullableString(role), "source_id": sourceID, "source_title": sourceTitle, "source_url": nullableString(sourceURL)})
	}
	if err = rows.Err(); err != nil { writeError(w, 500, "directory_unavailable"); return }
	writeJSON(w, 200, map[string]any{"data": items})
}

func (s *Server) reviewOfficer(w http.ResponseWriter, r *http.Request) {
	id := strings.TrimSpace(r.PathValue("officerID"))
	if id == "" { writeError(w, 400, "invalid_officer_id"); return }
	in, ok := readDirectoryInput(w, r)
	if !ok { return }
	decision, note := strings.TrimSpace(in["decision"]), strings.TrimSpace(in["note"])
	if (decision != "approved" && decision != "rejected") || len(note) > 2000 { writeError(w, 400, "invalid_review"); return }
	user, _, _ := s.authenticate(r)
	tx, err := s.db.BeginTx(r.Context(), nil)
	if err != nil { writeError(w, 500, "directory_unavailable"); return }
	defer tx.Rollback()
	var sourceID, submitterID string
	err = tx.QueryRowContext(r.Context(), "SELECT source_id::text FROM officers WHERE id=$1::uuid FOR UPDATE", id).Scan(&sourceID)
	if errors.Is(err, sql.ErrNoRows) { writeError(w, 404, "officer_not_found"); return }
	if err != nil { writeError(w, 500, "directory_unavailable"); return }
	err = tx.QueryRowContext(r.Context(), "SELECT actor_admin_id::text FROM admin_audit_events WHERE action='directory.officer.submit' AND resource_type='officer' AND resource_id=$1 ORDER BY created_at DESC LIMIT 1", id).Scan(&submitterID)
	if err != nil || submitterID == user.ID { writeError(w, 403, "independent_review_required"); return }
	result, err := tx.ExecContext(r.Context(), "UPDATE directory_sources SET review_status=$2, checked_at=now(), checked_by=$3, internal_review_note=NULLIF($4,'') WHERE id=$1::uuid AND review_status='pending'", sourceID, decision, user.ID, note)
	if err != nil { writeError(w, 500, "directory_unavailable"); return }
	count, _ := result.RowsAffected()
	if count != 1 { writeError(w, 409, "source_already_reviewed"); return }
	status, reviewDecision := "disputed", "not_verified"
	var verifiedAt any
	if decision == "approved" { status, reviewDecision = "verified", "verified"; verifiedAt = time.Now().UTC() }
	if _, err = tx.ExecContext(r.Context(), "UPDATE officers SET verification_status=$2, verified_at=$3, public_listing_enabled=FALSE, updated_at=now() WHERE id=$1::uuid", id, status, verifiedAt); err != nil {
		writeError(w, 500, "directory_unavailable"); return
	}
	if _, err = tx.ExecContext(r.Context(), "INSERT INTO officer_verification_reviews (officer_id, source_id, decision, reviewer_reference, internal_note) VALUES ($1::uuid, $2::uuid, $3, $4::uuid, NULLIF($5,''))", id, sourceID, reviewDecision, user.ID, note); err != nil {
		writeError(w, 500, "directory_unavailable"); return
	}
	action, outcome := "directory.officer.reject", "failure"
	if decision == "approved" { action, outcome = "directory.officer.verify", "success" }
	if err = s.audit(r, tx, user.ID, action, "officer", id, outcome); err != nil { writeError(w, 500, "directory_unavailable"); return }
	if err = tx.Commit(); err != nil { writeError(w, 500, "directory_unavailable"); return }
	writeJSON(w, 200, map[string]string{"officer_id": id, "verification_status": status, "public_listing_enabled": "false"})
}

func (s *Server) publishOfficer(w http.ResponseWriter, r *http.Request) {
	id := strings.TrimSpace(r.PathValue("officerID"))
	if id == "" { writeError(w, 400, "invalid_officer_id"); return }
	user, _, _ := s.authenticate(r)
	tx, err := s.db.BeginTx(r.Context(), nil)
	if err != nil { writeError(w, 500, "directory_unavailable"); return }
	defer tx.Rollback()
	result, err := tx.ExecContext(r.Context(), `
		UPDATE officers o SET public_listing_enabled=TRUE, updated_at=now()
		FROM directory_sources src, agencies a
		WHERE o.id=$1::uuid AND src.id=o.source_id AND a.id=o.agency_id
		  AND o.verification_status='verified' AND src.review_status='approved'
		  AND a.verification_status='verified' AND a.is_enabled=TRUE
		  AND o.public_listing_enabled=FALSE
	`, id)
	if err != nil { writeError(w, 500, "directory_unavailable"); return }
	count, _ := result.RowsAffected()
	if count != 1 { writeError(w, 409, "officer_not_verified_or_agency_unpublished"); return }
	if err = s.audit(r, tx, user.ID, "directory.officer.publish", "officer", id, "success"); err != nil { writeError(w, 500, "directory_unavailable"); return }
	if err = tx.Commit(); err != nil { writeError(w, 500, "directory_unavailable"); return }
	writeJSON(w, 200, map[string]string{"officer_id": id, "public_listing_enabled": "true"})
}
