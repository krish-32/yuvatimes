package main

import (
	"log"
	"net/http"
	"time"

	"backend/internal/config"
	"backend/internal/handlers"
	"backend/internal/repository"
	"backend/internal/router"
)

func main() {
	cfg := config.Load()

	repo, err := repository.NewRepository(cfg.DBPath, cfg.TursoURL, cfg.TursoAuthToken)
	if err != nil {
		log.Fatalf("failed to initialize repository: %v", err)
	}

	h := handlers.NewHandler(repo)
	r := router.New(h)

	srv := &http.Server{
		Addr:              cfg.Port,
		Handler:           r,
		ReadHeaderTimeout: 10 * time.Second,
	}
	log.Printf("backend listening on port %s", cfg.Port)
	if err := srv.ListenAndServe(); err != nil {
		log.Fatalf("server failed: %v", err)
	}
}
