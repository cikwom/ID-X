package adminauth

import (
	"database/sql"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"time"
)

const directoryBodyLimit = 8 * 1024

var agencyCodeRE = regexp.MustCompile("^[A-Z0-9_]{2,32}$")

func (s *Server) withRoles(roles []string, next http.Handler) http.Handler {
	allowed := map[string]bool{}
	for _, role := range roles { allowed[role] = true }
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		user, _, ok := s.authenticate(r)
		if !ok { writeError(w, 401, "authentication_required"); return }
		if !allowed[user.Role] { writeError(w, 403, "insufficient_permissions"); return }
		if r.Method != http.MethodGet && r.Method != http.MethodHead && (!s.validOrigin(r) || !s.validCSRF(r)) {
			writeError(w, 403, "csrf_validation_failed"); return
		}
		next.ServeHTTP(w, r)
	})
}

func readDirectoryInput(w http.ResponseWriter, r *http.Request) (map[string]string, bool) {
	r.Body = http.MaxBytesReader(w, r.Body, directoryBodyLimit)
	decoder := json.NewDecoder(r.Body)
	var input map[string]string
	if err := decoder.Decode(&input); err != nil || input == nil {
		writeError(w, 400, "invalid_request"); return nil, false
	}
	var extra any
	if err := decoder.Decode(&extra); err != io.EOF {
		writeError(w, 400, "invalid_request"); return nil, false
	}
	return input, true
}

func (s *Server) createSource(w http.ResponseWriter, r *http.Request) {
	in, ok := readDirectoryInput(w, r); if !ok { return }
	kind, title := strings.TrimSpace(in["source_type"]), strings.TrimSpace(in["title"])
	sourceURL, body := strings.TrimSpace(in["source_url"]), strings.TrimSpace(in["issuing_body"])
	allowed := kind == "official_website" || kind == "official_publication" || kind == "official_response" || kind == "legislation" || kind == "other"
	if !allowed || title == "" || len(title)>240 || len(sourceURL)>2048 || len(body)>200 { writeError(w,400,"invalid_source"); return }
	if sourceURL!="" {
		u,err:=url.ParseRequestURI(sourceURL)
		if err!=nil || u.Host=="" || (u.Scheme!="https" && u.Scheme!="http") { writeError(w,400,"invalid_source_url"); return }
	}
	var published any
	if value:=strings.TrimSpace(in["publication_date"]); value!="" {
		parsed,err:=time.Parse("2006-01-02",value); if err!=nil { writeError(w,400,"invalid_publication_date"); return }; published=parsed
	}
	tx,err:=s.db.BeginTx(r.Context(),nil); if err!=nil { writeError(w,500,"directory_unavailable"); return }; defer tx.Rollback()
	var id string
	err=tx.QueryRowContext(r.Context(),"INSERT INTO directory_sources (source_type,title,source_url,issuing_body,publication_date) VALUES ($1,$2,NULLIF($3,''),NULLIF($4,''),$5) RETURNING id::text",kind,title,sourceURL,body,published).Scan(&id)
	if err!=nil { s.logger.Error("source create failed","error",err); writeError(w,500,"directory_unavailable"); return }
	user,_,_:=s.authenticate(r)
	if err=s.audit(r,tx,user.ID,"directory.source.create","directory_source",id,"success"); err!=nil { writeError(w,500,"directory_unavailable"); return }
	if err=tx.Commit(); err!=nil { writeError(w,500,"directory_unavailable"); return }
	writeJSON(w,201,map[string]any{"data":map[string]string{"id":id,"review_status":"pending"}})
}

func (s *Server) createAgency(w http.ResponseWriter,r *http.Request) {
	in,ok:=readDirectoryInput(w,r); if !ok { return }
	code,name:=strings.TrimSpace(in["code"]),strings.TrimSpace(in["name"])
	acronym,description,sourceID:=strings.TrimSpace(in["acronym"]),strings.TrimSpace(in["description"]),strings.TrimSpace(in["source_id"])
	if !agencyCodeRE.MatchString(code)||name==""||len(name)>200||len(acronym)>40||len(description)>2000||sourceID=="" { writeError(w,400,"invalid_agency"); return }
	tx,err:=s.db.BeginTx(r.Context(),nil); if err!=nil { writeError(w,500,"directory_unavailable"); return }; defer tx.Rollback()
	var id string
	err=tx.QueryRowContext(r.Context(),"INSERT INTO agencies (code,name,acronym,description,source_id,verification_status,is_enabled) SELECT $1,$2,NULLIF($3,''),NULLIF($4,''),id,'unverified',FALSE FROM directory_sources WHERE id=$5::uuid AND review_status='pending' RETURNING id::text",code,name,acronym,description,sourceID).Scan(&id)
	if errors.Is(err,sql.ErrNoRows) { writeError(w,400,"pending_source_required"); return }
	if err!=nil { s.logger.Error("agency submission failed","error",err); writeError(w,409,"agency_creation_conflict"); return }
	user,_,_:=s.authenticate(r)
	if err=s.audit(r,tx,user.ID,"directory.agency.submit","agency",id,"success"); err!=nil { writeError(w,500,"directory_unavailable"); return }
	if err=tx.Commit(); err!=nil { writeError(w,500,"directory_unavailable"); return }
	writeJSON(w,201,map[string]any{"data":map[string]string{"id":id,"verification_status":"unverified","is_enabled":"false"}})
}

