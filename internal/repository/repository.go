package repository

import (
	"database/sql"
	"depenses-personnelles/internal/models"
	"errors"
	"fmt"
	"os"
	"strings"
	"time"
)

type ExpenseRepository struct{ db *sql.DB }
type CategoryRepository struct{ db *sql.DB }
type UserRepository struct{ db *sql.DB }
type SessionRepository struct{ db *sql.DB }

func NewExpenseRepository(db *sql.DB) *ExpenseRepository   { return &ExpenseRepository{db} }
func NewCategoryRepository(db *sql.DB) *CategoryRepository { return &CategoryRepository{db} }
func NewUserRepository(db *sql.DB) *UserRepository         { return &UserRepository{db} }
func NewSessionRepository(db *sql.DB) *SessionRepository   { return &SessionRepository{db} }

func Migrate(db *sql.DB) error {
	b, err := os.ReadFile("internal/repository/migrations/001_create_tables.sql")
	if err != nil {
		return err
	}
	if _, err = db.Exec(string(b)); err != nil {
		return err
	}
	// Migration additive pour les bases créées avec les parties 1 à 4.
	var hasUserID int
	rows, err := db.Query("PRAGMA table_info(expenses)")
	if err != nil {
		return err
	}
	for rows.Next() {
		var cid, notnull, pk int
		var name, typ string
		var def any
		if err := rows.Scan(&cid, &name, &typ, &notnull, &def, &pk); err != nil {
			rows.Close()
			return err
		}
		if name == "user_id" {
			hasUserID = 1
		}
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return err
	}
	rows.Close()
	if hasUserID == 0 {
		if _, err := db.Exec("ALTER TABLE expenses ADD COLUMN user_id INTEGER REFERENCES users(id)"); err != nil {
			return err
		}
	}
	_, err = db.Exec(`CREATE TABLE IF NOT EXISTS sessions (token_hash TEXT PRIMARY KEY, user_id INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE, expires_at TEXT NOT NULL, created_at TEXT NOT NULL DEFAULT CURRENT_TIMESTAMP); CREATE INDEX IF NOT EXISTS idx_expenses_user_date ON expenses(user_id,date); CREATE INDEX IF NOT EXISTS idx_sessions_expiry ON sessions(expires_at);`)
	return err
}
func SeedCategories(db *sql.DB) error {
	for _, n := range []string{"Alimentation", "Transport", "Logement", "Loisirs", "Santé", "Autre"} {
		if _, err := db.Exec("INSERT OR IGNORE INTO categories(name) VALUES (?)", n); err != nil {
			return err
		}
	}
	return nil
}
func validate(e models.Expense) error {
	if e.Amount <= 0 {
		return errors.New("la somme doit être supérieure à zéro")
	}
	if strings.TrimSpace(e.Description) == "" {
		return errors.New("la description est obligatoire")
	}
	if len(e.Description) > 120 {
		return errors.New("la description ne doit pas dépasser 120 caractères")
	}
	if _, err := time.Parse("2006-01-02", e.Date); err != nil {
		return errors.New("la date doit être au format AAAA-MM-JJ")
	}
	if e.CategoryID <= 0 {
		return errors.New("veuillez choisir une catégorie")
	}
	return nil
}
func (r *ExpenseRepository) Create(userID int64, e models.Expense) error {
	if err := validate(e); err != nil {
		return err
	}
	_, err := r.db.Exec("INSERT INTO expenses(amount,description,date,category_id,user_id) VALUES(?,?,?,?,?)", e.Amount, e.Description, e.Date, e.CategoryID, userID)
	return err
}

const selectExpenses = "SELECT e.id,e.amount,e.description,e.date,e.category_id,c.name FROM expenses e JOIN categories c ON c.id=e.category_id"

