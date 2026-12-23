package main

import (
	"database/sql"
	"depenses-personnelles/internal/handlers"
	"depenses-personnelles/internal/repository"
	"errors"
	"log"
	_ "modernc.org/sqlite"
	"net/http"
	"os"
	"strings"
	"time"
)

func main() {
	loadEnv(".env")
	dbPath := env("DB_PATH", "expenses.db")
	db, err := sql.Open("sqlite", dbPath)
	if err != nil {
		log.Fatal(err)
	}
	defer db.Close()
	db.SetMaxOpenConns(1)
	if err = db.Ping(); err != nil {
		log.Fatal(err)
	}
	if err = repository.Migrate(db); err != nil {
		log.Fatal(err)
	}
	if err = repository.SeedCategories(db); err != nil {
		log.Fatal(err)
	}
	app, err := handlers.New(repository.NewExpenseRepository(db), repository.NewCategoryRepository(db), repository.NewUserRepository(db), repository.NewSessionRepository(db))
	if err != nil {
		log.Fatal(err)
	}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /{$}", app.Home)
	mux.HandleFunc("/", app.NotFound)
	mux.HandleFunc("GET /about", app.About)
	mux.HandleFunc("GET /ping", app.Ping)
	mux.HandleFunc("GET /register", app.RegisterForm)
	mux.HandleFunc("POST /register", app.Register)
	mux.HandleFunc("GET /login", app.LoginForm)
	mux.HandleFunc("POST /login", app.Login)
	mux.HandleFunc("POST /logout", app.Logout)
	mux.HandleFunc("GET /expenses", app.RequireAuth(app.Expenses))
	mux.HandleFunc("GET /expenses/new", app.RequireAuth(app.NewExpenseForm))
	mux.HandleFunc("POST /expenses", app.RequireAuth(app.CreateExpense))
	mux.HandleFunc("GET /expenses/{id}/edit", app.RequireAuth(app.EditExpenseForm))
	mux.HandleFunc("POST /expenses/{id}/edit", app.RequireAuth(app.UpdateExpense))
	mux.HandleFunc("POST /expenses/{id}/delete", app.RequireAuth(app.DeleteExpense))
	mux.HandleFunc("GET /stats", app.RequireAuth(app.Statistics))
	mux.HandleFunc("GET /export.csv", app.RequireAuth(app.ExportCSV))
	mux.Handle("/static/", http.StripPrefix("/static/", http.FileServer(http.Dir("web/static"))))
	addr := env("APP_ADDR", ":8080")
	srv := &http.Server{Addr: addr, Handler: securityHeaders(recoverer(logRequests(mux))), ReadHeaderTimeout: 5 * time.Second, IdleTimeout: 60 * time.Second}
	log.Printf("Serveur démarré : http://localhost%s", addr)
	if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
		log.Fatal(err)
	}
}
func env(k, def string) string {
	if v := strings.TrimSpace(os.Getenv(k)); v != "" {
		return v
	}
	return def
}
func loadEnv(path string) {
	b, err := os.ReadFile(path)
	if err != nil {
		return
	}
	for _, line := range strings.Split(string(b), "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		p := strings.SplitN(line, "=", 2)
		if len(p) == 2 && os.Getenv(strings.TrimSpace(p[0])) == "" {
			_ = os.Setenv(strings.TrimSpace(p[0]), strings.Trim(strings.TrimSpace(p[1]), "\"'"))
		}
	}
}
func logRequests(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		log.Printf("%s %s", r.Method, r.URL.Path)
		next.ServeHTTP(w, r)
	})
}
func recoverer(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		defer func() {
			if v := recover(); v != nil {
				log.Printf("panic: %v", v)
				http.Error(w, "Erreur interne du serveur", http.StatusInternalServerError)
			}
		}()
		next.ServeHTTP(w, r)
	})
}
func securityHeaders(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("X-Frame-Options", "DENY")
		w.Header().Set("Referrer-Policy", "strict-origin-when-cross-origin")
		next.ServeHTTP(w, r)
	})
}
