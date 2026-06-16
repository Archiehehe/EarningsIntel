package main

import (
	"fmt"
	"log"
	"net/http"
	"strings"

	"insider-earnings-tracker/internal/config"
	"insider-earnings-tracker/internal/database"
	"insider-earnings-tracker/internal/watchlist"
	"insider-earnings-tracker/templates"

	"github.com/go-chi/chi/v5"
)

func main() {
	cfg := config.Load()

	db, err := database.Open(cfg.DatabasePath)
	if err != nil {
		log.Fatal(err)
	}
	defer db.Close()

	watchlistRepo := watchlist.NewRepository(db)

	r := chi.NewRouter()

	r.Handle("/static/*", http.StripPrefix("/static/", http.FileServer(http.Dir("./static"))))

	r.Get("/health", func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, "ok")
	})

	r.Get("/", func(w http.ResponseWriter, r *http.Request) {
		templates.Layout("Home", nil).Render(r.Context(), w)
	})

	r.Get("/watchlist", func(w http.ResponseWriter, r *http.Request) {
		items, err := watchlistRepo.List(r.Context())
		if err != nil {
			http.Error(w, "failed to load watchlist", http.StatusInternalServerError)
			return
		}

		templates.Layout("Watchlist", items).Render(r.Context(), w)
	})

	r.Post("/watchlist", func(w http.ResponseWriter, r *http.Request) {
		if err := r.ParseForm(); err != nil {
			http.Error(w, "invalid form", http.StatusBadRequest)
			return
		}

		ticker := strings.ToUpper(strings.TrimSpace(r.FormValue("ticker")))
		companyName := strings.TrimSpace(r.FormValue("company_name"))

		if ticker == "" {
			http.Error(w, "ticker is required", http.StatusBadRequest)
			return
		}

		if err := watchlistRepo.Create(r.Context(), ticker, companyName); err != nil {
			http.Error(w, "failed to save ticker", http.StatusInternalServerError)
			return
		}

		http.Redirect(w, r, "/watchlist", http.StatusSeeOther)
	})

	r.Post("/watchlist/{id}/delete", func(w http.ResponseWriter, r *http.Request) {
		id := chi.URLParam(r, "id")

		if err := watchlistRepo.Delete(r.Context(), id); err != nil {
			http.Error(w, "failed to delete ticker", http.StatusInternalServerError)
			return
		}

		http.Redirect(w, r, "/watchlist", http.StatusSeeOther)
	})

	addr := ":" + cfg.Port
	log.Printf("server running on http://localhost%s", addr)

	if err := http.ListenAndServe(addr, r); err != nil {
		log.Fatal(err)
	}
}
