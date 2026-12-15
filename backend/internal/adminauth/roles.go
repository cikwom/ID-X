package adminauth

import (
	"database/sql"
	"log/slog"
	"net/http"
)

func RequireRoles(db *sql.DB, logger *slog.Logger, roles []string, next http.Handler) http.Handler {
	server := &Server{db: db, logger: logger}
	allowed := make(map[string]struct{}, len(roles))
	for _, role := range roles {
		allowed[role] = struct{}{}
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		user, _, ok := server.authenticate(r)
		if !ok {
			writeError(w, http.StatusUnauthorized, "authentication_required")
			return
		}
		if _, ok := allowed[user.Role]; !ok {
			writeError(w, http.StatusForbidden, "insufficient_permissions")
			return
		}
		next.ServeHTTP(w, r)
	})
}
