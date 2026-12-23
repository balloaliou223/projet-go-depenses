package handlers

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"encoding/base64"
	"encoding/csv"
	"encoding/hex"
	"errors"
	"fmt"
	"html/template"
	"io"
	"log"
	"math"
	"net/http"
	"net/mail"
	"strconv"
	"strings"
	"time"

	"depenses-personnelles/internal/models"
	"depenses-personnelles/internal/repository"
)

const cookieName = "depenses_session"
const sessionDuration = 24 * time.Hour

type App struct {
	expenses   *repository.ExpenseRepository
	categories *repository.CategoryRepository
	users      *repository.UserRepository
	sessions   *repository.SessionRepository
	tmpl       *template.Template
}
type PageData struct {
	Title                                             string
	Expenses                                          []models.Expense
	Categories                                        []models.Category
	Error, Amount, Description, Date, From, To, Email string
	CategoryID, FilterCat                             int
	Stats                                             []repository.Stat
	MonthlyStats                                      []repository.Stat
	UserEmail                                         string
}

func New(e *repository.ExpenseRepository, c *repository.CategoryRepository, u *repository.UserRepository, s *repository.SessionRepository) (*App, error) {
	t, err := template.New("pages").Funcs(template.FuncMap{"percent": func(v, max float64) float64 {
		if max <= 0 {
			return 0
		}
		return v / max * 100
	}}).ParseGlob("web/templates/*.html")
	if err != nil {
		return nil, err
	}
	return &App{e, c, u, s, t}, nil
}
func (a *App) render(w http.ResponseWriter, n string, d PageData) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	if err := a.tmpl.ExecuteTemplate(w, n, d); err != nil {
		log.Printf("template %s: %v", n, err)
		http.Error(w, "Erreur interne du serveur", 500)
	}
}
func (a *App) userID(r *http.Request) (int64, bool) {
	c, err := r.Cookie(cookieName)
	if err != nil {
		return 0, false
	}
	id, err := a.sessions.UserID(tokenDigest(c.Value))
	return id, err == nil
}
func (a *App) requireAuth(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if _, ok := a.userID(r); !ok {
			http.Redirect(w, r, "/login", http.StatusSeeOther)
			return
		}
		next(w, r)
	}
}
func (a *App) Home(w http.ResponseWriter, r *http.Request) {
	_, ok := a.userID(r)
	d := PageData{Title: "Accueil"}
	if ok {
		d.Title = "Accueil"
	}
	a.render(w, "home.html", d)
}
func (a *App) About(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	_, _ = io.WriteString(w, "Application web de gestion des dépenses personnelles.")
}
func (a *App) Ping(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	_, _ = io.WriteString(w, "pong")
}
func (a *App) RegisterForm(w http.ResponseWriter, r *http.Request) {
	a.render(w, "register.html", PageData{Title: "Créer un compte"})
}
func (a *App) Register(w http.ResponseWriter, r *http.Request) {
	if err := r.ParseForm(); err != nil {
		http.Error(w, "Formulaire invalide", 400)
		return
	}
	email := strings.TrimSpace(r.FormValue("email"))
	password := r.FormValue("password")
	if _, err := mail.ParseAddress(email); err != nil || len(email) > 254 {
		a.render(w, "register.html", PageData{Title: "Créer un compte", Error: "Adresse e-mail invalide.", Email: email})
		return
	}
	if len(password) < 10 {
		a.render(w, "register.html", PageData{Title: "Créer un compte", Error: "Le mot de passe doit contenir au moins 10 caractères.", Email: email})
		return
	}
	hash, err := hashPassword(password)
	if err != nil {
		http.Error(w, "Impossible de créer le compte", 500)
		return
	}
	id, err := a.users.Create(email, hash)
	if err != nil {
		a.render(w, "register.html", PageData{Title: "Créer un compte", Error: "Cette adresse e-mail est peut-être déjà utilisée.", Email: email})
		return
	}
	if err = a.startSession(w, id); err != nil {
		http.Error(w, "Impossible de créer la session", 500)
		return
	}
	http.Redirect(w, r, "/expenses", http.StatusSeeOther)
}
func (a *App) LoginForm(w http.ResponseWriter, r *http.Request) {
	a.render(w, "login.html", PageData{Title: "Connexion"})
}
func (a *App) Login(w http.ResponseWriter, r *http.Request) {
	if err := r.ParseForm(); err != nil {
		http.Error(w, "Formulaire invalide", 400)
		return
	}
	id, stored, err := a.users.ByEmail(r.FormValue("email"))
	if err != nil || !verifyPassword(r.FormValue("password"), stored) {
		a.render(w, "login.html", PageData{Title: "Connexion", Email: r.FormValue("email"), Error: "E-mail ou mot de passe incorrect."})
		return
	}
	if err = a.startSession(w, id); err != nil {
		http.Error(w, "Impossible de créer la session", 500)
		return
	}
	http.Redirect(w, r, "/expenses", http.StatusSeeOther)
}
func (a *App) startSession(w http.ResponseWriter, id int64) error {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		return err
	}
	token := base64.RawURLEncoding.EncodeToString(b)
	if err := a.sessions.Create(tokenDigest(token), id, time.Now().Add(sessionDuration)); err != nil {
		return err
	}
	http.SetCookie(w, &http.Cookie{Name: cookieName, Value: token, Path: "/", HttpOnly: true, Secure: false, SameSite: http.SameSiteLaxMode, Expires: time.Now().Add(sessionDuration), MaxAge: int(sessionDuration.Seconds())})
	return nil
}
func (a *App) Logout(w http.ResponseWriter, r *http.Request) {
	if c, err := r.Cookie(cookieName); err == nil {
		_ = a.sessions.Delete(tokenDigest(c.Value))
	}
	http.SetCookie(w, &http.Cookie{Name: cookieName, Value: "", Path: "/", HttpOnly: true, SameSite: http.SameSiteLaxMode, MaxAge: -1})
	http.Redirect(w, r, "/login", http.StatusSeeOther)
}
func (a *App) Expenses(w http.ResponseWriter, r *http.Request) {
	uid, _ := a.userID(r)
	cats, err := a.categories.GetAll()
	if err != nil {
		a.serverError(w, r)
		return
	}
	cat, _ := strconv.Atoi(r.URL.Query().Get("category"))
	from, to := r.URL.Query().Get("from"), r.URL.Query().Get("to")
	items, err := a.expenses.Filter(uid, cat, from, to)
	if err != nil {
		a.serverError(w, r)
		return
	}
	a.render(w, "expenses.html", PageData{Title: "Mes dépenses", Expenses: items, Categories: cats, FilterCat: cat, From: from, To: to})
}
func (a *App) NewExpenseForm(w http.ResponseWriter, r *http.Request) {
	cats, err := a.categories.GetAll()
	if err != nil {
		a.serverError(w, r)
		return
	}
	a.render(w, "new_expense.html", PageData{Title: "Ajouter une dépense", Categories: cats, Date: time.Now().Format("2006-01-02")})
}
func (a *App) CreateExpense(w http.ResponseWriter, r *http.Request) {
	if err := r.ParseForm(); err != nil {
		http.Error(w, "Formulaire invalide", 400)
		return
	}
	uid, _ := a.userID(r)
	amt, pe := strconv.ParseFloat(strings.TrimSpace(r.FormValue("amount")), 64)
	cat, ce := strconv.Atoi(r.FormValue("category_id"))
	desc, date := strings.TrimSpace(r.FormValue("description")), strings.TrimSpace(r.FormValue("date"))
	if pe != nil || ce != nil || math.IsNaN(amt) || math.IsInf(amt, 0) {
		a.newError(w, amt, desc, date, cat, "Montant ou catégorie invalide.")
		return
	}
	if err := a.expenses.Create(uid, models.Expense{Amount: amt, Description: desc, Date: date, CategoryID: cat}); err != nil {
		a.newError(w, amt, desc, date, cat, err.Error())
		return
	}
	http.Redirect(w, r, "/expenses", 303)
}
func (a *App) newError(w http.ResponseWriter, amt float64, desc, date string, cat int, msg string) {
	cats, _ := a.categories.GetAll()
	a.render(w, "new_expense.html", PageData{Title: "Ajouter une dépense", Categories: cats, Error: msg, Amount: strconv.FormatFloat(amt, 'f', -1, 64), Description: desc, Date: date, CategoryID: cat})
}
func (a *App) EditExpenseForm(w http.ResponseWriter, r *http.Request) {
	uid, _ := a.userID(r)
	id, err := strconv.Atoi(r.PathValue("id"))
	if err != nil || id < 1 {
		http.NotFound(w, r)
		return
	}
	e, err := a.expenses.GetByID(uid, id)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	cats, err := a.categories.GetAll()
	if err != nil {
		a.serverError(w, r)
		return
	}
	a.render(w, "edit_expense.html", PageData{Title: "Modifier une dépense", Categories: cats, Amount: strconv.FormatFloat(e.Amount, 'f', 2, 64), Description: e.Description, Date: e.Date, CategoryID: e.CategoryID})
}
func (a *App) UpdateExpense(w http.ResponseWriter, r *http.Request) {
	uid, _ := a.userID(r)
	id, err := strconv.Atoi(r.PathValue("id"))
	if err != nil || id < 1 {
		http.NotFound(w, r)
		return
	}
	if err = r.ParseForm(); err != nil {
		http.Error(w, "Formulaire invalide", 400)
		return
	}
	amt, pe := strconv.ParseFloat(strings.TrimSpace(r.FormValue("amount")), 64)
	cat, ce := strconv.Atoi(r.FormValue("category_id"))
	desc, date := strings.TrimSpace(r.FormValue("description")), strings.TrimSpace(r.FormValue("date"))
	if pe != nil || ce != nil || math.IsNaN(amt) || math.IsInf(amt, 0) {
		a.editError(w, amt, desc, date, cat, "Montant ou catégorie invalide.")
		return
	}
	err = a.expenses.Update(uid, models.Expense{ID: id, Amount: amt, Description: desc, Date: date, CategoryID: cat})
	if errors.Is(err, sql.ErrNoRows) {
		http.NotFound(w, r)
		return
	}
	if err != nil {
		a.editError(w, amt, desc, date, cat, err.Error())
		return
	}
	http.Redirect(w, r, "/expenses", 303)
}
func (a *App) editError(w http.ResponseWriter, amt float64, desc, date string, cat int, msg string) {
	cats, _ := a.categories.GetAll()
	a.render(w, "edit_expense.html", PageData{Title: "Modifier une dépense", Categories: cats, Amount: strconv.FormatFloat(amt, 'f', -1, 64), Description: desc, Date: date, CategoryID: cat, Error: msg})
}
func (a *App) DeleteExpense(w http.ResponseWriter, r *http.Request) {
	uid, _ := a.userID(r)
	id, err := strconv.Atoi(r.PathValue("id"))
	if err != nil || id < 1 {
		http.NotFound(w, r)
		return
	}
	if err = a.expenses.Delete(uid, id); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			http.NotFound(w, r)
		} else {
			a.serverError(w, r)
		}
		return
	}
	http.Redirect(w, r, "/expenses", 303)
}
func (a *App) Statistics(w http.ResponseWriter, r *http.Request) {
	uid, _ := a.userID(r)
	stats, err := a.expenses.Stats(uid)
	if err != nil {
		a.serverError(w, r)
		return
	}
	monthly, err := a.expenses.MonthlyStats(uid)
	if err != nil {
		a.serverError(w, r)
		return
	}
	a.render(w, "stats.html", PageData{Title: "Statistiques", Stats: stats, MonthlyStats: monthly})
}
func (a *App) ExportCSV(w http.ResponseWriter, r *http.Request) {
	uid, _ := a.userID(r)
	rows, err := a.expenses.ExportRows(uid)
	if err != nil {
		a.serverError(w, r)
		return
	}
	defer rows.Close()
	w.Header().Set("Content-Type", "text/csv; charset=utf-8")
	w.Header().Set("Content-Disposition", "attachment; filename=depenses.csv")
	w.Write([]byte("\xEF\xBB\xBF"))
	cw := csv.NewWriter(w)
	_ = cw.Write([]string{"Date", "Description", "Catégorie", "Montant"})
	for rows.Next() {
		var d, desc, cat string
		var amount float64
		if err := rows.Scan(&d, &desc, &cat, &amount); err != nil {
			a.serverError(w, r)
			return
		}
		_ = cw.Write([]string{d, desc, cat, fmt.Sprintf("%.2f", amount)})
	}
	cw.Flush()
	if err := cw.Error(); err != nil {
		log.Printf("export CSV: %v", err)
	}
}
func (a *App) serverError(w http.ResponseWriter, r *http.Request) {
	w.WriteHeader(500)
	a.render(w, "error.html", PageData{Title: "Erreur", Error: "Une erreur interne est survenue."})
}

