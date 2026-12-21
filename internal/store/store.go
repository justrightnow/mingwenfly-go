package store

import (
	"context"
	"database/sql"
	_ "embed"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/shopspring/decimal"
	_ "modernc.org/sqlite"

	"github.com/justrightnow/mingwenfly-go/internal/domain"
)

//go:embed schema.sql
var schema string

// Store persists finance data.
type Store struct {
	db          *sql.DB
	pool        *pgxpool.Pool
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
		st.hasUsers = st.hasAnyUser(ctx)
		return st, nil
	case "postgres":
		pool, err := pgxpool.New(ctx, dsn)
		if err != nil {
			return nil, err
		}
		if _, err := pool.Exec(ctx, schema); err != nil {
			return nil, fmt.Errorf("init postgres schema: %w", err)
		}
		st := &Store{pool: pool, pg: true}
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
	if s.pool != nil {
		s.pool.Close()
	}
}

func (s *Store) exec(ctx context.Context, query string, args ...any) error {
	if s.pg {
		_, err := s.pool.Exec(ctx, query, args...)
		return err
	}
	_, err := s.db.ExecContext(ctx, query, args...)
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
        (id,name,type,currency,initial_balance,balance,include_net_worth,active,created_at)
        VALUES (?,?,?,?,?,?,?,?,?)`,
		in.ID, in.Name, string(in.Type), in.Currency, in.InitialBalance, in.Balance, in.IncludeNetWorth, in.Active, in.CreatedAt.Format(time.RFC3339Nano))
	return in, err
}

func (s *Store) ListAccounts(ctx context.Context) ([]domain.Account, error) {
	rows, err := s.query(ctx, `SELECT id,name,type,currency,initial_balance,balance,include_net_worth,active,created_at FROM accounts ORDER BY name`)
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
	row := s.queryRow(ctx, `SELECT id,name,type,currency,initial_balance,balance,include_net_worth,active,created_at FROM accounts WHERE id=?`, id)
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
	return s.exec(ctx, `DELETE FROM accounts WHERE id=?`, id)
}

func (s *Store) CreateCategory(ctx context.Context, c domain.Category) (domain.Category, error) {
	if c.ID == "" {
		c.ID = uuid.NewString()
	}
	return c, s.exec(ctx, `INSERT INTO categories(id,name) VALUES (?,?)`, c.ID, c.Name)
}

func (s *Store) ListCategories(ctx context.Context) ([]domain.Category, error) {
	rows, err := s.query(ctx, `SELECT id,name FROM categories ORDER BY name`)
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
	return t, s.exec(ctx, `INSERT INTO tags(id,name) VALUES (?,?)`, t.ID, t.Name)
}

func (s *Store) ListTags(ctx context.Context) ([]domain.Tag, error) {
	rows, err := s.query(ctx, `SELECT id,name FROM tags ORDER BY name`)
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
	err := s.exec(ctx, `INSERT INTO budgets(id,name,amount,currency,start_date,end_date) VALUES (?,?,?,?,?,?)`,
		b.ID, b.Name, b.Amount, b.Currency, b.StartDate.Format(time.RFC3339), b.EndDate.Format(time.RFC3339))
	return b, err
}

func (s *Store) ListBudgets(ctx context.Context) ([]domain.BudgetLimit, error) {
	rows, err := s.query(ctx, `SELECT id,name,amount,currency,start_date,end_date FROM budgets ORDER BY start_date`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []domain.BudgetLimit
	for rows.Next() {
		var b domain.BudgetLimit
		var start, end string
		if err := rows.Scan(&b.ID, &b.Name, &b.Amount, &b.Currency, &start, &end); err != nil {
			return nil, err
		}
		b.StartDate, _ = time.Parse(time.RFC3339, start)
		b.EndDate, _ = time.Parse(time.RFC3339, end)
		out = append(out, b)
	}
	return out, rows.Err()
}

func (s *Store) CreateTransactions(ctx context.Context, txs []domain.Transaction) error {
	if len(txs) == 0 {
		return nil
	}
	for _, tx := range txs {
		if err := s.exec(ctx, `INSERT INTO transactions
            (id,group_id,type,source_id,target_id,amount,currency,description,tx_date,category_id,budget_id,created_at)
            VALUES (?,?,?,?,?,?,?,?,?,?,?,?)`,
			tx.ID, tx.GroupID, string(tx.Type), tx.SourceID, tx.TargetID, tx.Amount.String(), tx.Amount.Currency,
			tx.Description, tx.Date.Format(time.RFC3339), nullString(tx.CategoryID), nullString(tx.BudgetID), tx.CreatedAt.Format(time.RFC3339Nano)); err != nil {
			return err
		}
		for _, tagID := range tx.TagIDs {
			if err := s.exec(ctx, `INSERT OR IGNORE INTO transaction_tags(transaction_id,tag_id) VALUES (?,?)`, tx.ID, tagID); err != nil {
				return err
			}
		}
	}
	return nil
}

func (s *Store) GetTransaction(ctx context.Context, id string) (domain.Transaction, error) {
	var tx domain.Transaction
	var typ, amount, currency, date, created string
	var category, budget sql.NullString
	err := s.queryRow(ctx, `SELECT id,group_id,type,source_id,target_id,amount,currency,description,tx_date,category_id,budget_id,created_at FROM transactions WHERE id=?`, id).
		Scan(&tx.ID, &tx.GroupID, &typ, &tx.SourceID, &tx.TargetID, &amount, &currency, &tx.Description, &date, &category, &budget, &created)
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

func (s *Store) DeleteTransaction(ctx context.Context, id string) error {
	tx, err := s.GetTransaction(ctx, id)
	if err != nil {
		return err
	}
	var sourceDelta, targetDelta decimal.Decimal
	switch tx.Type {
	case domain.TxWithdrawal, domain.TxTransfer:
		sourceDelta, targetDelta = tx.Amount.Amount, tx.Amount.Amount.Neg()
	case domain.TxDeposit, domain.TxOpening:
		sourceDelta, targetDelta = tx.Amount.Amount.Neg(), tx.Amount.Amount
	}
	if err := s.exec(ctx, `DELETE FROM transaction_tags WHERE transaction_id=?`, id); err != nil {
		return err
	}
	if err := s.exec(ctx, `DELETE FROM transactions WHERE id=?`, id); err != nil {
		return err
	}
	if err := s.UpdateBalance(ctx, tx.SourceID, sourceDelta); err != nil {
		return err
	}
	return s.UpdateBalance(ctx, tx.TargetID, targetDelta)
}

func (s *Store) ListTransactions(ctx context.Context) ([]domain.Transaction, error) {
	rows, err := s.query(ctx, `SELECT id,group_id,type,source_id,target_id,amount,currency,description,tx_date,category_id,budget_id,created_at FROM transactions ORDER BY tx_date DESC, created_at DESC`)
	if err != nil {
		return nil, err
	}
	// Materialize the outer rows before issuing per-transaction tag queries:
	// :memory: SQLite is configured with a single connection.
	type txRow struct {
		id, groupID, typ, sourceID, targetID, amount, currency, description, date, created string
		category, budget                                                                   sql.NullString
	}
	var raw []txRow
	for rows.Next() {
		var r txRow
		if err := rows.Scan(&r.id, &r.groupID, &r.typ, &r.sourceID, &r.targetID, &r.amount, &r.currency, &r.description, &r.date, &r.category, &r.budget, &r.created); err != nil {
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
	return s.exec(ctx, `UPDATE accounts SET balance=? WHERE id=?`, next, accountID)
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
	if s.pg {
		return s.pool.QueryRow(ctx, `SELECT id FROM users LIMIT 1`).Scan(&id) == nil
	}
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

func (s *Store) UserByTokenHash(ctx context.Context, tokenHash string) (string, string, error) {
	var userID, role string
	err := s.queryRow(ctx, `SELECT u.id,u.role FROM api_tokens t JOIN users u ON u.id=t.user_id WHERE t.token_hash=?`, tokenHash).Scan(&userID, &role)
	return userID, role, err
}

func (s *Store) CreateRule(ctx context.Context, r domain.Rule) (domain.Rule, error) {
	if r.ID == "" {
		r.ID = uuid.NewString()
	}
	if r.Priority == 0 {
		r.Priority = 100
	}
	err := s.exec(ctx, `INSERT INTO rules(id,name,field,operator,value,action_field,action_value,enabled,priority) VALUES (?,?,?,?,?,?,?,?,?)`,
		r.ID, r.Name, r.Field, r.Operator, r.Value, r.ActionField, r.ActionValue, r.Enabled, r.Priority)
	return r, err
}

func (s *Store) ListRules(ctx context.Context) ([]domain.Rule, error) {
	rows, err := s.query(ctx, `SELECT id,name,field,operator,value,action_field,action_value,enabled,priority FROM rules ORDER BY priority,id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []domain.Rule
	for rows.Next() {
		var r domain.Rule
		var enabled int
		if err := rows.Scan(&r.ID, &r.Name, &r.Field, &r.Operator, &r.Value, &r.ActionField, &r.ActionValue, &enabled, &r.Priority); err != nil {
			return nil, err
		}
		r.Enabled = enabled != 0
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
	err := s.exec(ctx, `INSERT INTO recurrences(id,name,type,source_id,target_id,amount,currency,description,category_id,start_date,interval_days,next_date,active) VALUES (?,?,?,?,?,?,?,?,?,?,?,?,?)`,
		r.ID, r.Name, string(r.Type), r.SourceID, r.TargetID, r.Amount, r.Currency, r.Description,
		nullString(r.CategoryID), r.StartDate.Format(time.RFC3339), r.IntervalDays, r.NextDate.Format(time.RFC3339), r.Active)
	return r, err
}

func (s *Store) ListRecurrences(ctx context.Context) ([]domain.Recurrence, error) {
	rows, err := s.query(ctx, `SELECT id,name,type,source_id,target_id,amount,currency,description,category_id,start_date,interval_days,next_date,active FROM recurrences ORDER BY next_date`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []domain.Recurrence
	for rows.Next() {
		var r domain.Recurrence
		var typ, start, next string
		var category sql.NullString
		var active int
		if err := rows.Scan(&r.ID, &r.Name, &typ, &r.SourceID, &r.TargetID, &r.Amount, &r.Currency, &r.Description, &category, &start, &r.IntervalDays, &next, &active); err != nil {
			return nil, err
		}
		r.Type = domain.TransactionType(typ)
		r.CategoryID = category.String
		r.StartDate, _ = time.Parse(time.RFC3339, start)
		r.NextDate, _ = time.Parse(time.RFC3339, next)
		r.Active = active != 0
		out = append(out, r)
	}
	return out, rows.Err()
}

func (s *Store) UpdateRecurrenceNextDate(ctx context.Context, id string, next time.Time) error {
	return s.exec(ctx, `UPDATE recurrences SET next_date=? WHERE id=?`, next.Format(time.RFC3339), id)
}

func (s *Store) query(ctx context.Context, q string, args ...any) (*sql.Rows, error) {
	if s.pg {
		return nil, errors.New("use queryRow/exec for postgres in this milestone")
	}
	return s.db.QueryContext(ctx, q, args...)
}

func (s *Store) queryRow(ctx context.Context, q string, args ...any) *sql.Row {
	return s.db.QueryRowContext(ctx, q, args...)
}

func nullString(s string) any {
	if s == "" {
		return nil
	}
	return s
}
