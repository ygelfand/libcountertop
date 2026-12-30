package fetch

import (
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"
)

func TestAMovedLinkIsFetchedFromItsNewAddress(t *testing.T) {
	t.Cleanup(func() { Readdressing(nil) })
	serve := func(name string) *httptest.Server {
		s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			_, _ = io.WriteString(w, name+" "+r.Host+r.URL.Path)
		}))
		t.Cleanup(s.Close)
		return s
	}
	was, now := serve("was"), serve("now")
	from, _ := url.Parse(was.URL)
	to, _ := url.Parse(now.URL)
	Readdressing(func(link *url.URL) *url.URL {
		if link.Host != from.Host {
			return nil
		}
		moved := *link
		moved.Host = to.Host
		return &moved
	})
	for _, c := range []struct {
		client *http.Client
		want   string
	}{
		{Client(0), "now " + to.Host + "/a"},
		{Exact(0), "was " + from.Host + "/a"},
	} {
		resp, err := c.client.Get(was.URL + "/a")
		if err != nil {
			t.Fatal(err)
		}
		b, _ := io.ReadAll(resp.Body)
		_ = resp.Body.Close()
		if string(b) != c.want {
			t.Errorf("got %q, want %q", b, c.want)
		}
	}
}
