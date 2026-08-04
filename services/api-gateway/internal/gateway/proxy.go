// Package gateway contains the routing and reverse-proxy logic.
package gateway

import (
	"net/http"
	"net/http/httputil"
	"net/url"
)

// ServiceProxy proxies requests to a backend service.
type ServiceProxy struct {
	target *url.URL
	proxy  *httputil.ReverseProxy
}

func NewServiceProxy(rawURL string) (*ServiceProxy, error) {
	u, err := url.Parse(rawURL)
	if err != nil {
		return nil, err
	}
	rp := httputil.NewSingleHostReverseProxy(u)
	rp.Director = func(req *http.Request) {
		req.URL.Scheme = u.Scheme
		req.URL.Host = u.Host
		req.Host = u.Host
		// Preserve the original X-Forwarded-For.
		if req.Header.Get("X-Forwarded-For") == "" {
			req.Header.Set("X-Forwarded-For", req.RemoteAddr)
		}
	}
	return &ServiceProxy{target: u, proxy: rp}, nil
}

func (s *ServiceProxy) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	s.proxy.ServeHTTP(w, r)
}
