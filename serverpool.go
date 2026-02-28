package main

import ("sync" 
		"log"
		"net/url"
		"sync/atomic")

type ServerPool struct {
	Backends []*Backend `json:"backends"`
	Current  uint64     `json:"current"`
	mux      sync.RWMutex
}
func (sp *ServerPool) AddBackend(backend *Backend) {
	sp.mux.Lock()
	defer sp.mux.Unlock()
	sp.Backends = append(sp.Backends, backend)
	log.Printf("Added backend: %s",backend.URL)
}
func (sp *ServerPool) RemoveBackend(backendURL string) bool{
	sp.mux.Lock()
	defer sp.mux.Unlock()
	for i, backend := range sp.Backends {
		if backend.URL.String() == backendURL {
			sp.Backends[i] = sp.Backends[len(sp.Backends)-1]
			sp.Backends = sp.Backends[:len(sp.Backends)-1]
			log.Printf("Removed backend: %s", backendURL)
			return true
		}
	}
	return false
}
func (sp *ServerPool) GetNextValidPeer() *Backend {
	sp.mux.RLock()
	backendCount := len(sp.Backends)
	sp.mux.RUnlock()
	if backendCount == 0 {
		return nil
	}
	for i := 0; i < backendCount; i++ {
		nextIndex := atomic.AddUint64(&sp.Current, 1) % uint64(backendCount)
		sp.mux.RLock()
		backend := sp.Backends[nextIndex]
		sp.mux.RUnlock()
		if backend.IsAlive() {
			return backend
		}
	}
	return nil
}
func (sp *ServerPool) GetNextLeastConnections() *Backend {
	sp.mux.RLock()
	defer sp.mux.RUnlock()
	if len(sp.Backends) == 0 {
		return nil
	}
	var leastLoadedBackend *Backend
	minConnections := int64(^uint64(0) >> 1) 
	for _, backend := range sp.Backends {
		if !backend.IsAlive() {
			continue
		}
		connections := backend.GetConnections()
		if connections < minConnections {
			minConnections = connections
			leastLoadedBackend = backend
		}
	}
	return leastLoadedBackend
}
func (sp *ServerPool) SetBackendStatus(uri *url.URL, alive bool) {
	sp.mux.RLock()
	defer sp.mux.RUnlock()
	for _, backend := range sp.Backends {
		if backend.URL.String() == uri.String() {
			backend.SetAlive(alive)
			if alive {
				log.Printf("Backend %s is now UP", uri)
			} else {
				log.Printf("Backend %s is now DOWN", uri)
			}
			break
		}
	}
}

func (sp *ServerPool) MarkBackendStatus(backendURL *url.URL, alive bool) {
	sp.SetBackendStatus(backendURL, alive)
}
func (sp *ServerPool) GetBackends() []*Backend {
	sp.mux.RLock()
	defer sp.mux.RUnlock()
	backends := make([]*Backend, len(sp.Backends))
	copy(backends, sp.Backends)
	return backends
}
