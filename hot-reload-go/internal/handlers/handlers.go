// internal/handlers/handlers.go
package handlers

import (
	"encoding/json"
	"net/http"
	"time"
)

// Response is a generic JSON response structure
// Used for consistent API responses across all endpoints
type Response struct {
	Message   string      `json:"message"`
	Data      interface{} `json:"data,omitempty"`
	Timestamp time.Time   `json:"timestamp"`
}

// User represents a user in our system
// In a real application, this would come from a database
type User struct {
	ID    int    `json:"id"`
	Name  string `json:"name"`
	Email string `json:"email"`
}

// HomeHandler handles requests to the root endpoint
// Returns a welcome message - try changing this to see hot reload in action!
func HomeHandler(w http.ResponseWriter, r *http.Request) {
	// Only accept requests to exactly "/"
	if r.URL.Path != "/" {
		http.NotFound(w, r)
		return
	}

	response := Response{
		Message:   "Welcome bitch to the fucking hot reload api!!!",
		Timestamp: time.Now(),
	}

	// Set content type and encode response as JSON
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(response)
}

// HealthHandler provides a health check endpoint
// Useful for container orchestration and load balancers
func HealthHandler(w http.ResponseWriter, r *http.Request) {
	response := Response{
		Message:   "OK",
		Data:      map[string]string{"status": "healthy"},
		Timestamp: time.Now(),
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(response)
}

// UsersHandler returns a list of mock users
// Demonstrates JSON serialization with hot reloading
func UsersHandler(w http.ResponseWriter, r *http.Request) {
	// Mock user data - in production, this would come from a database
	users := []User{
		{ID: 1, Name: "Alice Johnson", Email: "alice@example.com"},
		{ID: 2, Name: "Bob Smith", Email: "bob@example.com"},
		{ID: 3, Name: "Charlie Brown", Email: "charlie@example.com"},
	}

	response := Response{
		Message:   "Users retrieved successfully",
		Data:      users,
		Timestamp: time.Now(),
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(response)
}