func scanExpenses(rows *sql.Rows) ([]models.Expense, error) {
	defer rows.Close()
	var out []models.Expense
	for rows.Next() {
		var e models.Expense
		if err := rows.Scan(&e.ID, &e.Amount, &e.Description, &e.Date, &e.CategoryID, &e.CategoryName); err != nil {
			return nil, err
		}
		out = append(out, e)
	}
	return out, rows.Err()
}
func (r *ExpenseRepository) Filter(userID int64, cat int, from, to string) ([]models.Expense, error) {
	q := selectExpenses + " WHERE e.user_id=?"
	args := []any{userID}
	if cat > 0 {
		q += " AND e.category_id=?"
		args = append(args, cat)
	}
	if from != "" {
		q += " AND e.date>=?"
		args = append(args, from)
	}
	if to != "" {
		q += " AND e.date<=?"
		args = append(args, to)
	}
	q += " ORDER BY e.date DESC,e.id DESC"
	rows, err := r.db.Query(q, args...)
	if err != nil {
		return nil, err
	}
	return scanExpenses(rows)
}
func (r *ExpenseRepository) GetByID(userID int64, id int) (models.Expense, error) {
	var e models.Expense
	err := r.db.QueryRow(selectExpenses+" WHERE e.id=? AND e.user_id=?", id, userID).Scan(&e.ID, &e.Amount, &e.Description, &e.Date, &e.CategoryID, &e.CategoryName)
	return e, err
}
func (r *ExpenseRepository) Update(userID int64, e models.Expense) error {
	if err := validate(e); err != nil {
		return err
	}
	res, err := r.db.Exec("UPDATE expenses SET amount=?,description=?,date=?,category_id=? WHERE id=? AND user_id=?", e.Amount, e.Description, e.Date, e.CategoryID, e.ID, userID)
	if err != nil {
		return err
	}
	n, err := res.RowsAffected()
	if err == nil && n == 0 {
		return sql.ErrNoRows
	}
	return err
}
func (r *ExpenseRepository) Delete(userID int64, id int) error {
	res, err := r.db.Exec("DELETE FROM expenses WHERE id=? AND user_id=?", id, userID)
	if err != nil {
		return err
	}
	n, err := res.RowsAffected()
	if err == nil && n == 0 {
		return sql.ErrNoRows
	}
	return err
}
func (r *ExpenseRepository) Stats(userID int64) ([]Stat, error) {
	rows, err := r.db.Query("SELECT c.name,COALESCE(SUM(e.amount),0) FROM categories c LEFT JOIN expenses e ON e.category_id=c.id AND e.user_id=? GROUP BY c.id,c.name ORDER BY SUM(e.amount) DESC", userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Stat
	for rows.Next() {
		var s Stat
		if err := rows.Scan(&s.Label, &s.Amount); err != nil {
			return nil, err
		}
		out = append(out, s)
	}
	return out, rows.Err()
}

type Stat struct {
	Label  string
	Amount float64
}

func (r *ExpenseRepository) MonthlyStats(userID int64) ([]Stat, error) {
	rows, err := r.db.Query("SELECT substr(date,1,7) AS month, COALESCE(SUM(amount),0) FROM expenses WHERE user_id=? GROUP BY month ORDER BY month", userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Stat
	for rows.Next() {
		var s Stat
		if err := rows.Scan(&s.Label, &s.Amount); err != nil {
			return nil, err
		}
		out = append(out, s)
	}
	return out, rows.Err()
}
func (r *ExpenseRepository) ExportRows(userID int64) (*sql.Rows, error) {
	return r.db.Query("SELECT e.date,e.description,c.name,e.amount FROM expenses e JOIN categories c ON c.id=e.category_id WHERE e.user_id=? ORDER BY e.date DESC", userID)
}
func (r *CategoryRepository) GetAll() ([]models.Category, error) {
	rows, err := r.db.Query("SELECT id,name FROM categories ORDER BY name")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []models.Category
	for rows.Next() {
		var c models.Category
		if err := rows.Scan(&c.ID, &c.Name); err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rows.Err()
}
func (r *UserRepository) Create(email, hash string) (int64, error) {
	res, err := r.db.Exec("INSERT INTO users(email,password_hash) VALUES(?,?)", strings.ToLower(strings.TrimSpace(email)), hash)
	if err != nil {
		return 0, err
	}
	id, err := res.LastInsertId()
	if err != nil {
		return 0, err
	} // Les dépenses historiques sans propriétaire sont attribuées au premier compte créé.
	_, _ = r.db.Exec("UPDATE expenses SET user_id=? WHERE user_id IS NULL", id)
	return id, nil
}
func (r *UserRepository) ByEmail(email string) (int64, string, error) {
	var id int64
	var hash string
	err := r.db.QueryRow("SELECT id,password_hash FROM users WHERE email=?", strings.ToLower(strings.TrimSpace(email))).Scan(&id, &hash)
	return id, hash, err
}
func (r *SessionRepository) Create(tokenHash string, userID int64, expires time.Time) error {
	_, err := r.db.Exec("INSERT INTO sessions(token_hash,user_id,expires_at) VALUES(?,?,?)", tokenHash, userID, expires.UTC().Format(time.RFC3339))
	return err
}
func (r *SessionRepository) UserID(tokenHash string) (int64, error) {
	var id int64
	var exp string
	err := r.db.QueryRow("SELECT user_id,expires_at FROM sessions WHERE token_hash=?", tokenHash).Scan(&id, &exp)
	if err != nil {
		return 0, err
	}
	t, err := time.Parse(time.RFC3339, exp)
	if err != nil || time.Now().After(t) {
		_, _ = r.db.Exec("DELETE FROM sessions WHERE token_hash=?", tokenHash)
		return 0, sql.ErrNoRows
	}
	return id, nil
}
func (r *SessionRepository) Delete(tokenHash string) error {
	_, err := r.db.Exec("DELETE FROM sessions WHERE token_hash=?", tokenHash)
	return err
}

var _ = fmt.Sprintf
