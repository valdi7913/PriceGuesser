package main

import (
	"net/http"

	"PriceGuesser/templates/pages"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
)

func main() {
	r := chi.NewRouter()
	r.Use(middleware.Logger)
	r.Get("/", func(w http.ResponseWriter, r *http.Request) {
		pages.Index().Render(r.Context(), w)
	})
	r.Get("/play", func(w http.ResponseWriter, r *http.Request) {
		pages.Play().Render(r.Context(), w)
	})
	r.Get("/about", func(w http.ResponseWriter, r *http.Request) {
		pages.About().Render(r.Context(), w)
	})
	r.Handle("/assets/*", http.StripPrefix("/assets/", http.FileServer(http.Dir("static"))))
	http.ListenAndServe(":3000", r)
}
