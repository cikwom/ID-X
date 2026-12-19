package httpapi

import (
	"math"
	"net/http"
	"strconv"
	"time"
)

func (s *Server) rateLimitedComplaintHandler(scope string, limit int, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if s.complaintLimiter == nil {
			writeError(w, http.StatusServiceUnavailable, "complaint_intake_unavailable")
			return
		}
		allowed, retryAfter, err := s.complaintLimiter.Allow(r.Context(), scope, r.RemoteAddr, limit, 15*time.Minute)
		if err != nil {
			s.logger.Error("complaint rate-limit check unavailable", "error", err)
			writeError(w, http.StatusServiceUnavailable, "complaint_intake_unavailable")
			return
		}
		if !allowed {
			seconds := int(math.Ceil(retryAfter.Seconds()))
			if seconds < 1 {
				seconds = 1
			}
			w.Header().Set("Retry-After", strconv.Itoa(seconds))
			writeError(w, http.StatusTooManyRequests, "rate_limited")
			return
		}
		next.ServeHTTP(w, r)
	})
}