const pbkdfIterations = 210000

func tokenDigest(s string) string { h := sha256.Sum256([]byte(s)); return hex.EncodeToString(h[:]) }
func hashPassword(password string) (string, error) {
	salt := make([]byte, 16)
	if _, err := rand.Read(salt); err != nil {
		return "", err
	}
	key := pbkdf2([]byte(password), salt, pbkdfIterations, 32)
	return fmt.Sprintf("pbkdf2-sha256$%d$%s$%s", pbkdfIterations, base64.RawStdEncoding.EncodeToString(salt), base64.RawStdEncoding.EncodeToString(key)), nil
}
func verifyPassword(password, encoded string) bool {
	p := strings.Split(encoded, "$")
	if len(p) != 4 || p[0] != "pbkdf2-sha256" {
		return false
	}
	iterations, err := strconv.Atoi(p[1])
	if err != nil || iterations < 100000 || iterations > 1000000 {
		return false
	}
	salt, err := base64.RawStdEncoding.DecodeString(p[2])
	if err != nil {
		return false
	}
	want, err := base64.RawStdEncoding.DecodeString(p[3])
	if err != nil {
		return false
	}
	got := pbkdf2([]byte(password), salt, iterations, len(want))
	return hmac.Equal(got, want)
}
func pbkdf2(password, salt []byte, iterations, keyLen int) []byte {
	hLen := 32
	blocks := (keyLen + hLen - 1) / hLen
	out := make([]byte, 0, blocks*hLen)
	for i := 1; i <= blocks; i++ {
		msg := make([]byte, len(salt)+4)
		copy(msg, salt)
		msg[len(salt)] = byte(i >> 24)
		msg[len(salt)+1] = byte(i >> 16)
		msg[len(salt)+2] = byte(i >> 8)
		msg[len(salt)+3] = byte(i)
		mac := hmac.New(sha256.New, password)
		mac.Write(msg)
		u := mac.Sum(nil)
		t := append([]byte(nil), u...)
		for j := 1; j < iterations; j++ {
			mac = hmac.New(sha256.New, password)
			mac.Write(u)
			u = mac.Sum(nil)
			for k := range t {
				t[k] ^= u[k]
			}
		}
		out = append(out, t...)
	}
	return out[:keyLen]
}

func (a *App) RequireAuth(next http.HandlerFunc) http.HandlerFunc { return a.requireAuth(next) }

func (a *App) NotFound(w http.ResponseWriter, r *http.Request) {
	w.WriteHeader(http.StatusNotFound)
	a.render(w, "error.html", PageData{Title: "Page introuvable", Error: "La page demandée n'existe pas (404)."})
}
