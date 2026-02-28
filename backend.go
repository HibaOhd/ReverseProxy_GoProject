package main
import (
	"encoding/json"
	"net/url"  
	"sync"
	"sync/atomic"
)
type Backend struct{
	URL *url.URL  `json:"url"`
	Alive bool    `json:"alive"`
	CurrentConns int64  `json:"current_connections"`
	mux sync.RWMutex
}
func (b *Backend) MarshalJSON() ([]byte, error) {
	type Alias Backend
	return json.Marshal(&struct {
		URL string `json:"url"`
		*Alias
	}{
		URL:   b.URL.String(),
		Alias: (*Alias)(b),
	})
}
func (b *Backend) SetAlive(alive bool){
	b.mux.Lock()
	defer b.mux.Unlock()
	b.Alive = alive
}
func (b *Backend) IsAlive() bool{
	b.mux.RLock()
	defer b.mux.RUnlock()
	return b.Alive
}
func (b *Backend) IncrementConnections(){
	atomic.AddInt64(&b.CurrentConns,1)
}
func (b *Backend) DecrementConnections(){
	atomic.AddInt64(&b.CurrentConns,-1)
}
func (b *Backend) GetConnections() int64{
	return atomic.LoadInt64(&b.CurrentConns)
}