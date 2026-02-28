package main 
import "net/url"
type LoadBalancer interface { 
	GetNextValidPeer() *Backend 
	AddBackend(backend *Backend) 
	SetBackendStatus(uri *url.URL, alive bool) 
}
var _ LoadBalancer = (*ServerPool)(nil)