package main

import (
	"log"
	"net/http"
	"net/http/httputil"
	"time"
)

type ProxyHandler struct {
	ServerPool *ServerPool
	Strategy   string 
}
func NewProxyHandler(pool *ServerPool, strategy string) *ProxyHandler {
	return &ProxyHandler{
		ServerPool: pool,
		Strategy:   strategy,
	}
}
func (ph *ProxyHandler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	var backend *Backend
	switch ph.Strategy {
	case "least-conn":
		backend = ph.ServerPool.GetNextLeastConnections()
	default:
		backend = ph.ServerPool.GetNextValidPeer()
	}
	if backend == nil {
		log.Println("No healthy backends available")
		http.Error(w, "Service Unavailable", http.StatusServiceUnavailable)
		return
	}
	backend.IncrementConnections()
	defer backend.DecrementConnections()
	proxy := httputil.NewSingleHostReverseProxy(backend.URL)
	proxy.Transport = &http.Transport{
		ResponseHeaderTimeout: 10 * time.Second, 
		IdleConnTimeout:       30 * time.Second, 
	}
	proxy.ErrorHandler = func(w http.ResponseWriter, r *http.Request, err error) {
		log.Printf("Error proxying to %s: %v", backend.URL, err)
		backend.SetAlive(false)
		ph.retryWithAnotherBackend(w, r)
	}
	r.URL.Host = backend.URL.Host
	r.URL.Scheme = backend.URL.Scheme
	r.Header.Set("X-Forwarded-Host", r.Header.Get("Host"))
	r.Host = backend.URL.Host
	log.Printf("Forwarding request to %s", backend.URL)
	proxy.ServeHTTP(w, r)
}
func (ph *ProxyHandler) retryWithAnotherBackend(w http.ResponseWriter, r *http.Request) {
	var backend *Backend
	switch ph.Strategy {
	case "least-conn":
		backend = ph.ServerPool.GetNextLeastConnections()
	default:
		backend = ph.ServerPool.GetNextValidPeer()
	}
	if backend == nil {
		log.Println("No healthy backends available for retry")
		http.Error(w, "Service Unavailable", http.StatusServiceUnavailable)
		return
	}
	backend.IncrementConnections()
	defer backend.DecrementConnections()
	proxy := httputil.NewSingleHostReverseProxy(backend.URL)
	proxy.Transport = &http.Transport{
		ResponseHeaderTimeout: 10 * time.Second,
		IdleConnTimeout:       30 * time.Second,
	}
	proxy.ErrorHandler = func(w http.ResponseWriter, r *http.Request, err error) {
		log.Printf("Error on retry to %s: %v", backend.URL, err)
		backend.SetAlive(false)
		http.Error(w, "Bad Gateway", http.StatusBadGateway)
	}
	r.URL.Host = backend.URL.Host
	r.URL.Scheme = backend.URL.Scheme
	r.Host = backend.URL.Host
	log.Printf("Retrying request with %s", backend.URL)
	proxy.ServeHTTP(w, r)
}