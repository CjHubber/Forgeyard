// main.go - Chi router application

package main

import (
	"bytes"
	"context"
	"encoding/json"
	"log"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	chimiddleware "github.com/go-chi/chi/v5/middleware"
)

type WriteRequest struct {
	Filepath string `json:"filepath"`
	Content  string `json:"content"`
}

func main() {
	secret := os.Getenv("CONTROL_API_SECRET")

	r := chi.NewRouter()

	// Standard middleware stack
	r.Use(chimiddleware.RequestID)
	r.Use(chimiddleware.RealIP)
	r.Use(chimiddleware.Logger)
	r.Use(chimiddleware.Recoverer)
	r.Use(chimiddleware.Timeout(60 * time.Second))

	// Auth middleware
	r.Use(func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.Header.Get("Authorization") != "Bearer "+secret {
				respondJSON(w, http.StatusUnauthorized, map[string]string{"error": "Unauthorized"})
				return
			}
			next.ServeHTTP(w, r)
		})
	})

	r.Get("/health", func(w http.ResponseWriter, r *http.Request) {
		respondJSON(w, http.StatusOK, map[string]string{"status": "ok"})
	})

	r.Post("/write", func(w http.ResponseWriter, r *http.Request) {
		var req WriteRequest
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			respondJSON(w, http.StatusBadRequest, map[string]string{"error": "Invalid request body"})
			return
		}

		if req.Filepath == "" || req.Content == "" {
			respondJSON(w, http.StatusBadRequest, map[string]string{"error": "filepath and content required"})
			return
		}

		clean := filepath.Clean(req.Filepath)
		if !strings.HasPrefix(clean, "/app/") && clean != "/app" {
			respondJSON(w, http.StatusForbidden, map[string]string{"error": "filepath must be within /app"})
			return
		}

		if err := os.MkdirAll(filepath.Dir(clean), 0755); err != nil {
			respondJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
			return
		}

		if err := os.WriteFile(clean, []byte(req.Content), 0666); err != nil {
			respondJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
			return
		}

		respondJSON(w, http.StatusOK, map[string]string{"written": clean})
	})

	r.Get("/read", func(w http.ResponseWriter, r *http.Request) {
		filePath := r.URL.Query().Get("filePath")
		if filePath == "" {
			respondJSON(w, http.StatusBadRequest, map[string]string{"error": "filePath required"})
			return
		}

		content, err := os.ReadFile(filePath)
		if err != nil {
			respondJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
			return
		}

		respondJSON(w, http.StatusOK, map[string]interface{}{"filePath": filePath, "content": string(content)})
	})

	r.Post("/exec", func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			Command string `json:"command"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil || req.Command == "" {
			respondJSON(w, http.StatusBadRequest, map[string]string{"error": "command required"})
			return
		}

		args := strings.Fields(req.Command)
		if len(args) == 0 {
			respondJSON(w, http.StatusBadRequest, map[string]string{"error": "command required"})
			return
		}

		ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
		defer cancel()

		cmd := exec.CommandContext(ctx, args[0], args[1:]...)
		cmd.Dir = "/app"
		cmd.Env = []string{"PATH=/usr/local/bin:/usr/bin:/bin", "HOME=/app"}
		var stdout, stderr bytes.Buffer
		cmd.Stdout = &stdout
		cmd.Stderr = &stderr

		exitCode := 0
		runErr := cmd.Run()
		if runErr != nil {
			if exitErr, ok := runErr.(*exec.ExitError); ok {
				exitCode = exitErr.ExitCode()
			} else {
				exitCode = 1
				// Surface Go-level errors (e.g. binary not found) in stderr
				if stderr.Len() == 0 {
					stderr.WriteString(runErr.Error())
				}
			}
		}

		respondJSON(w, http.StatusOK, map[string]interface{}{
			"stdout":   strings.TrimSpace(stdout.String()),
			"stderr":   strings.TrimSpace(stderr.String()),
			"exitCode": exitCode,
		})
	})

	r.Get("/tree", func(w http.ResponseWriter, r *http.Request) {
		root := r.URL.Query().Get("root")
		if root == "" {
			root = "/app"
		}

		ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
		defer cancel()

		out, err := exec.CommandContext(ctx, "find", root, "-not", "-path", "*/node_modules/*").Output()
		if err != nil {
			respondJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
			return
		}

		files := strings.Split(strings.TrimSpace(string(out)), "\n")
		respondJSON(w, http.StatusOK, map[string]interface{}{"root": root, "files": files})
	})

	port := os.Getenv("PORT")
	if port == "" {
		port = "8080"
	}

	log.Printf("Server starting on port %s", port)
	log.Fatal(http.ListenAndServe(":"+port, r))
}

func respondJSON(w http.ResponseWriter, status int, data interface{}) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(data)
}
