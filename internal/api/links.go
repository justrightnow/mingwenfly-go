package api

import (
	"encoding/json"
	"errors"
	"net/http"
	"strings"

	"github.com/go-chi/chi/v5"

	"github.com/justrightnow/mingwenfly-go/internal/domain"
)

type transactionLinkRequest struct {
	FromID   string `json:"from_id"`
	ToID     string `json:"to_id"`
	LinkType string `json:"link_type"`
	Notes    string `json:"notes"`
}

func (s *Server) createTransactionLink(w http.ResponseWriter, r *http.Request) {
	var in transactionLinkRequest
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	in.FromID = strings.TrimSpace(in.FromID)
	in.ToID = strings.TrimSpace(in.ToID)
	in.LinkType = strings.ToLower(strings.TrimSpace(in.LinkType))
	if in.LinkType == "" {
		in.LinkType = "related"
	}
	if in.FromID == "" || in.ToID == "" {
		writeErr(w, http.StatusBadRequest, errors.New("from_id and to_id are required"))
		return
	}
	from, err := s.store.GetTransaction(r.Context(), in.FromID)
	if err != nil || from.Deleted {
		writeErr(w, http.StatusBadRequest, errors.New("from_id transaction not found"))
		return
	}
	to, err := s.store.GetTransaction(r.Context(), in.ToID)
	if err != nil || to.Deleted {
		writeErr(w, http.StatusBadRequest, errors.New("to_id transaction not found"))
		return
	}
	if from.GroupID == to.GroupID {
		writeErr(w, http.StatusBadRequest, errors.New("cannot link a transaction to itself"))
		return
	}
	link, err := s.store.CreateTransactionLink(r.Context(), domain.TransactionLink{
		FromID: in.FromID, ToID: in.ToID, LinkType: in.LinkType, Notes: in.Notes,
	})
	if err != nil {
		msg := strings.ToLower(err.Error())
		if strings.Contains(msg, "unique") || strings.Contains(msg, "duplicate") || strings.Contains(msg, "constraint") {
			writeErr(w, http.StatusConflict, errors.New("transaction link already exists"))
			return
		}
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	s.audit(r, "transaction_link.created", "transaction_link", link.ID, link.LinkType)
	writeJSON(w, http.StatusCreated, link)
}

func (s *Server) listTransactionLinks(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	links, err := s.store.ListTransactionLinks(r.Context(), strings.TrimSpace(q.Get("transaction_id")), strings.ToLower(strings.TrimSpace(q.Get("link_type"))))
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	opts := parseListOptions(q)
	less := func(a, b domain.TransactionLink) bool { return a.CreatedAt.Before(b.CreatedAt) }
	match := func(l domain.TransactionLink) bool {
		hay := strings.ToLower(l.FromID + " " + l.ToID + " " + l.LinkType + " " + l.Notes)
		return strings.Contains(hay, opts.search)
	}
	page, total := applyList(links, opts, less, match)
	writeListJSON(w, page, total)
}

func (s *Server) getTransactionLinks(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	if tx, err := s.store.GetTransaction(r.Context(), id); err != nil || tx.Deleted {
		writeErr(w, http.StatusNotFound, errors.New("transaction not found"))
		return
	}
	links, err := s.store.ListTransactionLinks(r.Context(), id, "")
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	writeListJSON(w, links, len(links))
}

func (s *Server) getTransactionLink(w http.ResponseWriter, r *http.Request) {
	link, err := s.store.GetTransactionLink(r.Context(), chi.URLParam(r, "id"))
	if err != nil {
		writeErr(w, http.StatusNotFound, err)
		return
	}
	writeJSON(w, http.StatusOK, link)
}

func (s *Server) deleteTransactionLink(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	if _, err := s.store.GetTransactionLink(r.Context(), id); err != nil {
		writeErr(w, http.StatusNotFound, err)
		return
	}
	if err := s.store.DeleteTransactionLink(r.Context(), id); err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	s.audit(r, "transaction_link.deleted", "transaction_link", id, "")
	w.WriteHeader(http.StatusNoContent)
}