func (s *Server) agencyReviewQueue(w http.ResponseWriter,r *http.Request) {
	rows,err:=s.db.QueryContext(r.Context(),"SELECT a.id::text,a.code,a.name,a.acronym,src.id::text,src.title,src.source_url FROM agencies a JOIN directory_sources src ON src.id=a.source_id WHERE a.verification_status IN ('unverified','pending') AND a.is_enabled=FALSE AND src.review_status='pending' ORDER BY a.created_at LIMIT 100")
	if err!=nil { s.logger.Error("agency review queue failed","error",err); writeError(w,500,"directory_unavailable"); return }; defer rows.Close()
	items:=make([]map[string]any,0)
	for rows.Next() {
		var id,code,name,sourceID,title string; var acronym,sourceURL sql.NullString
		if err=rows.Scan(&id,&code,&name,&acronym,&sourceID,&title,&sourceURL); err!=nil { writeError(w,500,"directory_unavailable"); return }
		items=append(items,map[string]any{"id":id,"code":code,"name":name,"acronym":nullableString(acronym),"source_id":sourceID,"source_title":title,"source_url":nullableString(sourceURL)})
	}
	if err=rows.Err(); err!=nil { writeError(w,500,"directory_unavailable"); return }
	writeJSON(w,200,map[string]any{"data":items})
}

func (s *Server) reviewAgency(w http.ResponseWriter,r *http.Request) {
	id:=strings.TrimSpace(r.PathValue("agencyID")); if id=="" { writeError(w,400,"invalid_agency_id"); return }
	in,ok:=readDirectoryInput(w,r); if !ok { return }
	decision,note:=strings.TrimSpace(in["decision"]),strings.TrimSpace(in["note"])
	if (decision!="approved"&&decision!="rejected")||len(note)>2000 { writeError(w,400,"invalid_review"); return }
	user,_,_:=s.authenticate(r)
	tx,err:=s.db.BeginTx(r.Context(),nil); if err!=nil { writeError(w,500,"directory_unavailable"); return }; defer tx.Rollback()
	var sourceID,submitterID string
	err=tx.QueryRowContext(r.Context(),"SELECT source_id::text FROM agencies WHERE id=$1::uuid FOR UPDATE",id).Scan(&sourceID)
	if errors.Is(err,sql.ErrNoRows) { writeError(w,404,"agency_not_found"); return }; if err!=nil { writeError(w,500,"directory_unavailable"); return }
	err=tx.QueryRowContext(r.Context(),"SELECT actor_admin_id::text FROM admin_audit_events WHERE action='directory.agency.submit' AND resource_type='agency' AND resource_id=$1 ORDER BY created_at DESC LIMIT 1",id).Scan(&submitterID)
	if err!=nil||submitterID==user.ID { writeError(w,403,"independent_review_required"); return }
	result,err:=tx.ExecContext(r.Context(),"UPDATE directory_sources SET review_status=$2,checked_at=now(),checked_by=$3,internal_review_note=NULLIF($4,'') WHERE id=$1::uuid AND review_status='pending'",sourceID,decision,user.ID,note)
	if err!=nil { writeError(w,500,"directory_unavailable"); return }; count,_:=result.RowsAffected(); if count!=1 { writeError(w,409,"source_already_reviewed"); return }
	status:="disputed"; var verifiedAt any
	if decision=="approved" { status="verified"; verifiedAt=time.Now().UTC() }
	_,err=tx.ExecContext(r.Context(),"UPDATE agencies SET verification_status=$2,verified_at=$3,is_enabled=FALSE,updated_at=now() WHERE id=$1::uuid",id,status,verifiedAt)
	if err!=nil { writeError(w,500,"directory_unavailable"); return }
	action,outcome:="directory.agency.reject","failure"; if decision=="approved" { action,outcome="directory.agency.verify","success" }
	if err=s.audit(r,tx,user.ID,action,"agency",id,outcome); err!=nil { writeError(w,500,"directory_unavailable"); return }
	if err=tx.Commit(); err!=nil { writeError(w,500,"directory_unavailable"); return }
	writeJSON(w,200,map[string]string{"agency_id":id,"verification_status":status,"is_enabled":"false"})
}

func (s *Server) publishAgency(w http.ResponseWriter,r *http.Request) {
	id:=strings.TrimSpace(r.PathValue("agencyID")); if id=="" { writeError(w,400,"invalid_agency_id"); return }
	user,_,_:=s.authenticate(r)
	tx,err:=s.db.BeginTx(r.Context(),nil); if err!=nil { writeError(w,500,"directory_unavailable"); return }; defer tx.Rollback()
	result,err:=tx.ExecContext(r.Context(),"UPDATE agencies a SET is_enabled=TRUE,updated_at=now() FROM directory_sources src WHERE a.id=$1::uuid AND src.id=a.source_id AND a.verification_status='verified' AND src.review_status='approved' AND a.is_enabled=FALSE",id)
	if err!=nil { writeError(w,500,"directory_unavailable"); return }; count,_:=result.RowsAffected(); if count!=1 { writeError(w,409,"agency_not_verified_or_already_published"); return }
	if err=s.audit(r,tx,user.ID,"directory.agency.publish","agency",id,"success"); err!=nil { writeError(w,500,"directory_unavailable"); return }
	if err=tx.Commit(); err!=nil { writeError(w,500,"directory_unavailable"); return }
	writeJSON(w,200,map[string]string{"agency_id":id,"is_enabled":"true"})
}

func nullableString(v sql.NullString) any { if !v.Valid { return nil }; return v.String }
