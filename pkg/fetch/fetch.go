package fetch

import (
	"crypto/tls"
	"net/http"
	"net/url"
	"sync/atomic"
	"time"
)

var (
	skip      atomic.Bool
	route     atomic.Pointer[Route]
	readdress atomic.Pointer[Readdress]
)

// Readdress returns where a link should be fetched from instead, or nil to leave it.
type Readdress func(link *url.URL) *url.URL

func Readdressing(r Readdress) {
	if r == nil {
		readdress.Store(nil)
		return
	}
	readdress.Store(&r)
}

type Route func(r *http.Request) http.RoundTripper

func Through(r Route) {
	if r == nil {
		route.Store(nil)
		return
	}
	route.Store(&r)
}

func Verify(on bool) { skip.Store(!on) }

func Skipping() bool { return skip.Load() }

func Client(timeout time.Duration) *http.Client {
	return &http.Client{Timeout: timeout, Transport: shared}
}

// Exact makes a client that fetches from the address it is given, whatever Readdressing says.
func Exact(timeout time.Duration) *http.Client {
	return &http.Client{Timeout: timeout, Transport: exact}
}

var (
	exact = &policy{
		strict: http.DefaultTransport,
		lax:    lax(),
	}
	shared http.RoundTripper = &readdressed{to: exact}
)

type readdressed struct{ to http.RoundTripper }

func (t *readdressed) RoundTrip(r *http.Request) (*http.Response, error) {
	if f := readdress.Load(); f != nil {
		if link := (*f)(r.URL); link != nil {
			r = r.Clone(r.Context())
			r.URL, r.Host = link, link.Host
		}
	}
	return t.to.RoundTrip(r)
}

type policy struct {
	strict, lax http.RoundTripper
}

func (p *policy) RoundTrip(r *http.Request) (*http.Response, error) {
	if to := route.Load(); to != nil {
		if t := (*to)(r); t != nil {
			return t.RoundTrip(r)
		}
	}
	if skip.Load() {
		return p.lax.RoundTrip(r)
	}
	return p.strict.RoundTrip(r)
}

func lax() http.RoundTripper {
	t, ok := http.DefaultTransport.(*http.Transport)
	if !ok {
		return http.DefaultTransport
	}

	c := t.Clone()
	c.TLSClientConfig = &tls.Config{InsecureSkipVerify: true} //nolint:gosec // the point of it
	return c
}
