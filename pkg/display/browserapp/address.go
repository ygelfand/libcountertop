package browserapp

import (
	"net"
	"net/url"
	"strings"

	"github.com/ygelfand/libcountertop/pkg/settings/schema"
)

var searches = map[schema.BrowserSearch]string{
	schema.SearchDuckDuckGo: "https://duckduckgo.com/?q=",
	schema.SearchGoogle:     "https://www.google.com/search?q=",
	schema.SearchBing:       "https://www.bing.com/search?q=",
}

// Resolve turns what was typed into the address to open: the page it names, or a search for it.
func Resolve(typed string, search schema.BrowserSearch) string {
	typed = strings.TrimSpace(typed)
	if typed == "" {
		return ""
	}
	if address := page(typed); address != "" {
		return address
	}
	base, ok := searches[search]
	if !ok {
		base = searches[schema.SearchDuckDuckGo]
	}
	return base + url.QueryEscape(typed)
}

func page(typed string) string {
	if strings.ContainsAny(typed, " \t\n") {
		return ""
	}
	if scheme, _, ok := strings.Cut(typed, "://"); ok {
		u, err := url.Parse(typed)
		scheme = strings.ToLower(scheme)
		if err != nil || u.Host == "" || scheme != "http" && scheme != "https" {
			return ""
		}
		return u.String()
	}
	u, err := url.Parse("http://" + typed)
	if err != nil || u.User != nil || !named(u) {
		return ""
	}
	if !local(u.Hostname()) {
		u.Scheme = "https"
	}
	return u.String()
}

func named(u *url.URL) bool {
	host := u.Hostname()
	if host == "" {
		return false
	}
	if local(host) && strings.Contains(host, ".") || net.ParseIP(host) != nil ||
		host == "localhost" || u.Port() != "" {
		return true
	}
	dot := strings.LastIndexByte(host, '.')
	if dot < 1 || len(host)-dot < 3 || strings.Contains(host, "..") {
		return false
	}
	return !strings.ContainsAny(host[dot+1:], "0123456789")
}

func local(host string) bool {
	if net.ParseIP(host) != nil || !strings.Contains(host, ".") {
		return true
	}
	for _, end := range []string{".local", ".lan", ".home", ".internal", ".home.arpa"} {
		if strings.HasSuffix(strings.ToLower(host), end) {
			return true
		}
	}
	return false
}

// home is an address's scheme and host.
func home(address string) string {
	u, err := url.Parse(address)
	if err != nil {
		return address
	}
	return u.Scheme + "://" + u.Host
}

// site is an address's host as shown to a person.
func site(address string) string {
	u, err := url.Parse(address)
	if err != nil || u.Host == "" {
		return address
	}
	return strings.TrimPrefix(u.Host, "www.")
}
