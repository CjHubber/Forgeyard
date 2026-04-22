// main.go - Forge MCP Server (MCP HTTP transport, JSON-RPC 2.0)

package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"os"
	"os/exec"
	"sort"
	"strconv"
	"strings"

	"github.com/go-chi/chi/v5"
	chimiddleware "github.com/go-chi/chi/v5/middleware"
)

// ---- JSON-RPC types --------------------------------------------------------

type RPCRequest struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      *json.RawMessage `json:"id,omitempty"` // omitempty so notifications have no id
	Method  string          `json:"method"`
	Params  json.RawMessage `json:"params,omitempty"`
}

type RPCResponse struct {
	JSONRPC string      `json:"jsonrpc"`
	ID      interface{} `json:"id"`
	Result  interface{} `json:"result,omitempty"`
	Error   *RPCError   `json:"error,omitempty"`
}

type RPCError struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
}

const (
	errParse     = -32700
	errInvalid   = -32600
	errNotFound  = -32601
	errInternal  = -32603
)

// ---- Config ----------------------------------------------------------------

var (
	maxEnvs  int
	network  string
	appImage string
	secret   string
)

// ---- Docker helpers --------------------------------------------------------

func dockerRun(args ...string) (string, error) {
	var stdout, stderr bytes.Buffer
	cmd := exec.Command("docker", args...)
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		return "", fmt.Errorf("%s", strings.TrimSpace(stderr.String()))
	}
	return strings.TrimSpace(stdout.String()), nil
}

func getAppIds() ([]int, error) {
	out, err := dockerRun("ps", "--filter", "label=platform.role=app", "--format", "{{.Names}}")
	if err != nil {
		return nil, err
	}
	var ids []int
	for _, name := range strings.Split(out, "\n") {
		name = strings.TrimSpace(name)
		if name == "" {
			continue
		}
		n, err := strconv.Atoi(strings.TrimPrefix(name, "app-"))
		if err == nil {
			ids = append(ids, n)
		}
	}
	return ids, nil
}

// ---- Tool implementations --------------------------------------------------

func toolListEnvironments() (interface{}, error) {
	out, err := dockerRun(
		"ps",
		"--filter", "label=platform.env=true",
		"--format", `{"id":"{{.Names}}","status":"{{.Status}}"}`,
	)
	if err != nil {
		return nil, err
	}

	type Env struct {
		ID         string `json:"id"`
		Status     string `json:"status"`
		ControlAPI string `json:"controlApi"`
		AppURL     string `json:"appUrl"`
	}

	var envs []Env
	for _, line := range strings.Split(out, "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		var e Env
		if err := json.Unmarshal([]byte(line), &e); err != nil {
			continue
		}
		e.ControlAPI = fmt.Sprintf("http://%s:8080", e.ID)
		if n, err := strconv.Atoi(strings.TrimPrefix(e.ID, "app-")); err == nil {
			e.AppURL = fmt.Sprintf("http://localhost:%d", 8000+n)
		}
		envs = append(envs, e)
	}
	if envs == nil {
		envs = []Env{}
	}
	return map[string]interface{}{"environments": envs}, nil
}

