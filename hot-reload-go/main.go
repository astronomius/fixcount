// main.go
package main

import (
	"fmt"
	"log"
	"net/http"

	"hot-reload-go/internal/config"
	"hot-reload-go/internal/handlers"
)

func main() {
	// Load application configuration from environment variables
	cfg := config.Load()

	// Create a new HTTP router/mux
	mux := http.NewServeMux()

	// Register our application routes
	// Each handler is responsible for a specific endpoint
	mux.HandleFunc("/", handlers.HomeHandler)
	mux.HandleFunc("/health", handlers.HealthHandler)
	mux.HandleFunc("/api/users", handlers.UsersHandler)

	// Build the server address from configuration
	addr := fmt.Sprintf(":%s", cfg.Port)

	// Log startup information
	log.Printf("Starting server on %s", addr)
	log.Printf("Environment: %s", cfg.Environment)

	// Start the HTTP server
	// This blocks until the server is shut down
	if err := http.ListenAndServe(addr, mux); err != nil {
		log.Fatalf("Server failed to start: %v", err)
	}
}
