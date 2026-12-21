package api

import "net/http"

// audit records a mutation for the current owner. Audit failures never block
// the request that triggered them.
func (s *Server) audit(r *http.Request, action, objectType, objectID, metadata string) {
	_ = s.store.CreateAuditEntry(r.Context(), s.actor(r), action, objectType, objectID, metadata)
}

func (s *Server) listAuditLog(w http.ResponseWriter, r *http.Request) {
	entries, err := s.store.ListAuditEntries(r.Context())
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, entries)
}