func toolSpawnEnvironment() (interface{}, error) {
	ids, err := getAppIds()
	if err != nil {
		return nil, err
	}
	if len(ids) >= maxEnvs {
		return nil, fmt.Errorf("environment cap reached (%d)", maxEnvs)
	}

	nextID := 1
	if len(ids) > 0 {
		sort.Ints(ids)
		nextID = ids[len(ids)-1] + 1
	}

	appName := fmt.Sprintf("app-%d", nextID)
	mongoName := fmt.Sprintf("mongo-%d", nextID)
	volumeName := fmt.Sprintf("mongo-%d-data", nextID)

	if _, err := dockerRun(
		"run", "-d",
		"--name", mongoName,
		"--network", network,
		"--label", "platform.env=true",
		"--label", fmt.Sprintf("platform.id=%d", nextID),
		"--label", "platform.role=mongo",
		"-v", volumeName+":/data/db",
		"mongo:7",
	); err != nil {
		return nil, err
	}

	controlPort := 9000 + nextID
	appPort := 8000 + nextID
	if _, err := dockerRun(
		"run", "-d",
		"--name", appName,
		"--network", network,
		"--label", "platform.env=true",
		"--label", fmt.Sprintf("platform.id=%d", nextID),
		"--label", "platform.role=app",
		"-p", fmt.Sprintf("%d:8080", controlPort),
		"-p", fmt.Sprintf("%d:3000", appPort),
		"-e", fmt.Sprintf("MONGO_URL=mongodb://%s:27017", mongoName),
		"-e", "CONTROL_API_SECRET="+secret,
		appImage,
	); err != nil {
		return nil, err
	}

	return map[string]interface{}{
		"id":         nextID,
		"app":        appName,
		"mongo":      mongoName,
		"volume":     volumeName,
		"controlApi": fmt.Sprintf("http://%s:8080", appName),
		"appUrl":     fmt.Sprintf("http://localhost:%d", appPort),
	}, nil
}

func toolTeardownEnvironment(params json.RawMessage) (interface{}, error) {
	var args struct {
		ID string `json:"id"`
	}
	if err := json.Unmarshal(params, &args); err != nil || args.ID == "" {
		return nil, fmt.Errorf("id is required")
	}

	if _, err := dockerRun("rm", "-f", "app-"+args.ID, "mongo-"+args.ID); err != nil {
		return nil, err
	}
	if _, err := dockerRun("volume", "rm", "mongo-"+args.ID+"-data"); err != nil {
		return nil, err
	}
	return map[string]string{"removed": args.ID}, nil
}

// ---- MCP tool manifest -----------------------------------------------------

var toolManifest = []map[string]interface{}{
	{
		"name":        "list_environments",
		"description": "List all live app environments",
		"inputSchema": map[string]interface{}{
			"type":       "object",
			"properties": map[string]interface{}{},
		},
	},
	{
		"name":        "spawn_environment",
		"description": "Spawn a new app and mongo container pair",
		"inputSchema": map[string]interface{}{
			"type":       "object",
			"properties": map[string]interface{}{},
		},
	},
	{
		"name":        "teardown_environment",
		"description": "Stop and remove an app environment by id",
		"inputSchema": map[string]interface{}{
			"type": "object",
			"properties": map[string]interface{}{
				"id": map[string]interface{}{
					"type":        "string",
					"description": "The environment ID to remove",
				},
			},
			"required": []string{"id"},
		},
	},
}

// ---- JSON-RPC dispatch -----------------------------------------------------

func handleRPC(w http.ResponseWriter, req RPCRequest) {
	// Notifications have no id — acknowledge with 202 and no body
	if req.ID == nil {
		w.WriteHeader(http.StatusAccepted)
		return
	}

	var id interface{}
	json.Unmarshal(*req.ID, &id)

	respond := func(result interface{}) {
		writeJSON(w, RPCResponse{JSONRPC: "2.0", ID: id, Result: result})
	}
	respondErr := func(code int, msg string) {
		writeJSON(w, RPCResponse{JSONRPC: "2.0", ID: id, Error: &RPCError{Code: code, Message: msg}})
	}

	switch req.Method {
	case "initialize":
		respond(map[string]interface{}{
			"protocolVersion": "2024-11-05",
			"serverInfo": map[string]string{
				"name":    "forge",
				"version": "1.0.0",
			},
			"capabilities": map[string]interface{}{
				"tools": map[string]interface{}{},
			},
		})

	case "tools/list":
		respond(map[string]interface{}{"tools": toolManifest})

	case "tools/call":
		var p struct {
			Name      string          `json:"name"`
			Arguments json.RawMessage `json:"arguments"`
		}
		if err := json.Unmarshal(req.Params, &p); err != nil {
			respondErr(errInvalid, "invalid params")
			return
		}

		var (
			result interface{}
			err    error
		)
		switch p.Name {
		case "list_environments":
			result, err = toolListEnvironments()
		case "spawn_environment":
			result, err = toolSpawnEnvironment()
		case "teardown_environment":
			result, err = toolTeardownEnvironment(p.Arguments)
		default:
			respondErr(errNotFound, "unknown tool: "+p.Name)
			return
		}

		if err != nil {
			respondErr(errInternal, err.Error())
			return
		}

		text, _ := json.Marshal(result)
		respond(map[string]interface{}{
			"content": []map[string]interface{}{
				{"type": "text", "text": string(text)},
			},
		})

	default:
		respondErr(errNotFound, "method not found: "+req.Method)
	}
}

