package main

import (
	"context"
	"log"
	"net"
	"net/http"
	"time"
)
func HealthCheck(ctx context.Context, pool *ServerPool, interval time.Duration) {
	ticker := time.NewTicker(interval)
	defer ticker.Stop() 
	log.Printf("Health checker started (interval: %v)", interval)
	checkAllBackends(pool)
	for {
		select {
		case <-ticker.C:
			checkAllBackends(pool)
		case <-ctx.Done():
			log.Println("Health checker stopped")
			return
		}
	}
}
func checkAllBackends(pool *ServerPool) {
	backends := pool.GetBackends()
	for _, backend := range backends {
		alive := isBackendAlive(backend)
		wasAlive := backend.IsAlive()
		if alive != wasAlive {
			pool.MarkBackendStatus(backend.URL, alive)
		}
	}
}
func isBackendAlive(backend *Backend) bool {
	timeout := 5 * time.Second
	client := &http.Client{
		Timeout: timeout,
	}
	resp, err := client.Get(backend.URL.String())
	if err != nil {
		return isBackendReachableViaTCP(backend, timeout)
	}
	defer resp.Body.Close()
	return resp.StatusCode < 400
}
func isBackendReachableViaTCP(backend *Backend, timeout time.Duration) bool {
	host := backend.URL.Host
	if backend.URL.Port() == "" {
		if backend.URL.Scheme == "https" {
			host = host + ":443"
		} else {
			host = host + ":80"
		}
	}
	conn, err := net.DialTimeout("tcp", host, timeout)
	if err != nil {
		return false
	}
	defer conn.Close()
	return true
}