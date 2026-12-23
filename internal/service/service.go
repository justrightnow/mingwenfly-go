// Package service contains the application services that orchestrate domain
// rules, persistence and side effects. HTTP handlers in internal/api decode
// requests, call these services and encode responses.
package service

import (
	"errors"
	"net/http"
	"sync"

	"github.com/justrightnow/mingwenfly-go/internal/mailbox"
	"github.com/justrightnow/mingwenfly-go/internal/mailoauth"
	"github.com/justrightnow/mingwenfly-go/internal/notify"
	"github.com/justrightnow/mingwenfly-go/internal/store"
)

// ErrorKind classifies application errors so transport layers can map them.
type ErrorKind int

const (
	KindValidation ErrorKind = iota + 1
	KindNotFound
	KindConflict
	KindUpstream
	KindInternal
)

// Error is a typed application error.
type Error struct {
	Kind ErrorKind
	Err  error
}

func (e *Error) Error() string { return e.Err.Error() }
func (e *Error) Unwrap() error { return e.Err }

func Validation(err error) error {
	if err == nil {
		return nil
	}
	return &Error{Kind: KindValidation, Err: err}
}

func NotFound(err error) error {
	if err == nil {
		return nil
	}
	return &Error{Kind: KindNotFound, Err: err}
}

func Conflict(err error) error {
	if err == nil {
		return nil
	}
	return &Error{Kind: KindConflict, Err: err}
}

func Upstream(err error) error {
	if err == nil {
		return nil
	}
	return &Error{Kind: KindUpstream, Err: err}
}

func Internal(err error) error {
	if err == nil {
		return nil
	}
	return &Error{Kind: KindInternal, Err: err}
}

// KindOf returns the application error kind, defaulting to internal.
func KindOf(err error) ErrorKind {
	var appErr *Error
	if errors.As(err, &appErr) {
		return appErr.Kind
	}
	return KindInternal
}

// Status maps an application error to an HTTP status code.
func Status(err error) int {
	switch KindOf(err) {
	case KindValidation:
		return http.StatusBadRequest
	case KindNotFound:
		return http.StatusNotFound
	case KindConflict:
		return http.StatusConflict
	case KindUpstream:
		return http.StatusBadGateway
	default:
		return http.StatusInternalServerError
	}
}

// Service owns application-level dependencies and the domain services.
type Service struct {
	Store       *store.Store
	Webhook     *notify.Webhook
	MailKey     []byte
	MailFetcher mailbox.Fetcher
	MailOAuth   *mailoauth.Client
	mailSyncMu  *sync.Mutex

	Transactions TransactionService
	Imports      ImportService
	Rules        RuleService
	Mail         MailService
	Recurrences  RecurrenceService
	Budgets      BudgetService
}

// New constructs a Service and binds its domain services.
func New(st *store.Store, webhook *notify.Webhook) *Service {
	s := &Service{
		Store:       st,
		Webhook:     webhook,
		mailSyncMu:  &sync.Mutex{},
		MailFetcher: mailbox.NewIMAPFetcher(),
		MailOAuth:   mailoauth.New(mailoauth.DefaultConfig("", "", "", "", "")),
	}
	s.rebind()
	return s
}

func (s *Service) rebind() {
	s.Transactions = TransactionService{s}
	s.Imports = ImportService{s}
	s.Rules = RuleService{s}
	s.Mail = MailService{s}
	s.Recurrences = RecurrenceService{s}
	s.Budgets = BudgetService{s}
}

// WithStore returns a shallow clone bound to another Store (for example one
// scoped with Store.ForOwner). Shared mail/OAuth state and mutex remain shared.
func (s *Service) WithStore(st *store.Store) *Service {
	clone := *s
	clone.Store = st
	clone.rebind()
	return &clone
}

// ForOwner returns a clone whose Store is explicitly scoped to owner.
func (s *Service) ForOwner(owner string) *Service {
	return s.WithStore(s.Store.ForOwner(owner))
}
