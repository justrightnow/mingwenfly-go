package domain

import (
	"strings"
	"time"
)

// AccountType represents the primary account classes used by Firefly III.
type AccountType string

const (
	AccountAsset      AccountType = "asset"
	AccountCash       AccountType = "cash"
	AccountExpense    AccountType = "expense"
	AccountRevenue    AccountType = "revenue"
	AccountLiability  AccountType = "liability"
	AccountDebt       AccountType = "debt"
	AccountLoan       AccountType = "loan"
	AccountMortgage   AccountType = "mortgage"
	AccountCreditCard AccountType = "credit_card"
)

func (a AccountType) Valid() bool {
	switch a {
	case AccountAsset, AccountCash, AccountExpense, AccountRevenue, AccountLiability,
		AccountDebt, AccountLoan, AccountMortgage, AccountCreditCard:
		return true
	default:
		return false
	}
}

// TransactionType represents supported money movements.
type TransactionType string

const (
	TxWithdrawal     TransactionType = "withdrawal"
	TxDeposit        TransactionType = "deposit"
	TxTransfer       TransactionType = "transfer"
	TxOpening        TransactionType = "opening_balance"
	TxReconciliation TransactionType = "reconciliation"
)

func (t TransactionType) Valid() bool {
	switch t {
	case TxWithdrawal, TxDeposit, TxTransfer, TxOpening, TxReconciliation:
		return true
	default:
		return false
	}
}

// Account is a ledger account. Balance is stored as a decimal string in persistence.
type Account struct {
	ID              string      `json:"id"`
	Name            string      `json:"name"`
	Type            AccountType `json:"type"`
	Currency        string      `json:"currency"`
	InitialBalance  string      `json:"initial_balance"`
	Balance         string      `json:"balance"`
	IncludeNetWorth bool        `json:"include_net_worth"`
	Active          bool        `json:"active"`
	CreatedAt       time.Time   `json:"created_at"`
}

// Category groups transactions by purpose.
type Category struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

// Tag is a flexible label attached to transactions.
type Tag struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

// BudgetLimit defines a spending cap for a date range.
type BudgetLimit struct {
	ID               string    `json:"id"`
	Name             string    `json:"name"`
	Amount           string    `json:"amount"`
	Currency         string    `json:"currency"`
	StartDate        time.Time `json:"start_date"`
	EndDate          time.Time `json:"end_date"`
	Active           bool      `json:"active"`
	Notes            string    `json:"notes,omitempty"`
	AutoBudgetType   string    `json:"auto_budget_type,omitempty"`
	AutoBudgetAmount string    `json:"auto_budget_amount,omitempty"`
	AutoBudgetPeriod string    `json:"auto_budget_period,omitempty"`
}

// RuleTrigger is one condition of a rule.
type RuleTrigger struct {
	Field    string `json:"field"`
	Operator string `json:"operator"`
	Value    string `json:"value"`
}

// RuleAction is one mutation performed by a matching rule.
type RuleAction struct {
	Field string `json:"field"`
	Value string `json:"value"`
}

// Rule automatically changes a transaction field when its triggers match.
// Field/Operator/Value and ActionField/ActionValue are the deprecated legacy
// single trigger/action representation mirrored from the first entry in
// Triggers/Actions; new clients should send Triggers/Actions only.
type Rule struct {
	ID             string        `json:"id"`
	Name           string        `json:"name"`
	Field          string        `json:"field"`
	Operator       string        `json:"operator"`
	Value          string        `json:"value"`
	ActionField    string        `json:"action_field"`
	ActionValue    string        `json:"action_value"`
	Enabled        bool          `json:"enabled"`
	Priority       int           `json:"priority"`
	RuleGroupID    string        `json:"rule_group_id,omitempty"`
	StopProcessing bool          `json:"stop_processing"`
	AnyTrigger     bool          `json:"any_trigger"`
	Triggers       []RuleTrigger `json:"triggers,omitempty"`
	Actions        []RuleAction  `json:"actions,omitempty"`
}

// Recurrence is a scheduled transaction template. RepeatType/RepeatEvery are
// authoritative; IntervalDays is deprecated and mirrors RepeatEvery for n_days.
type Recurrence struct {
	ID                   string          `json:"id"`
	Name                 string          `json:"name"`
	Type                 TransactionType `json:"type"`
	SourceID             string          `json:"source_id"`
	TargetID             string          `json:"target_id"`
	Amount               string          `json:"amount"`
	Currency             string          `json:"currency"`
	Description          string          `json:"description"`
	CategoryID           string          `json:"category_id,omitempty"`
	StartDate            time.Time       `json:"start_date"`
	IntervalDays         int             `json:"interval_days"`
	NextDate             time.Time       `json:"next_date"`
	Active               bool            `json:"active"`
	RepeatType           string          `json:"repeat_type"`
	RepeatEvery          int             `json:"repeat_every"`
	RepeatUntil          time.Time       `json:"repeat_until,omitempty"`
	RemainingRepetitions int             `json:"remaining_repetitions"`
}

