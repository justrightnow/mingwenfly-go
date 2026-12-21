package store

import (
	"context"
	"database/sql"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/google/uuid"
	_ "github.com/jackc/pgx/v5/stdlib"
	"github.com/shopspring/decimal"
	_ "modernc.org/sqlite"

	"github.com/justrightnow/mingwenfly-go/internal/domain"
)

//go:embed schema.sql
var schema string

//go:embed schema_postgres.sql
var pgSchema string

// Store persists finance data.
type Store struct {
	db          *sql.DB
	pg          bool
	hasUsers    bool
	requireAuth bool
}

func Open(ctx context.Context, driver, dsn string) (*Store, error) {
	switch driver {
	case "sqlite":
		if dsn != ":memory:" {
			if err := os.MkdirAll(filepath.Dir(dsn), 0o755); err != nil {
				return nil, fmt.Errorf("create data dir: %w", err)
			}
		}
		db, err := sql.Open("sqlite", dsn)
		if err != nil {
			return nil, err
		}
		db.SetMaxOpenConns(1)
		if _, err := db.ExecContext(ctx, schema); err != nil {
			return nil, fmt.Errorf("init sqlite schema: %w", err)
		}
		st := &Store{db: db}
		if err := st.migrate(ctx); err != nil {
			return nil, fmt.Errorf("migrate sqlite schema: %w", err)
		}
		st.hasUsers = st.hasAnyUser(ctx)
		return st, nil
	case "postgres":
		db, err := sql.Open("pgx", dsn)
		if err != nil {
			return nil, err
		}
		if _, err := db.ExecContext(ctx, pgSchema); err != nil {
			return nil, fmt.Errorf("init postgres schema: %w", err)
		}
		st := &Store{db: db, pg: true}
		if err := st.migrate(ctx); err != nil {
			return nil, fmt.Errorf("migrate postgres schema: %w", err)
		}
		st.hasUsers = st.hasAnyUser(ctx)
		return st, nil
	default:
		return nil, fmt.Errorf("unknown DB_DRIVER %q", driver)
	}
}

func (s *Store) Close() {
	if s.db != nil {
		_ = s.db.Close()
	}
}

func (s *Store) exec(ctx context.Context, query string, args ...any) error {
	query = s.bind(query)
	_, err := s.db.ExecContext(ctx, query, args...)
	return err
}

func (s *Store) bind(query string) string {
	if !s.pg {
		return query
	}
	return strings.ReplaceAll(query, "?", "$")
}

// migrate adds columns introduced after the initial schema to existing
// databases. CREATE TABLE IF NOT EXISTS does not alter existing tables.
func (s *Store) migrate(ctx context.Context) error {
	columns := []struct {
		table, column, ddl string
	}{
		{"budgets", "active", "INTEGER NOT NULL DEFAULT 1"},
		{"budgets", "notes", "TEXT NOT NULL DEFAULT ''"},
		{"budgets", "auto_budget_type", "TEXT NOT NULL DEFAULT 'none'"},
		{"budgets", "auto_budget_amount", "TEXT NOT NULL DEFAULT ''"},
		{"budgets", "auto_budget_period", "TEXT NOT NULL DEFAULT ''"},
		{"rules", "rule_group_id", "TEXT"},
		{"rules", "stop_processing", "INTEGER NOT NULL DEFAULT 0"},
		{"rules", "any_trigger", "INTEGER NOT NULL DEFAULT 0"},
		{"rules", "triggers_json", "TEXT NOT NULL DEFAULT ''"},
		{"rules", "actions_json", "TEXT NOT NULL DEFAULT ''"},
		{"recurrences", "repeat_type", "TEXT NOT NULL DEFAULT 'n_days'"},
		{"recurrences", "repeat_every", "INTEGER NOT NULL DEFAULT 1"},
		{"recurrences", "repeat_until", "TEXT"},
		{"recurrences", "remaining_repetitions", "INTEGER NOT NULL DEFAULT 0"},
		{"accounts", "owner_id", "TEXT NOT NULL DEFAULT ''"},
		{"categories", "owner_id", "TEXT NOT NULL DEFAULT ''"},
		{"tags", "owner_id", "TEXT NOT NULL DEFAULT ''"},
		{"budgets", "owner_id", "TEXT NOT NULL DEFAULT ''"},
		{"transactions", "owner_id", "TEXT NOT NULL DEFAULT ''"},
		{"piggy_banks", "owner_id", "TEXT NOT NULL DEFAULT ''"},
		{"audit_log", "owner_id", "TEXT NOT NULL DEFAULT ''"},
		{"rules", "owner_id", "TEXT NOT NULL DEFAULT ''"},
		{"recurrences", "owner_id", "TEXT NOT NULL DEFAULT ''"},
		{"attachments", "owner_id", "TEXT NOT NULL DEFAULT ''"},
		{"rule_groups", "owner_id", "TEXT NOT NULL DEFAULT ''"},
		{"webhooks", "owner_id", "TEXT NOT NULL DEFAULT ''"},
		{"webhook_deliveries", "owner_id", "TEXT NOT NULL DEFAULT ''"},
		{"webhook_deliveries", "attempts", "INTEGER NOT NULL DEFAULT 1"},
		{"notifications", "owner_id", "TEXT NOT NULL DEFAULT ''"},
		{"transactions", "reconciled", "INTEGER NOT NULL DEFAULT 0"},
		{"transaction_links", "owner_id", "TEXT NOT NULL DEFAULT ''"},
	}
	for _, c := range columns {
		if err := s.ensureColumn(ctx, c.table, c.column, c.ddl); err != nil {
			return err
		}
	}
	indexes := []string{
		`CREATE UNIQUE INDEX IF NOT EXISTS idx_categories_owner_name ON categories(owner_id, name)`,
		`CREATE UNIQUE INDEX IF NOT EXISTS idx_tags_owner_name ON tags(owner_id, name)`,
		`CREATE UNIQUE INDEX IF NOT EXISTS idx_rule_groups_owner_name ON rule_groups(owner_id, name)`,
	}
	for _, table := range []string{"accounts", "categories", "tags", "budgets", "transactions", "piggy_banks", "audit_log", "rules", "recurrences", "attachments", "rule_groups", "webhooks", "webhook_deliveries", "notifications", "transaction_links"} {
		indexes = append(indexes, `CREATE INDEX IF NOT EXISTS idx_`+table+`_owner ON `+table+`(owner_id)`)
	}
	for _, statement := range indexes {
		if _, err := s.db.ExecContext(ctx, statement); err != nil {
			return err
		}
	}
	return nil
}

func (s *Store) ensureColumn(ctx context.Context, table, column, ddl string) error {
	var exists bool
	if s.pg {
		err := s.db.QueryRowContext(ctx,
			`SELECT EXISTS (SELECT 1 FROM information_schema.columns WHERE table_name=$1 AND column_name=$2)`,
			table, column).Scan(&exists)
		if err != nil {
			return err
		}
	} else {
		rows, err := s.db.QueryContext(ctx, `PRAGMA table_info(`+table+`)`)
		if err != nil {
			return err
		}
		for rows.Next() {
			var cid, notNull, pk int
			var name, typ string
			var dflt sql.NullString
			if err := rows.Scan(&cid, &name, &typ, &notNull, &dflt, &pk); err != nil {
				rows.Close()
				return err
			}
			if name == column {
				exists = true
			}
		}
		if err := rows.Err(); err != nil {
			rows.Close()
			return err
		}
		rows.Close()
	}
	if exists {
		return nil
	}
	_, err := s.db.ExecContext(ctx, `ALTER TABLE `+table+` ADD COLUMN `+column+` `+ddl)
	return err
}