// ---- HTTP handlers ---------------------------------------------------------

func mcpPOST(w http.ResponseWriter, r *http.Request) {
	var req RPCRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, RPCResponse{
			JSONRPC: "2.0",
			ID:      nil,
			Error:   &RPCError{Code: errParse, Message: "parse error"},
		})
		return
	}
	handleRPC(w, req)
}

// GET /mcp — SSE endpoint for server-initiated messages.
// Claude Code requires this to exist; we don't push server messages so we
// open the stream and hold it until the client disconnects.
func mcpGET(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("Connection", "keep-alive")
	w.WriteHeader(http.StatusOK)
	<-r.Context().Done()
}

func writeJSON(w http.ResponseWriter, v interface{}) {
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(v)
}

// ---- Main ------------------------------------------------------------------

func main() {
	maxEnvs, _ = strconv.Atoi(os.Getenv("MAX_ENVS"))
	if maxEnvs == 0 {
		maxEnvs = 5
	}
	network = os.Getenv("COMPOSE_NETWORK")
	appImage = os.Getenv("APP_IMAGE")
	secret = os.Getenv("CONTROL_API_SECRET")

	if network == "" || appImage == "" || secret == "" {
		log.Fatal("Missing required environment variables: COMPOSE_NETWORK, APP_IMAGE, CONTROL_API_SECRET")
	}

	r := chi.NewRouter()
	r.Use(chimiddleware.Logger)
	r.Use(chimiddleware.Recoverer)

	// MCP endpoint
	r.Post("/mcp", mcpPOST)
	r.Get("/mcp", mcpGET)

	// REST convenience routes (for direct curl)
	r.Get("/health", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, map[string]string{"status": "ok"})
	})
	r.Get("/environments", func(w http.ResponseWriter, r *http.Request) {
		result, err := toolListEnvironments()
		if err != nil {
			w.WriteHeader(http.StatusInternalServerError)
			writeJSON(w, map[string]string{"error": err.Error()})
			return
		}
		writeJSON(w, result)
	})
	r.Post("/environments/spawn", func(w http.ResponseWriter, r *http.Request) {
		result, err := toolSpawnEnvironment()
		if err != nil {
			status := http.StatusInternalServerError
			if strings.Contains(err.Error(), "cap reached") {
				status = http.StatusTooManyRequests
			}
			w.WriteHeader(status)
			writeJSON(w, map[string]string{"error": err.Error()})
			return
		}
		writeJSON(w, result)
	})
	r.Delete("/environments/{id}", func(w http.ResponseWriter, r *http.Request) {
		id := chi.URLParam(r, "id")
		result, err := toolTeardownEnvironment(json.RawMessage(`{"id":"` + id + `"}`))
		if err != nil {
			w.WriteHeader(http.StatusInternalServerError)
			writeJSON(w, map[string]string{"error": err.Error()})
			return
		}
		writeJSON(w, result)
	})

	log.Println("Forge MCP Server running on port 3000")
	log.Fatal(http.ListenAndServe(":3000", r))
}
