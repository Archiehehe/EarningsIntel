package main

import (
	"fmt"
	"log"
	"net/http"

	"insider-earnings-tracker/internal/database"
	"insider-earnings-tracker/templates"

	"github.com/go-chi/chi/v5"
)

func main() {
	db, err := database.Open("./data/app.db")
	if err != nil {
		log.Fatal(err)
	}
	defer db.Close()

	r := chi.NewRouter()

	r.Get("/health", func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, "ok")
	})

	r.Get("/", func(w http.ResponseWriter, r *http.Request) {
		templates.Layout("Home").Render(r.Context(), w)
	})

	r.Get("/watchlist", func(w http.ResponseWriter, r *http.Request) {
		templates.Layout("Watchlist").Render(r.Context(), w)
	})

	addr := ":8080"
	log.Printf("server running on http://localhost%s", addr)

	if err := http.ListenAndServe(addr, r); err != nil {
		log.Fatal(err)
	}
}
