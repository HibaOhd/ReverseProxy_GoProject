package main

import (
	"flag"
	"fmt"
	"log"
	"net/http"
	"os"
	"time"
)

func main() {
	port := flag.Int("port", 8082, "Port to run the backend server on")
	flag.Parse()
	hostname, _ := os.Hostname()
	http.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		response := fmt.Sprintf(
			"Backend Server Information\n"+
				"==========================\n"+
				"Hostname: %s\n"+
				"Port: %d\n"+
				"Path: %s\n"+
				"Method: %s\n"+
				"Time: %s\n"+
				"Remote Address: %s\n",
			hostname,
			*port,
			r.URL.Path,
			r.Method,
			time.Now().Format("2006-01-02 15:04:05"),
			r.RemoteAddr,
		)
		log.Printf("Received request: %s %s from %s", r.Method, r.URL.Path, r.RemoteAddr)
		fmt.Fprint(w, response)
	})
	http.HandleFunc("/slow", func(w http.ResponseWriter, r *http.Request) {
		log.Printf("Slow request received from %s", r.RemoteAddr)
		time.Sleep(3 * time.Second)
		fmt.Fprintf(w, "Slow response from backend on port %d\n", *port)
	})
	http.HandleFunc("/health", func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		fmt.Fprintf(w, "OK")
	})
	http.HandleFunc("/api/data", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		response := fmt.Sprintf(`{"backend":"localhost:%d","timestamp":"%s","status":"success"}`,
			*port,
			time.Now().Format(time.RFC3339))
		fmt.Fprint(w, response)
	})
	addr := fmt.Sprintf(":%d", *port)
	log.Printf("Backend server starting on %s", addr)
	log.Printf("Endpoints available:")
	log.Printf("  GET /         - Server information")
	log.Printf("  GET /health   - Health check")
	log.Printf("  GET /slow     - Slow response (3s delay)")
	log.Printf("  GET /api/data - JSON API endpoint")
	if err := http.ListenAndServe(addr, nil); err != nil {
		log.Fatal(err)
	}
}