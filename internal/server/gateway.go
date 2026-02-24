package server

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"

	"github.com/yourusername/auth-service/internal/config"
	"github.com/yourusername/auth-service/pb"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
)

type GatewayServer struct {
	mux        *http.ServeMux
	httpServer *http.Server
	cfg        *config.Config
	client     pb.AuthServiceClient
}

func NewGatewayServer(cfg *config.Config, grpcEndpoint string) (*GatewayServer, error) {
	conn, err := grpc.Dial(grpcEndpoint, grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		return nil, fmt.Errorf("failed to dial gRPC server: %w", err)
	}

	client := pb.NewAuthServiceClient(conn)

	mux := http.NewServeMux()
	gateway := &GatewayServer{
		mux:    mux,
		cfg:    cfg,
		client: client,
	}

	mux.HandleFunc("/v1/auth/register", gateway.handleRegister)
	mux.HandleFunc("/v1/auth/login", gateway.handleLogin)
	mux.HandleFunc("/v1/auth/refresh", gateway.handleRefresh)
	mux.HandleFunc("/v1/auth/validate", gateway.handleValidate)
	mux.HandleFunc("/v1/auth/logout", gateway.handleLogout)
	mux.HandleFunc("/health", gateway.handleHealth)

	return gateway, nil
}

func (g *GatewayServer) handleHealth(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	json.NewEncoder(w).Encode(map[string]string{"status": "healthy"})
}

func (g *GatewayServer) handleRegister(w http.ResponseWriter, r *http.Request) {
	body, err := io.ReadAll(r.Body)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	defer r.Body.Close()

	var req pb.RegisterRequest
	if err := json.Unmarshal(body, &req); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}

	resp, err := g.client.Register(context.Background(), &req)
	if err != nil {
		writeError(w, err)
		return
	}

	writeJSON(w, resp)
}

func (g *GatewayServer) handleLogin(w http.ResponseWriter, r *http.Request) {
	body, err := io.ReadAll(r.Body)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	defer r.Body.Close()

	var req pb.LoginRequest
	if err := json.Unmarshal(body, &req); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}

	resp, err := g.client.Login(context.Background(), &req)
	if err != nil {
		writeError(w, err)
		return
	}

	writeJSON(w, resp)
}

func (g *GatewayServer) handleRefresh(w http.ResponseWriter, r *http.Request) {
	body, err := io.ReadAll(r.Body)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	defer r.Body.Close()

	var req pb.RefreshRequest
	if err := json.Unmarshal(body, &req); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}

	resp, err := g.client.Refresh(context.Background(), &req)
	if err != nil {
		writeError(w, err)
		return
	}

	writeJSON(w, resp)
}

func (g *GatewayServer) handleValidate(w http.ResponseWriter, r *http.Request) {
	body, err := io.ReadAll(r.Body)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	defer r.Body.Close()

	var req pb.ValidateRequest
	if err := json.Unmarshal(body, &req); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}

	resp, err := g.client.Validate(context.Background(), &req)
	if err != nil {
		writeError(w, err)
		return
	}

	writeJSON(w, resp)
}

func (g *GatewayServer) handleLogout(w http.ResponseWriter, r *http.Request) {
	body, err := io.ReadAll(r.Body)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	defer r.Body.Close()

	var req pb.LogoutRequest
	if err := json.Unmarshal(body, &req); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}

	resp, err := g.client.Logout(context.Background(), &req)
	if err != nil {
		writeError(w, err)
		return
	}

	writeJSON(w, resp)
}

func writeJSON(w http.ResponseWriter, v interface{}) {
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(v)
}

func writeError(w http.ResponseWriter, err error) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusBadRequest)
	json.NewEncoder(w).Encode(map[string]string{"error": err.Error()})
}

func (g *GatewayServer) Start() error {
	g.httpServer = &http.Server{
		Addr:    fmt.Sprintf(":%s", g.cfg.ServerHTTPPort),
		Handler: g.mux,
	}

	fmt.Printf("HTTP gateway listening on port %s\n", g.cfg.ServerHTTPPort)
	return g.httpServer.ListenAndServe()
}

func (g *GatewayServer) Stop() error {
	if g.httpServer != nil {
		return g.httpServer.Shutdown(context.Background())
	}
	return nil
}
