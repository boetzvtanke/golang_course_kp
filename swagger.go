package main

import (
	"embed"
	"net/http"

	swaggerFiles "github.com/swaggo/files/v2"
)

//go:embed docs/swagger.html docs/openapi.json
var swaggerDocs embed.FS

func addSwagger(mux *http.ServeMux) {
	mux.HandleFunc("GET /swagger/{$}", func(w http.ResponseWriter, r *http.Request) {
		http.ServeFileFS(w, r, swaggerDocs, "docs/swagger.html")
	})
	mux.HandleFunc("GET /swagger/openapi.json", func(w http.ResponseWriter, r *http.Request) {
		http.ServeFileFS(w, r, swaggerDocs, "docs/openapi.json")
	})
	assets := http.FileServerFS(swaggerFiles.FS)
	mux.Handle("GET /swagger/assets/", http.StripPrefix("/swagger/assets/", assets))
}
