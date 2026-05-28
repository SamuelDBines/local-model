package main

import (
	"context"
	"fmt"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
)

func main() {
	cfg := loadConfig()

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	if err := startLlamaServers(ctx, cfg); err != nil {
		log.Fatal(err)
	}

	log.Println("waiting for chat + embedding llama-server processes...")
	if err := waitForLlamaReady(ctx, cfg); err != nil {
		log.Fatal(err)
	}
	log.Println("llama-server backends ready")

	store, err := openStore(cfg.DBPath)
	if err != nil {
		log.Fatal("db:", err)
	}
	defer store.Close()

	svc := newService(cfg, store, newLlamaClients(cfg))
	handler := newAPIServer(svc)

	srv := &http.Server{
		Addr:         cfg.HTTPAddr,
		Handler:      handler,
		ReadTimeout:  cfg.HTTPReadTimeout,
		WriteTimeout: cfg.HTTPWriteTimeout,
	}

	go func() {
		log.Printf("embeddingllama API listening on http://%s", cfg.HTTPAddr)
		log.Printf("chat model: %s (port %s)", cfg.ChatModelPath, cfg.ChatPort)
		log.Printf("embed model: %s (port %s)", cfg.EmbedModelPath, cfg.EmbedPort)
		log.Printf("database: %s", cfg.DBPath)
		if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			log.Fatal(err)
		}
	}()

	<-ctx.Done()
	log.Println("shutting down...")
	shutdownCtx, cancel := context.WithTimeout(context.Background(), cfg.HTTPWriteTimeout)
	defer cancel()
	_ = srv.Shutdown(shutdownCtx)
	fmt.Println("bye")
}