// Transaction is one balanced journal line. A group of one or more mirrored pairs
// of lines forms a complete movement; splits add multiple pairs to the same group.
type Transaction struct {
	ID           string            `json:"id"`
	GroupID      string            `json:"group_id"`
	PairID       string            `json:"pair_id,omitempty"`
	Type         TransactionType   `json:"type"`
	SourceID     string            `json:"source_id"`
	TargetID     string            `json:"target_id"`
	Amount       Money             `json:"amount"`
	Description  string            `json:"description"`
	Date         time.Time         `json:"date"`
	CategoryID   string            `json:"category_id,omitempty"`
	TagIDs       []string          `json:"tag_ids,omitempty"`
	BudgetID     string            `json:"budget_id,omitempty"`
	ExternalID   string            `json:"external_id,omitempty"`
	Notes        string            `json:"notes,omitempty"`
	PiggyBankID  string            `json:"piggy_bank_id,omitempty"`
	Cleared      bool              `json:"cleared"`
	Reconciled   bool              `json:"reconciled"`
	RecurrenceID string            `json:"recurrence_id,omitempty"`
	CreatedAt    time.Time         `json:"created_at"`
	UpdatedAt    time.Time         `json:"updated_at,omitempty"`
	Links        []TransactionLink `json:"links,omitempty"`
	// Deleted reports whether the journal line is soft-deleted. It is internal
	// state and not serialized to API clients.
	Deleted bool `json:"-"`
}

// PairKey identifies the two mirrored journal lines of one movement. Transaction
// splits share a GroupID but have distinct PairKeys.
func (t Transaction) PairKey() string {
	if t.PairID != "" {
		return "pair\x00" + t.PairID
	}
	// Legacy rows created before PairID existed fall back to the movement
	// fields. Identical splits in the same group remain indistinguishable only
	// for those historical rows.
	return strings.Join([]string{
		t.GroupID, string(t.Type), t.SourceID, t.TargetID,
		t.Amount.Amount.String(), t.Amount.Currency, t.CategoryID, t.BudgetID, t.Description, t.Notes,
	}, "\x00")
}

// TransactionLink relates two transactions (refund, related, duplicate, ...).
type TransactionLink struct {
	ID        string    `json:"id"`
	FromID    string    `json:"from_id"`
	ToID      string    `json:"to_id"`
	LinkType  string    `json:"link_type"`
	Notes     string    `json:"notes,omitempty"`
	CreatedAt time.Time `json:"created_at"`
}

// PiggyBank tracks money set aside towards a named goal.
type PiggyBank struct {
	ID            string    `json:"id"`
	Name          string    `json:"name"`
	AccountID     string    `json:"account_id"`
	TargetAmount  string    `json:"target_amount,omitempty"`
	Currency      string    `json:"currency"`
	CurrentAmount string    `json:"current_amount"`
	StartDate     time.Time `json:"start_date,omitempty"`
	TargetDate    time.Time `json:"target_date,omitempty"`
	Notes         string    `json:"notes,omitempty"`
	Active        bool      `json:"active"`
}

// AuditEntry records a user-visible change to a finance object.
type AuditEntry struct {
	ID         string    `json:"id"`
	Action     string    `json:"action"`
	ObjectType string    `json:"object_type"`
	ObjectID   string    `json:"object_id"`
	Actor      string    `json:"actor,omitempty"`
	Metadata   string    `json:"metadata,omitempty"`
	CreatedAt  time.Time `json:"created_at"`
}

// ExchangeRate is the value of one unit of source currency in target currency.
type ExchangeRate struct {
	ID        string    `json:"id"`
	Source    string    `json:"source"`
	Target    string    `json:"target"`
	Rate      string    `json:"rate"`
	Date      time.Time `json:"date"`
	Provider  string    `json:"provider,omitempty"`
	CreatedAt time.Time `json:"created_at"`
}

// Attachment is a file stored against a finance object.
type Attachment struct {
	ID          string    `json:"id"`
	ObjectType  string    `json:"object_type"`
	ObjectID    string    `json:"object_id"`
	Filename    string    `json:"filename"`
	ContentType string    `json:"content_type"`
	Size        int64     `json:"size"`
	CreatedAt   time.Time `json:"created_at"`
}

// APIToken is a revocable bearer credential.
type APIToken struct {
	ID        string    `json:"id"`
	Name      string    `json:"name"`
	Revoked   bool      `json:"revoked"`
	CreatedAt time.Time `json:"created_at"`
}

// RuleGroup is a named collection of rules evaluated together.
type RuleGroup struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	Description string `json:"description,omitempty"`
	Active      bool   `json:"active"`
}

// Webhook is a configured outbound event subscription.
type Webhook struct {
	ID        string    `json:"id"`
	Name      string    `json:"name"`
	URL       string    `json:"url"`
	Secret    string    `json:"secret,omitempty"`
	Events    []string  `json:"events"`
	Active    bool      `json:"active"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at,omitempty"`
}

// WebhookDelivery records one webhook delivery attempt.
type WebhookDelivery struct {
	ID           string    `json:"id"`
	WebhookID    string    `json:"webhook_id"`
	Event        string    `json:"event"`
	URL          string    `json:"url"`
	Payload      string    `json:"payload"`
	StatusCode   int       `json:"status_code"`
	ResponseBody string    `json:"response_body,omitempty"`
	Error        string    `json:"error,omitempty"`
	Success      bool      `json:"success"`
	Attempts     int       `json:"attempts"`
	DurationMS   int64     `json:"duration_ms"`
	CreatedAt    time.Time `json:"created_at"`
}

// Notification is an in-app message for the user.
type Notification struct {
	ID        string    `json:"id"`
	Title     string    `json:"title"`
	Message   string    `json:"message"`
	Type      string    `json:"type"`
	Read      bool      `json:"read"`
	CreatedAt time.Time `json:"created_at"`
}

// User is an authenticated account profile.
type User struct {
	ID          string    `json:"id"`
	Email       string    `json:"email"`
	Role        string    `json:"role"`
	TOTPEnabled bool      `json:"totp_enabled"`
	CreatedAt   time.Time `json:"created_at"`
}