func (s *Store) CreateAccount(ctx context.Context, in domain.Account) (domain.Account, error) {
	if !in.Type.Valid() {
		return domain.Account{}, fmt.Errorf("invalid account type")
	}
	if in.ID == "" {
		in.ID = uuid.NewString()
	}
	in.CreatedAt = time.Now().UTC()
	if in.InitialBalance == "" {
		in.InitialBalance = "0"
	}
	d, err := decimal.NewFromString(in.InitialBalance)
	if err != nil {
		return domain.Account{}, fmt.Errorf("invalid initial balance: %w", err)
	}
	in.Balance = d.StringFixed(2)
	err = s.exec(ctx, `INSERT INTO accounts
        (id,owner_id,name,type,currency,initial_balance,balance,include_net_worth,active,created_at)
        VALUES (?,?,?,?,?,?,?,?,?,?)`,
		in.ID, s.owner(ctx), in.Name, string(in.Type), in.Currency, in.InitialBalance, in.Balance, in.IncludeNetWorth, in.Active, in.CreatedAt.Format(time.RFC3339Nano))
	return in, err
}

func (s *Store) ListAccounts(ctx context.Context) ([]domain.Account, error) {
	rows, err := s.query(ctx, `SELECT id,name,type,currency,initial_balance,balance,include_net_worth,active,created_at FROM accounts WHERE owner_id=? ORDER BY name`, s.owner(ctx))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []domain.Account
	for rows.Next() {
		var a domain.Account
		var typ, created string
		var include, active int
		if err := rows.Scan(&a.ID, &a.Name, &typ, &a.Currency, &a.InitialBalance, &a.Balance, &include, &active, &created); err != nil {
			return nil, err
		}
		a.Type = domain.AccountType(typ)
		a.IncludeNetWorth = include != 0
		a.Active = active != 0
		a.CreatedAt, _ = time.Parse(time.RFC3339Nano, created)
		out = append(out, a)
	}
	return out, rows.Err()
}

func (s *Store) GetAccount(ctx context.Context, id string) (domain.Account, error) {
	row := s.queryRow(ctx, `SELECT id,name,type,currency,initial_balance,balance,include_net_worth,active,created_at FROM accounts WHERE id=? AND owner_id=?`, id, s.owner(ctx))
	var a domain.Account
	var typ, created string
	var include, active int
	if err := row.Scan(&a.ID, &a.Name, &typ, &a.Currency, &a.InitialBalance, &a.Balance, &include, &active, &created); err != nil {
		return domain.Account{}, err
	}
	a.Type = domain.AccountType(typ)
	a.IncludeNetWorth = include != 0
	a.Active = active != 0
	a.CreatedAt, _ = time.Parse(time.RFC3339Nano, created)
	return a, nil
}

func (s *Store) DeleteAccount(ctx context.Context, id string) error {
	return s.exec(ctx, `DELETE FROM accounts WHERE id=? AND owner_id=?`, id, s.owner(ctx))
}

func (s *Store) CreateCategory(ctx context.Context, c domain.Category) (domain.Category, error) {
	if c.ID == "" {
		c.ID = uuid.NewString()
	}
	return c, s.exec(ctx, `INSERT INTO categories(id,owner_id,name) VALUES (?,?,?)`, c.ID, s.owner(ctx), c.Name)
}

