package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"log"
	"net/http"
	"net/url"
	"os"
	"os/signal"
	"syscall"
	"time"
)
type Config struct {
	Port                int      `json:"port"`
	AdminPort           int      `json:"admin_port"`
	Strategy            string   `json:"strategy"`
	HealthCheckInterval int      `json:"health_check_interval"`
	Backends            []string `json:"backends"`
}
type ProxyConfig struct {
	Port            int           `json:"port"`
	Strategy        string        `json:"strategy"`           
	HealthCheckFreq time.Duration `json:"health_check_frequency"`
}
var (
	serverPool *ServerPool
	config     *Config
)
func main() {
	configPath := flag.String("config", "config.json", "Path to configuration file")
	flag.Parse()
	var err error
	config, err = loadConfig(*configPath)
	if err != nil {
		log.Fatalf("Failed to load config: %v", err)
	}
	serverPool = &ServerPool{
		Backends: make([]*Backend, 0),
	}
	for _, backendURL := range config.Backends {
		u, err := url.Parse(backendURL)
		if err != nil {
			log.Printf("Invalid backend URL %s: %v", backendURL, err)
			continue
		}
		backend := &Backend{
			URL:   u,
			Alive: true, 
		}
		serverPool.AddBackend(backend)
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go HealthCheck(ctx, serverPool, time.Duration(config.HealthCheckInterval)*time.Second)
	adminServer := startAdminServer(config.AdminPort)
	proxyServer := startProxyServer(config.Port, config.Strategy)
	quit := make(chan os.Signal, 1)
	signal.Notify(quit, syscall.SIGINT, syscall.SIGTERM)
	<-quit
	log.Println("Shutting down servers...")
	shutdownCtx, shutdownCancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer shutdownCancel()
	if err := adminServer.Shutdown(shutdownCtx); err != nil {
		log.Printf("Admin server shutdown error: %v", err)
	}
	if err := proxyServer.Shutdown(shutdownCtx); err != nil {
		log.Printf("Proxy server shutdown error: %v", err)
	}

	cancel()
	log.Println("Servers stopped gracefully")
}

func loadConfig(path string) (*Config, error) {
	file, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer file.Close()
	var cfg Config
	decoder := json.NewDecoder(file)
	if err := decoder.Decode(&cfg); err != nil {
		return nil, err
	}
	return &cfg, nil
}

func startProxyServer(port int, strategy string) *http.Server {
	handler := NewProxyHandler(serverPool, strategy)
	server := &http.Server{
		Addr:         fmt.Sprintf(":%d", port),
		Handler:      handler,
		ReadTimeout:  15 * time.Second,
		WriteTimeout: 15 * time.Second,
		IdleTimeout:  60 * time.Second,
	}
	go func() {
		log.Printf("Proxy server starting on port %d (strategy: %s)", port, strategy)
		if err := server.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			log.Fatalf("Proxy server error: %v", err)
		}
	}()
	return server
}

func startAdminServer(port int) *http.Server {
	mux := http.NewServeMux()
	mux.HandleFunc("/status", handleStatus)
	mux.HandleFunc("/backends", handleBackends)
	server := &http.Server{
		Addr:    fmt.Sprintf(":%d", port),
		Handler: mux,
	}
	go func() {
		log.Printf("Admin API starting on port %d", port)
		if err := server.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			log.Fatalf("Admin server error: %v", err)
		}
	}()
	return server
}
func handleStatus(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}
	backends := serverPool.GetBackends()
	activeCount := 0
	for _, backend := range backends {
		if backend.IsAlive() {
			activeCount++
		}
	}
	response := map[string]interface{}{
		"total_backends":  len(backends),
		"active_backends": activeCount,
		"backends":        backends,
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(response)
}
func handleBackends(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodPost:
		addBackend(w, r)
	case http.MethodDelete:
		removeBackend(w, r)
	default:
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
	}
}
func addBackend(w http.ResponseWriter, r *http.Request) {
	var req struct {
		URL string `json:"url"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "Invalid request body", http.StatusBadRequest)
		return
	}
	u, err := url.Parse(req.URL)
	if err != nil {
		http.Error(w, "Invalid URL", http.StatusBadRequest)
		return
	}
	backend := &Backend{
		URL:   u,
		Alive: true, 
	}
	serverPool.AddBackend(backend)
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusCreated)
	json.NewEncoder(w).Encode(map[string]string{
		"message": "Backend added successfully",
		"url":     req.URL,
	})
}
func removeBackend(w http.ResponseWriter, r *http.Request) {
	var req struct {
		URL string `json:"url"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "Invalid request body", http.StatusBadRequest)
		return
	}
	if serverPool.RemoveBackend(req.URL) {
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]string{
			"message": "Backend removed successfully",
			"url":     req.URL,
		})
	} else {
		http.Error(w, "Backend not found", http.StatusNotFound)
	}
}