func (s *Store) ListCategories(ctx context.Context) ([]domain.Category, error) {
	rows, err := s.query(ctx, `SELECT id,name FROM categories WHERE owner_id=? ORDER BY name`, s.owner(ctx))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []domain.Category
	for rows.Next() {
		var c domain.Category
		if err := rows.Scan(&c.ID, &c.Name); err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

func (s *Store) CreateTag(ctx context.Context, t domain.Tag) (domain.Tag, error) {
	if t.ID == "" {
		t.ID = uuid.NewString()
	}
	return t, s.exec(ctx, `INSERT INTO tags(id,owner_id,name) VALUES (?,?,?)`, t.ID, s.owner(ctx), t.Name)
}

func (s *Store) ListTags(ctx context.Context) ([]domain.Tag, error) {
	rows, err := s.query(ctx, `SELECT id,name FROM tags WHERE owner_id=? ORDER BY name`, s.owner(ctx))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []domain.Tag
	for rows.Next() {
		var t domain.Tag
		if err := rows.Scan(&t.ID, &t.Name); err != nil {
			return nil, err
		}
		out = append(out, t)
	}
	return out, rows.Err()
}

func (s *Store) CreateBudget(ctx context.Context, b domain.BudgetLimit) (domain.BudgetLimit, error) {
	if b.ID == "" {
		b.ID = uuid.NewString()
	}
	if b.AutoBudgetType == "" {
		b.AutoBudgetType = "none"
	}
	err := s.exec(ctx, `INSERT INTO budgets(id,owner_id,name,amount,currency,start_date,end_date,active,notes,auto_budget_type,auto_budget_amount,auto_budget_period) VALUES (?,?,?,?,?,?,?,?,?,?,?,?)`,
		b.ID, s.owner(ctx), b.Name, b.Amount, b.Currency, b.StartDate.Format(time.RFC3339), b.EndDate.Format(time.RFC3339), b.Active, b.Notes,
		b.AutoBudgetType, b.AutoBudgetAmount, b.AutoBudgetPeriod)
	return b, err
}

func (s *Store) ListBudgets(ctx context.Context) ([]domain.BudgetLimit, error) {
	rows, err := s.query(ctx, `SELECT id,name,amount,currency,start_date,end_date,active,notes,auto_budget_type,auto_budget_amount,auto_budget_period FROM budgets WHERE owner_id=? ORDER BY start_date`, s.owner(ctx))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []domain.BudgetLimit
	for rows.Next() {
		var b domain.BudgetLimit
		var start, end string
		var active int
		if err := rows.Scan(&b.ID, &b.Name, &b.Amount, &b.Currency, &start, &end, &active, &b.Notes, &b.AutoBudgetType, &b.AutoBudgetAmount, &b.AutoBudgetPeriod); err != nil {
			return nil, err
		}
		b.StartDate, _ = time.Parse(time.RFC3339, start)
		b.EndDate, _ = time.Parse(time.RFC3339, end)
		b.Active = active != 0
		out = append(out, b)
	}
	return out, rows.Err()
}

func (s *Store) GetBudget(ctx context.Context, id string) (domain.BudgetLimit, error) {
	row := s.queryRow(ctx, `SELECT id,name,amount,currency,start_date,end_date,active,notes,auto_budget_type,auto_budget_amount,auto_budget_period FROM budgets WHERE id=? AND owner_id=?`, id, s.owner(ctx))
	var b domain.BudgetLimit
	var start, end string
	var active int
	if err := row.Scan(&b.ID, &b.Name, &b.Amount, &b.Currency, &start, &end, &active, &b.Notes, &b.AutoBudgetType, &b.AutoBudgetAmount, &b.AutoBudgetPeriod); err != nil {
		return domain.BudgetLimit{}, err
	}
	b.StartDate, _ = time.Parse(time.RFC3339, start)
	b.EndDate, _ = time.Parse(time.RFC3339, end)
	b.Active = active != 0
	return b, nil
}

func (s *Store) CreateTransactions(ctx context.Context, txs []domain.Transaction) error {
	if len(txs) == 0 {
		return nil
	}
	for _, tx := range txs {
		if err := s.exec(ctx, `INSERT INTO transactions
            (id,owner_id,group_id,type,source_id,target_id,amount,currency,description,tx_date,category_id,budget_id,external_id,notes,piggy_bank_id,cleared,reconciled,recurrence_id,created_at,updated_at,deleted_at)
            VALUES (?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?)`,
			tx.ID, s.owner(ctx), tx.GroupID, string(tx.Type), tx.SourceID, tx.TargetID, tx.Amount.String(), tx.Amount.Currency,
			tx.Description, tx.Date.Format(time.RFC3339), nullString(tx.CategoryID), nullString(tx.BudgetID),
			nullString(tx.ExternalID), tx.Notes, nullString(tx.PiggyBankID), tx.Cleared, tx.Reconciled, nullString(tx.RecurrenceID),
			tx.CreatedAt.Format(time.RFC3339Nano), nullString(tx.UpdatedAt.Format(time.RFC3339Nano)), nil); err != nil {
			return err
		}
		for _, tagID := range tx.TagIDs {
			if err := s.exec(ctx, `INSERT INTO transaction_tags(transaction_id,tag_id) VALUES (?,?) ON CONFLICT DO NOTHING`, tx.ID, tagID); err != nil {
				return err
			}
		}
	}
	return nil
}

func (s *Store) GetTransaction(ctx context.Context, id string) (domain.Transaction, error) {
	var tx domain.Transaction
	var typ, amount, currency, date, created string
	var category, budget, externalID, piggyBankID, recurrenceID, updated, deleted sql.NullString
	var notes string
	var cleared, reconciled int
	err := s.queryRow(ctx, `SELECT id,group_id,type,source_id,target_id,amount,currency,description,tx_date,category_id,budget_id,external_id,notes,piggy_bank_id,cleared,reconciled,recurrence_id,created_at,updated_at,deleted_at FROM transactions WHERE id=? AND owner_id=?`, id, s.owner(ctx)).
		Scan(&tx.ID, &tx.GroupID, &typ, &tx.SourceID, &tx.TargetID, &amount, &currency, &tx.Description, &date, &category, &budget, &externalID, &notes, &piggyBankID, &cleared, &reconciled, &recurrenceID, &created, &updated, &deleted)
	if err != nil {
		return domain.Transaction{}, err
	}
	tx.Type = domain.TransactionType(typ)
	tx.Amount, err = domain.NewMoney(amount, currency)
	if err != nil {
		return domain.Transaction{}, err
	}
	tx.Date, _ = time.Parse(time.RFC3339, date)
	tx.CreatedAt, _ = time.Parse(time.RFC3339Nano, created)
	tx.CategoryID = category.String
	tx.BudgetID = budget.String
	tx.ExternalID = externalID.String
	tx.Notes = notes
	tx.PiggyBankID = piggyBankID.String
	tx.Cleared = cleared != 0
	tx.Reconciled = reconciled != 0
	tx.RecurrenceID = recurrenceID.String
	if updated.Valid {
		tx.UpdatedAt, _ = time.Parse(time.RFC3339Nano, updated.String)
	}
	tagRows, err := s.query(ctx, `SELECT tag_id FROM transaction_tags WHERE transaction_id=?`, id)
	if err != nil {
		return domain.Transaction{}, err
	}
	defer tagRows.Close()
	for tagRows.Next() {
		var tagID string
		if err := tagRows.Scan(&tagID); err != nil {
			return domain.Transaction{}, err
		}
		tx.TagIDs = append(tx.TagIDs, tagID)
	}
	return tx, tagRows.Err()
}

func uniquePairLines(lines []domain.Transaction) []domain.Transaction {
	seen := make(map[string]bool, len(lines)/2)
	out := make([]domain.Transaction, 0, len(lines)/2)
	for _, line := range lines {
		key := line.PairKey()
		if seen[key] {
			continue
		}
		seen[key] = true
		out = append(out, line)
	}
	return out
}

func (s *Store) DeleteTransaction(ctx context.Context, id string) error {
	tx, err := s.GetTransaction(ctx, id)
	if err != nil {
		return err
	}
	all, err := s.ListTransactions(ctx)
	if err != nil {
		return err
	}
	lines := make([]domain.Transaction, 0, 2)
	for _, line := range all {
		if line.GroupID == tx.GroupID {
			lines = append(lines, line)
		}
	}
	if len(lines) == 0 {
		return nil
	}
	deletedAt := time.Now().UTC().Format(time.RFC3339Nano)
	// Soft-delete the whole group (including all splits) and reverse each
	// movement pair once.
	if err := s.exec(ctx, `UPDATE transactions SET deleted_at=?,updated_at=? WHERE group_id=? AND owner_id=? AND deleted_at IS NULL`, deletedAt, deletedAt, tx.GroupID, s.owner(ctx)); err != nil {
		return err
	}
	for _, line := range uniquePairLines(lines) {
		var sourceDelta, targetDelta decimal.Decimal
		switch line.Type {
		case domain.TxWithdrawal, domain.TxTransfer, domain.TxReconciliation:
			sourceDelta, targetDelta = line.Amount.Amount, line.Amount.Amount.Neg()
		case domain.TxDeposit, domain.TxOpening:
			sourceDelta, targetDelta = line.Amount.Amount.Neg(), line.Amount.Amount
		default:
			continue
		}
		if err := s.UpdateBalance(ctx, line.SourceID, sourceDelta); err != nil {
			return err
		}
		if err := s.UpdateBalance(ctx, line.TargetID, targetDelta); err != nil {
			return err
		}
	}
	return nil
}

func (s *Store) ListTransactions(ctx context.Context) ([]domain.Transaction, error) {
	rows, err := s.query(ctx, `SELECT id,group_id,type,source_id,target_id,amount,currency,description,tx_date,category_id,budget_id,external_id,notes,piggy_bank_id,cleared,reconciled,recurrence_id,created_at,updated_at,deleted_at FROM transactions WHERE owner_id=? ORDER BY tx_date DESC, created_at DESC`, s.owner(ctx))
	if err != nil {
		return nil, err
	}
	// Materialize the outer rows before issuing per-transaction tag queries:
	// :memory: SQLite is configured with a single connection.
	type txRow struct {
		id, groupID, typ, sourceID, targetID, amount, currency, description, date, created string
		category, budget, externalID, piggyBankID, recurrenceID, updated, deleted          sql.NullString
		notes                                                                              string
		cleared                                                                            int
		reconciled                                                                         int
	}
	var raw []txRow
	for rows.Next() {
		var r txRow
		if err := rows.Scan(&r.id, &r.groupID, &r.typ, &r.sourceID, &r.targetID, &r.amount, &r.currency, &r.description, &r.date, &r.category, &r.budget, &r.externalID, &r.notes, &r.piggyBankID, &r.cleared, &r.reconciled, &r.recurrenceID, &r.created, &r.updated, &r.deleted); err != nil {
			rows.Close()
			return nil, err
		}
		raw = append(raw, r)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return nil, err
	}
	rows.Close()
	var out []domain.Transaction
	for _, r := range raw {
		if r.deleted.Valid {
			continue
		}
		var tx domain.Transaction
		tx.ID, tx.GroupID, tx.SourceID, tx.TargetID, tx.Description = r.id, r.groupID, r.sourceID, r.targetID, r.description
		tx.Type = domain.TransactionType(r.typ)
		tx.Amount, err = domain.NewMoney(r.amount, r.currency)
		if err != nil {
			return nil, err
		}
		tx.Date, _ = time.Parse(time.RFC3339, r.date)
		tx.CreatedAt, _ = time.Parse(time.RFC3339Nano, r.created)
		tx.CategoryID = r.category.String
		tx.BudgetID = r.budget.String
		tx.ExternalID = r.externalID.String
		tx.Notes = r.notes
		tx.PiggyBankID = r.piggyBankID.String
		tx.Cleared = r.cleared != 0
		tx.Reconciled = r.reconciled != 0
		tx.RecurrenceID = r.recurrenceID.String
		if r.updated.Valid {
			tx.UpdatedAt, _ = time.Parse(time.RFC3339Nano, r.updated.String)
		}
		tagRows, err := s.query(ctx, `SELECT tag_id FROM transaction_tags WHERE transaction_id=?`, tx.ID)
		if err != nil {
			return nil, err
		}
		for tagRows.Next() {
			var id string
			if err := tagRows.Scan(&id); err != nil {
				tagRows.Close()
				return nil, err
			}
			tx.TagIDs = append(tx.TagIDs, id)
		}
		tagRows.Close()
		out = append(out, tx)
	}
	return out, nil
}

func (s *Store) UpdateBalance(ctx context.Context, accountID string, delta decimal.Decimal) error {
	a, err := s.GetAccount(ctx, accountID)
	if err != nil {
		return err
	}
	current, err := decimal.NewFromString(a.Balance)
	if err != nil {
		return err
	}
	next := current.Add(delta).StringFixed(2)
	return s.exec(ctx, `UPDATE accounts SET balance=? WHERE id=? AND owner_id=?`, next, accountID, s.owner(ctx))
}

// TransferBetweenAccounts moves a positive amount from the from account to the to account.
func (s *Store) TransferBetweenAccounts(ctx context.Context, fromID, toID string, delta decimal.Decimal) error {
	from, err := s.GetAccount(ctx, fromID)
	if err != nil {
		return err
	}
	to, err := s.GetAccount(ctx, toID)
	if err != nil {
		return err
	}
	if from.Currency != to.Currency {
		return errors.New("transfer accounts must use the same currency")
	}
	if from.Type != domain.AccountAsset && from.Type != domain.AccountCash {
		return errors.New("source account must be asset or cash")
	}
	if to.Type != domain.AccountAsset && to.Type != domain.AccountCash && to.Type != domain.AccountLiability &&
		to.Type != domain.AccountDebt && to.Type != domain.AccountLoan && to.Type != domain.AccountMortgage && to.Type != domain.AccountCreditCard {
		return errors.New("target account must be asset, cash or liability")
	}
	fromBalance, err := decimal.NewFromString(from.Balance)
	if err != nil {
		return err
	}
	if delta.LessThanOrEqual(decimal.Zero) {
		return errors.New("amount must be positive")
	}
	if fromBalance.LessThan(delta) {
		return errors.New("insufficient funds")
	}
	if err := s.UpdateBalance(ctx, fromID, delta.Neg()); err != nil {
		return err
	}
	return s.UpdateBalance(ctx, toID, delta)
}

func (s *Store) CreateUser(ctx context.Context, email, passwordHash, role string) (string, error) {
	id := uuid.NewString()
	err := s.exec(ctx, `INSERT INTO users(id,email,password_hash,role,created_at) VALUES (?,?,?,?,?)`,
		id, email, passwordHash, role, time.Now().UTC().Format(time.RFC3339Nano))
	if err == nil {
		s.hasUsers = true
	}
	return id, err
}

func (s *Store) HasUsers() bool { return s.hasUsers }

// RequireAuth forces bearer authentication for the lifetime of the store.
func (s *Store) RequireAuth(required bool) { s.requireAuth = required }

func (s *Store) AuthRequired() bool { return s.requireAuth }

func (s *Store) hasAnyUser(ctx context.Context) bool {
	var id string
	return s.db.QueryRowContext(ctx, `SELECT id FROM users LIMIT 1`).Scan(&id) == nil
}

func (s *Store) UserByEmail(ctx context.Context, email string) (string, string, string, error) {
	var id, hash, role string
	err := s.queryRow(ctx, `SELECT id,password_hash,role FROM users WHERE email=?`, email).Scan(&id, &hash, &role)
	return id, hash, role, err
}

func (s *Store) CreateToken(ctx context.Context, userID, name, tokenHash string) (string, error) {
	id := uuid.NewString()
	err := s.exec(ctx, `INSERT INTO api_tokens(id,user_id,name,token_hash,created_at) VALUES (?,?,?,?,?)`,
		id, userID, name, tokenHash, time.Now().UTC().Format(time.RFC3339Nano))
	return id, err
}

func (s *Store) ListTokens(ctx context.Context, userID string) ([]domain.APIToken, error) {
	rows, err := s.query(ctx, `SELECT id,name,revoked,created_at FROM api_tokens WHERE user_id=? ORDER BY created_at DESC`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []domain.APIToken
	for rows.Next() {
		var t domain.APIToken
		var revoked int
		var created string
		if err := rows.Scan(&t.ID, &t.Name, &revoked, &created); err != nil {
			return nil, err
		}
		t.Revoked = revoked != 0
		t.CreatedAt, _ = time.Parse(time.RFC3339Nano, created)
		out = append(out, t)
	}
	return out, rows.Err()
}

func (s *Store) RevokeToken(ctx context.Context, userID, tokenID string) error {
	return s.exec(ctx, `UPDATE api_tokens SET revoked=1 WHERE id=? AND user_id=?`, tokenID, userID)
}

func (s *Store) SetTOTPSecret(ctx context.Context, userID, secret string, enabled bool) error {
	return s.exec(ctx, `UPDATE users SET totp_secret=?,totp_enabled=? WHERE id=?`, nullString(secret), enabled, userID)
}

func (s *Store) UserTOTP(ctx context.Context, userID string) (string, bool, error) {
	var secret sql.NullString
	var enabled int
	err := s.queryRow(ctx, `SELECT totp_secret,totp_enabled FROM users WHERE id=?`, userID).Scan(&secret, &enabled)
	return secret.String, enabled != 0, err
}

func (s *Store) UserByTokenHash(ctx context.Context, tokenHash string) (string, string, error) {
	var userID, role string
	err := s.queryRow(ctx, `SELECT u.id,u.role FROM api_tokens t JOIN users u ON u.id=t.user_id WHERE t.token_hash=? AND t.revoked=0`, tokenHash).Scan(&userID, &role)
	return userID, role, err
}

func (s *Store) CreatePiggyBank(ctx context.Context, in domain.PiggyBank) (domain.PiggyBank, error) {
	if in.ID == "" {
		in.ID = uuid.NewString()
	}
	if in.CurrentAmount == "" {
		in.CurrentAmount = "0"
	}
	if _, err := decimal.NewFromString(in.CurrentAmount); err != nil {
		return domain.PiggyBank{}, fmt.Errorf("invalid current amount: %w", err)
	}
	date := func(t time.Time) any {
		if t.IsZero() {
			return nil
		}
		return t.Format(time.RFC3339)
	}
	err := s.exec(ctx, `INSERT INTO piggy_banks(id,owner_id,name,account_id,target_amount,currency,current_amount,start_date,target_date,notes,active) VALUES (?,?,?,?,?,?,?,?,?,?,?)`,
		in.ID, s.owner(ctx), in.Name, in.AccountID, nullString(in.TargetAmount), in.Currency, in.CurrentAmount,
		date(in.StartDate), date(in.TargetDate), in.Notes, in.Active)
	return in, err
}

func (s *Store) ListPiggyBanks(ctx context.Context) ([]domain.PiggyBank, error) {
	rows, err := s.query(ctx, `SELECT id,name,account_id,target_amount,currency,current_amount,start_date,target_date,notes,active FROM piggy_banks WHERE owner_id=? ORDER BY name`, s.owner(ctx))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []domain.PiggyBank
	for rows.Next() {
		var b domain.PiggyBank
		var target, start, targetDate sql.NullString
		var active int
		if err := rows.Scan(&b.ID, &b.Name, &b.AccountID, &target, &b.Currency, &b.CurrentAmount, &start, &targetDate, &b.Notes, &active); err != nil {
			return nil, err
		}
		b.TargetAmount = target.String
		if start.Valid {
			b.StartDate, _ = time.Parse(time.RFC3339, start.String)
		}
		if targetDate.Valid {
			b.TargetDate, _ = time.Parse(time.RFC3339, targetDate.String)
		}
		b.Active = active != 0
		out = append(out, b)
	}
	return out, rows.Err()
}

func (s *Store) UpdatePiggyBankAmount(ctx context.Context, id string, delta decimal.Decimal) (domain.PiggyBank, error) {
	items, err := s.ListPiggyBanks(ctx)
	if err != nil {
		return domain.PiggyBank{}, err
	}
	for _, b := range items {
		if b.ID != id {
			continue
		}
		current, err := decimal.NewFromString(b.CurrentAmount)
		if err != nil {
			return domain.PiggyBank{}, err
		}
		next := current.Add(delta)
		if next.LessThan(decimal.Zero) {
			return domain.PiggyBank{}, errors.New("piggy bank cannot have a negative balance")
		}
		b.CurrentAmount = next.StringFixed(2)
		if err := s.exec(ctx, `UPDATE piggy_banks SET current_amount=? WHERE id=? AND owner_id=?`, b.CurrentAmount, id, s.owner(ctx)); err != nil {
			return domain.PiggyBank{}, err
		}
		return b, nil
	}
	return domain.PiggyBank{}, errors.New("piggy bank not found")
}

func (s *Store) CreateAuditEntry(ctx context.Context, actor, action, objectType, objectID, metadata string) error {
	return s.exec(ctx, `INSERT INTO audit_log(id,owner_id,action,object_type,object_id,actor,metadata,created_at) VALUES (?,?,?,?,?,?,?,?)`,
		uuid.NewString(), s.owner(ctx), action, objectType, objectID, nullString(actor), nullString(metadata), time.Now().UTC().Format(time.RFC3339Nano))
}

func (s *Store) ListAuditEntries(ctx context.Context) ([]domain.AuditEntry, error) {
	rows, err := s.query(ctx, `SELECT id,action,object_type,object_id,actor,metadata,created_at FROM audit_log WHERE owner_id=? ORDER BY created_at DESC`, s.owner(ctx))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []domain.AuditEntry
	for rows.Next() {
		var e domain.AuditEntry
		var actor, metadata sql.NullString
		var created string
		if err := rows.Scan(&e.ID, &e.Action, &e.ObjectType, &e.ObjectID, &actor, &metadata, &created); err != nil {
			return nil, err
		}
		e.Actor, e.Metadata = actor.String, metadata.String
		e.CreatedAt, _ = time.Parse(time.RFC3339Nano, created)
		out = append(out, e)
	}
	return out, rows.Err()
}

func ruleJSON(r domain.Rule) (triggers, actions string) {
	if len(r.Triggers) > 0 {
		if raw, err := json.Marshal(r.Triggers); err == nil {
			triggers = string(raw)
		}
	}
	if len(r.Actions) > 0 {
		if raw, err := json.Marshal(r.Actions); err == nil {
			actions = string(raw)
		}
	}
	return triggers, actions
}

func decodeRuleJSON(r *domain.Rule, triggers, actions string) {
	if triggers != "" {
		_ = json.Unmarshal([]byte(triggers), &r.Triggers)
	}
	if actions != "" {
		_ = json.Unmarshal([]byte(actions), &r.Actions)
	}
}

func (s *Store) CreateRule(ctx context.Context, r domain.Rule) (domain.Rule, error) {
	if r.ID == "" {
		r.ID = uuid.NewString()
	}
	if r.Priority == 0 {
		r.Priority = 100
	}
	triggers, actions := ruleJSON(r)
	err := s.exec(ctx, `INSERT INTO rules(id,owner_id,name,field,operator,value,action_field,action_value,enabled,priority,rule_group_id,stop_processing,any_trigger,triggers_json,actions_json) VALUES (?,?,?,?,?,?,?,?,?,?,?,?,?,?,?)`,
		r.ID, s.owner(ctx), r.Name, r.Field, r.Operator, r.Value, r.ActionField, r.ActionValue, r.Enabled, r.Priority,
		nullString(r.RuleGroupID), r.StopProcessing, r.AnyTrigger, triggers, actions)
	return r, err
}

func (s *Store) GetRule(ctx context.Context, id string) (domain.Rule, error) {
	row := s.queryRow(ctx, `SELECT id,name,field,operator,value,action_field,action_value,enabled,priority,rule_group_id,stop_processing,any_trigger,triggers_json,actions_json FROM rules WHERE id=? AND owner_id=?`, id, s.owner(ctx))
	var r domain.Rule
	var enabled, stop, any int
	var group sql.NullString
	var triggers, actions string
	if err := row.Scan(&r.ID, &r.Name, &r.Field, &r.Operator, &r.Value, &r.ActionField, &r.ActionValue, &enabled, &r.Priority, &group, &stop, &any, &triggers, &actions); err != nil {
		return domain.Rule{}, err
	}
	r.Enabled = enabled != 0
	r.StopProcessing = stop != 0
	r.AnyTrigger = any != 0
	r.RuleGroupID = group.String
	decodeRuleJSON(&r, triggers, actions)
	return r, nil
}

func (s *Store) ListRules(ctx context.Context) ([]domain.Rule, error) {
	rows, err := s.query(ctx, `SELECT id,name,field,operator,value,action_field,action_value,enabled,priority,rule_group_id,stop_processing,any_trigger,triggers_json,actions_json FROM rules WHERE owner_id=? ORDER BY priority,id`, s.owner(ctx))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []domain.Rule
	for rows.Next() {
		var r domain.Rule
		var enabled, stop, any int
		var group sql.NullString
		var triggers, actions string
		if err := rows.Scan(&r.ID, &r.Name, &r.Field, &r.Operator, &r.Value, &r.ActionField, &r.ActionValue, &enabled, &r.Priority, &group, &stop, &any, &triggers, &actions); err != nil {
			return nil, err
		}
		r.Enabled = enabled != 0
		r.StopProcessing = stop != 0
		r.AnyTrigger = any != 0
		r.RuleGroupID = group.String
		decodeRuleJSON(&r, triggers, actions)
		out = append(out, r)
	}
	return out, rows.Err()
}

func (s *Store) CreateRecurrence(ctx context.Context, r domain.Recurrence) (domain.Recurrence, error) {
	if r.ID == "" {
		r.ID = uuid.NewString()
	}
	if r.IntervalDays <= 0 {
		r.IntervalDays = 30
	}
	if r.RepeatType == "" {
		r.RepeatType = "n_days"
	}
	if r.RepeatEvery <= 0 {
		r.RepeatEvery = 1
	}
	err := s.exec(ctx, `INSERT INTO recurrences(id,owner_id,name,type,source_id,target_id,amount,currency,description,category_id,start_date,interval_days,next_date,active,repeat_type,repeat_every,repeat_until,remaining_repetitions) VALUES (?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?)`,
		r.ID, s.owner(ctx), r.Name, string(r.Type), r.SourceID, r.TargetID, r.Amount, r.Currency, r.Description,
		nullString(r.CategoryID), r.StartDate.Format(time.RFC3339), r.IntervalDays, r.NextDate.Format(time.RFC3339), r.Active,
		r.RepeatType, r.RepeatEvery, nullTime(r.RepeatUntil), r.RemainingRepetitions)
	return r, err
}

func nullTime(t time.Time) any {
	if t.IsZero() {
		return nil
	}
	return t.Format(time.RFC3339)
}

func (s *Store) scanRecurrence(scan func(dest ...any) error) (domain.Recurrence, error) {
	var r domain.Recurrence
	var typ, start, next string
	var category, until sql.NullString
	var active int
	if err := scan(&r.ID, &r.Name, &typ, &r.SourceID, &r.TargetID, &r.Amount, &r.Currency, &r.Description, &category,
		&start, &r.IntervalDays, &next, &active, &r.RepeatType, &r.RepeatEvery, &until, &r.RemainingRepetitions); err != nil {
		return domain.Recurrence{}, err
	}
	r.Type = domain.TransactionType(typ)
	r.CategoryID = category.String
	r.StartDate, _ = time.Parse(time.RFC3339, start)
	r.NextDate, _ = time.Parse(time.RFC3339, next)
	r.Active = active != 0
	if until.Valid && until.String != "" {
		r.RepeatUntil, _ = time.Parse(time.RFC3339, until.String)
	}
	return r, nil
}

const recurrenceColumns = `id,name,type,source_id,target_id,amount,currency,description,category_id,start_date,interval_days,next_date,active,repeat_type,repeat_every,repeat_until,remaining_repetitions`

func (s *Store) GetRecurrence(ctx context.Context, id string) (domain.Recurrence, error) {
	row := s.queryRow(ctx, `SELECT `+recurrenceColumns+` FROM recurrences WHERE id=? AND owner_id=?`, id, s.owner(ctx))
	return s.scanRecurrence(row.Scan)
}

func (s *Store) ListRecurrences(ctx context.Context) ([]domain.Recurrence, error) {
	rows, err := s.query(ctx, `SELECT `+recurrenceColumns+` FROM recurrences WHERE owner_id=? ORDER BY next_date`, s.owner(ctx))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []domain.Recurrence
	for rows.Next() {
		r, err := s.scanRecurrence(rows.Scan)
		if err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

func (s *Store) UpdateRecurrenceNextDate(ctx context.Context, id string, next time.Time) error {
	return s.exec(ctx, `UPDATE recurrences SET next_date=? WHERE id=? AND owner_id=?`, next.Format(time.RFC3339), id, s.owner(ctx))
}

func (s *Store) query(ctx context.Context, q string, args ...any) (*sql.Rows, error) {
	return s.db.QueryContext(ctx, s.bind(q), args...)
}

func (s *Store) queryRow(ctx context.Context, q string, args ...any) *sql.Row {
	return s.db.QueryRowContext(ctx, s.bind(q), args...)
}

func nullString(s string) any {
	if s == "" {
		return nil
	}
	return s
}

func (s *Store) UpdateAccount(ctx context.Context, in domain.Account) (domain.Account, error) {
	if in.ID == "" {
		return domain.Account{}, errors.New("account id is required")
	}
	if !in.Type.Valid() {
		return domain.Account{}, errors.New("invalid account type")
	}
	if _, err := decimal.NewFromString(in.InitialBalance); err != nil {
		return domain.Account{}, fmt.Errorf("invalid initial balance: %w", err)
	}
	err := s.exec(ctx, `UPDATE accounts SET name=?,type=?,currency=?,initial_balance=?,include_net_worth=?,active=? WHERE id=? AND owner_id=?`,
		in.Name, string(in.Type), in.Currency, in.InitialBalance, in.IncludeNetWorth, in.Active, in.ID, s.owner(ctx))
	return in, err
}

func (s *Store) GetCategory(ctx context.Context, id string) (domain.Category, error) {
	var c domain.Category
	err := s.queryRow(ctx, `SELECT id,name FROM categories WHERE id=? AND owner_id=?`, id, s.owner(ctx)).Scan(&c.ID, &c.Name)
	return c, err
}

func (s *Store) UpdateCategory(ctx context.Context, c domain.Category) (domain.Category, error) {
	return c, s.exec(ctx, `UPDATE categories SET name=? WHERE id=? AND owner_id=?`, c.Name, c.ID, s.owner(ctx))
}

func (s *Store) DeleteCategory(ctx context.Context, id string) error {
	return s.exec(ctx, `DELETE FROM categories WHERE id=? AND owner_id=?`, id, s.owner(ctx))
}

func (s *Store) GetTag(ctx context.Context, id string) (domain.Tag, error) {
	var t domain.Tag
	err := s.queryRow(ctx, `SELECT id,name FROM tags WHERE id=? AND owner_id=?`, id, s.owner(ctx)).Scan(&t.ID, &t.Name)
	return t, err
}

func (s *Store) UpdateTag(ctx context.Context, t domain.Tag) (domain.Tag, error) {
	return t, s.exec(ctx, `UPDATE tags SET name=? WHERE id=? AND owner_id=?`, t.Name, t.ID, s.owner(ctx))
}

func (s *Store) DeleteTag(ctx context.Context, id string) error {
	if err := s.exec(ctx, `DELETE FROM transaction_tags WHERE tag_id=?`, id); err != nil {
		return err
	}
	return s.exec(ctx, `DELETE FROM tags WHERE id=? AND owner_id=?`, id, s.owner(ctx))
}

func (s *Store) UpdateBudget(ctx context.Context, b domain.BudgetLimit) (domain.BudgetLimit, error) {
	if _, err := decimal.NewFromString(b.Amount); err != nil {
		return domain.BudgetLimit{}, fmt.Errorf("invalid amount: %w", err)
	}
	if b.AutoBudgetType == "" {
		b.AutoBudgetType = "none"
	}
	err := s.exec(ctx, `UPDATE budgets SET name=?,amount=?,currency=?,start_date=?,end_date=?,active=?,notes=?,auto_budget_type=?,auto_budget_amount=?,auto_budget_period=? WHERE id=? AND owner_id=?`,
		b.Name, b.Amount, b.Currency, b.StartDate.Format(time.RFC3339), b.EndDate.Format(time.RFC3339), b.Active, b.Notes,
		b.AutoBudgetType, b.AutoBudgetAmount, b.AutoBudgetPeriod, b.ID, s.owner(ctx))
	return b, err
}

func (s *Store) DeleteBudget(ctx context.Context, id string) error {
	return s.exec(ctx, `DELETE FROM budgets WHERE id=? AND owner_id=?`, id, s.owner(ctx))
}

func (s *Store) UpdateRule(ctx context.Context, r domain.Rule) (domain.Rule, error) {
	if r.Priority == 0 {
		r.Priority = 100
	}
	triggers, actions := ruleJSON(r)
	err := s.exec(ctx, `UPDATE rules SET name=?,field=?,operator=?,value=?,action_field=?,action_value=?,enabled=?,priority=?,rule_group_id=?,stop_processing=?,any_trigger=?,triggers_json=?,actions_json=? WHERE id=? AND owner_id=?`,
		r.Name, r.Field, r.Operator, r.Value, r.ActionField, r.ActionValue, r.Enabled, r.Priority,
		nullString(r.RuleGroupID), r.StopProcessing, r.AnyTrigger, triggers, actions, r.ID, s.owner(ctx))
	return r, err
}

func (s *Store) DeleteRule(ctx context.Context, id string) error {
	return s.exec(ctx, `DELETE FROM rules WHERE id=? AND owner_id=?`, id, s.owner(ctx))
}

// UpdateTransactionMetadata persists rule-mutable fields for one journal line.
func (s *Store) UpdateTransactionMetadata(ctx context.Context, tx domain.Transaction) error {
	return s.exec(ctx, `UPDATE transactions SET description=?,category_id=?,budget_id=?,notes=?,cleared=?,reconciled=?,updated_at=? WHERE id=? AND owner_id=?`,
		tx.Description, nullString(tx.CategoryID), nullString(tx.BudgetID), tx.Notes, tx.Cleared, tx.Reconciled,
		time.Now().UTC().Format(time.RFC3339Nano), tx.ID, s.owner(ctx))
}

// ReplaceTransactionTags replaces the tag list of one journal line.
func (s *Store) ReplaceTransactionTags(ctx context.Context, txID string, tagIDs []string) error {
	if err := s.exec(ctx, `DELETE FROM transaction_tags WHERE transaction_id=?`, txID); err != nil {
		return err
	}
	for _, tagID := range tagIDs {
		if err := s.exec(ctx, `INSERT INTO transaction_tags(transaction_id,tag_id) VALUES (?,?) ON CONFLICT DO NOTHING`, txID, tagID); err != nil {
			return err
		}
	}
	return nil
}

func (s *Store) UpdateRecurrence(ctx context.Context, r domain.Recurrence) (domain.Recurrence, error) {
	if r.IntervalDays <= 0 {
		r.IntervalDays = 30
	}
	if r.RepeatType == "" {
		r.RepeatType = "n_days"
	}
	if r.RepeatEvery <= 0 {
		r.RepeatEvery = 1
	}
	err := s.exec(ctx, `UPDATE recurrences SET name=?,type=?,source_id=?,target_id=?,amount=?,currency=?,description=?,category_id=?,start_date=?,interval_days=?,next_date=?,active=?,repeat_type=?,repeat_every=?,repeat_until=?,remaining_repetitions=? WHERE id=? AND owner_id=?`,
		r.Name, string(r.Type), r.SourceID, r.TargetID, r.Amount, r.Currency, r.Description, nullString(r.CategoryID),
		r.StartDate.Format(time.RFC3339), r.IntervalDays, r.NextDate.Format(time.RFC3339), r.Active,
		r.RepeatType, r.RepeatEvery, nullTime(r.RepeatUntil), r.RemainingRepetitions, r.ID, s.owner(ctx))
	return r, err
}

func (s *Store) DeleteRecurrence(ctx context.Context, id string) error {
	return s.exec(ctx, `DELETE FROM recurrences WHERE id=? AND owner_id=?`, id, s.owner(ctx))
}

func (s *Store) UpsertExchangeRate(ctx context.Context, in domain.ExchangeRate) (domain.ExchangeRate, error) {
	if in.Source == "" || in.Target == "" || in.Source == in.Target {
		return domain.ExchangeRate{}, errors.New("source and target currencies must differ")
	}
	rate, err := decimal.NewFromString(in.Rate)
	if err != nil || rate.LessThanOrEqual(decimal.Zero) {
		return domain.ExchangeRate{}, errors.New("rate must be a positive decimal")
	}
	if in.ID == "" {
		in.ID = uuid.NewString()
	}
	if in.Date.IsZero() {
		in.Date = time.Now().UTC().Truncate(24 * time.Hour)
	}
	in.CreatedAt = time.Now().UTC()
	in.Rate = rate.String()
	dateKey := in.Date.Format("2006-01-02")
	err = s.exec(ctx, `INSERT INTO exchange_rates(id,source,target,rate,rate_date,provider,created_at)
		VALUES (?,?,?,?,?,?,?)
		ON CONFLICT(source,target,rate_date) DO UPDATE SET rate=excluded.rate, provider=excluded.provider`,
		in.ID, in.Source, in.Target, in.Rate, dateKey, in.Provider, in.CreatedAt.Format(time.RFC3339Nano))
	return in, err
}

func (s *Store) GetExchangeRate(ctx context.Context, source, target string, date time.Time) (domain.ExchangeRate, error) {
	if source == target {
		return domain.ExchangeRate{Source: source, Target: target, Rate: "1"}, nil
	}
	var e domain.ExchangeRate
	var rateDate, created string
	err := s.queryRow(ctx, `SELECT id,source,target,rate,rate_date,provider,created_at FROM exchange_rates
		WHERE source=? AND target=? AND rate_date<=? ORDER BY rate_date DESC LIMIT 1`,
		source, target, date.Format("2006-01-02")).
		Scan(&e.ID, &e.Source, &e.Target, &e.Rate, &rateDate, &e.Provider, &created)
	if err != nil {
		return domain.ExchangeRate{}, err
	}
	e.Date, _ = time.Parse("2006-01-02", rateDate)
	e.CreatedAt, _ = time.Parse(time.RFC3339Nano, created)
	return e, nil
}

func (s *Store) ListExchangeRates(ctx context.Context) ([]domain.ExchangeRate, error) {
	rows, err := s.query(ctx, `SELECT id,source,target,rate,rate_date,provider,created_at FROM exchange_rates ORDER BY source,target,rate_date`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []domain.ExchangeRate
	for rows.Next() {
		var e domain.ExchangeRate
		var date, created string
		if err := rows.Scan(&e.ID, &e.Source, &e.Target, &e.Rate, &date, &e.Provider, &created); err != nil {
			return nil, err
		}
		e.Date, _ = time.Parse("2006-01-02", date)
		e.CreatedAt, _ = time.Parse(time.RFC3339Nano, created)
		out = append(out, e)
	}
	return out, rows.Err()
}

func (s *Store) CreateAttachment(ctx context.Context, a domain.Attachment, storagePath string) (domain.Attachment, error) {
	if a.ID == "" {
		a.ID = uuid.NewString()
	}
	if a.ObjectType == "" || a.ObjectID == "" || a.Filename == "" {
		return domain.Attachment{}, errors.New("object_type, object_id and filename are required")
	}
	a.CreatedAt = time.Now().UTC()
	err := s.exec(ctx, `INSERT INTO attachments(id,owner_id,object_type,object_id,filename,content_type,size,storage_path,created_at) VALUES (?,?,?,?,?,?,?,?,?)`,
		a.ID, s.owner(ctx), a.ObjectType, a.ObjectID, a.Filename, a.ContentType, a.Size, storagePath, a.CreatedAt.Format(time.RFC3339Nano))
	return a, err
}

func (s *Store) ListAttachments(ctx context.Context, objectType, objectID string) ([]domain.Attachment, error) {
	rows, err := s.query(ctx, `SELECT id,object_type,object_id,filename,content_type,size,created_at FROM attachments WHERE object_type=? AND object_id=? AND owner_id=? ORDER BY created_at DESC`, objectType, objectID, s.owner(ctx))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []domain.Attachment
	for rows.Next() {
		var a domain.Attachment
		var created string
		if err := rows.Scan(&a.ID, &a.ObjectType, &a.ObjectID, &a.Filename, &a.ContentType, &a.Size, &created); err != nil {
			return nil, err
		}
		a.CreatedAt, _ = time.Parse(time.RFC3339Nano, created)
		out = append(out, a)
	}
	return out, rows.Err()
}

func (s *Store) GetAttachment(ctx context.Context, id string) (domain.Attachment, string, error) {
	var a domain.Attachment
	var storagePath, created string
	err := s.queryRow(ctx, `SELECT id,object_type,object_id,filename,content_type,size,storage_path,created_at FROM attachments WHERE id=? AND owner_id=?`, id, s.owner(ctx)).
		Scan(&a.ID, &a.ObjectType, &a.ObjectID, &a.Filename, &a.ContentType, &a.Size, &storagePath, &created)
	if err != nil {
		return domain.Attachment{}, "", err
	}
	a.CreatedAt, _ = time.Parse(time.RFC3339Nano, created)
	return a, storagePath, nil
}

func (s *Store) DeleteAttachment(ctx context.Context, id string) (string, error) {
	_, path, err := s.GetAttachment(ctx, id)
	if err != nil {
		return "", err
	}
	return path, s.exec(ctx, `DELETE FROM attachments WHERE id=? AND owner_id=?`, id, s.owner(ctx))
}

func (s *Store) RestoreTransaction(ctx context.Context, id string) error {
	tx, err := s.GetTransaction(ctx, id)
	if err != nil {
		return err
	}
	deleted, err := s.ListDeletedTransactions(ctx)
	if err != nil {
		return err
	}
	lines := make([]domain.Transaction, 0, 2)
	for _, line := range deleted {
		if line.GroupID == tx.GroupID {
			lines = append(lines, line)
		}
	}
	if len(lines) == 0 {
		return nil
	}
	if err := s.exec(ctx, `UPDATE transactions SET deleted_at=NULL,updated_at=? WHERE group_id=? AND owner_id=? AND deleted_at IS NOT NULL`, time.Now().UTC().Format(time.RFC3339Nano), tx.GroupID, s.owner(ctx)); err != nil {
		return err
	}
	// Reapply the same balance deltas as transaction creation, once per pair.
	for _, line := range uniquePairLines(lines) {
		var sourceDelta, targetDelta decimal.Decimal
		switch line.Type {
		case domain.TxWithdrawal, domain.TxTransfer, domain.TxReconciliation:
			sourceDelta, targetDelta = line.Amount.Amount.Neg(), line.Amount.Amount
		case domain.TxDeposit, domain.TxOpening:
			sourceDelta, targetDelta = line.Amount.Amount, line.Amount.Amount.Neg()
		default:
			continue
		}
		if err := s.UpdateBalance(ctx, line.SourceID, sourceDelta); err != nil {
			return err
		}
		if err := s.UpdateBalance(ctx, line.TargetID, targetDelta); err != nil {
			return err
		}
	}
	return nil
}

func (s *Store) ListDeletedTransactions(ctx context.Context) ([]domain.Transaction, error) {
	return s.listTransactionsByDeletedState(ctx, true)
}

func (s *Store) listTransactionsByDeletedState(ctx context.Context, deleted bool) ([]domain.Transaction, error) {
	comparison := "IS NULL"
	if deleted {
		comparison = "IS NOT NULL"
	}
	rows, err := s.query(ctx, `SELECT id,group_id,type,source_id,target_id,amount,currency,description,tx_date,category_id,budget_id,external_id,notes,piggy_bank_id,cleared,reconciled,recurrence_id,created_at,updated_at,deleted_at FROM transactions WHERE deleted_at `+comparison+` AND owner_id=? ORDER BY tx_date DESC, created_at DESC`, s.owner(ctx))
	if err != nil {
		return nil, err
	}
	// Materialize rows before per-transaction tag lookups with SQLite's single connection.
	type txRow struct {
		id, groupID, typ, sourceID, targetID, amount, currency, description, date, created string
		category, budget, externalID, piggyBankID, recurrenceID, updated, deleted          sql.NullString
		notes                                                                              string
		cleared                                                                            int
		reconciled                                                                         int
	}
	var raw []txRow
	for rows.Next() {
		var r txRow
		if err := rows.Scan(&r.id, &r.groupID, &r.typ, &r.sourceID, &r.targetID, &r.amount, &r.currency, &r.description, &r.date, &r.category, &r.budget, &r.externalID, &r.notes, &r.piggyBankID, &r.cleared, &r.reconciled, &r.recurrenceID, &r.created, &r.updated, &r.deleted); err != nil {
			rows.Close()
			return nil, err
		}
		raw = append(raw, r)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return nil, err
	}
	rows.Close()
	out := make([]domain.Transaction, 0, len(raw))
	for _, r := range raw {
		tx := domain.Transaction{ID: r.id, GroupID: r.groupID, SourceID: r.sourceID, TargetID: r.targetID, Description: r.description, Type: domain.TransactionType(r.typ), CategoryID: r.category.String, BudgetID: r.budget.String, ExternalID: r.externalID.String, Notes: r.notes, PiggyBankID: r.piggyBankID.String, Cleared: r.cleared != 0, Reconciled: r.reconciled != 0, RecurrenceID: r.recurrenceID.String}
		tx.Amount, err = domain.NewMoney(r.amount, r.currency)
		if err != nil {
			return nil, err
		}
		tx.Date, _ = time.Parse(time.RFC3339, r.date)
		tx.CreatedAt, _ = time.Parse(time.RFC3339Nano, r.created)
		if r.updated.Valid {
			tx.UpdatedAt, _ = time.Parse(time.RFC3339Nano, r.updated.String)
		}
		tagRows, err := s.query(ctx, `SELECT tag_id FROM transaction_tags WHERE transaction_id=?`, tx.ID)
		if err != nil {
			return nil, err
		}
		for tagRows.Next() {
			var tagID string
			if err := tagRows.Scan(&tagID); err != nil {
				tagRows.Close()
				return nil, err
			}
			tx.TagIDs = append(tx.TagIDs, tagID)
		}
		tagRows.Close()
		out = append(out, tx)
	}
	return out, nil
}

func (s *Store) CreateRuleGroup(ctx context.Context, g domain.RuleGroup) (domain.RuleGroup, error) {
	if g.ID == "" {
		g.ID = uuid.NewString()
	}
	err := s.exec(ctx, `INSERT INTO rule_groups(id,owner_id,name,description,active) VALUES (?,?,?,?,?)`, g.ID, s.owner(ctx), g.Name, g.Description, g.Active)
	return g, err
}

func (s *Store) UpdateRuleGroup(ctx context.Context, g domain.RuleGroup) (domain.RuleGroup, error) {
	err := s.exec(ctx, `UPDATE rule_groups SET name=?,description=?,active=? WHERE id=? AND owner_id=?`, g.Name, g.Description, g.Active, g.ID, s.owner(ctx))
	return g, err
}

func (s *Store) DeleteRuleGroup(ctx context.Context, id string) error {
	return s.exec(ctx, `DELETE FROM rule_groups WHERE id=? AND owner_id=?`, id, s.owner(ctx))
}

func (s *Store) ListRuleGroups(ctx context.Context) ([]domain.RuleGroup, error) {
	rows, err := s.query(ctx, `SELECT id,name,description,active FROM rule_groups WHERE owner_id=? ORDER BY name`, s.owner(ctx))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []domain.RuleGroup
	for rows.Next() {
		var g domain.RuleGroup
		var active int
		if err := rows.Scan(&g.ID, &g.Name, &g.Description, &active); err != nil {
			return nil, err
		}
		g.Active = active != 0
		out = append(out, g)
	}
	return out, rows.Err()
}
