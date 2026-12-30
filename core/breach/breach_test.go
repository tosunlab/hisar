package breach

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"github.com/tryhisar/hisar/core/publicnet"
)

// fakeRangeAPI answers like the range API: the suffixes of known hashes with their counts, and padding lines with 0.
type fakeRangeAPI struct {
	mutex    sync.Mutex
	requests []*http.Request
	counts   map[string]int
	status   int
}

func (api *fakeRangeAPI) ServeHTTP(writer http.ResponseWriter, request *http.Request) {
	api.mutex.Lock()
	api.requests = append(api.requests, request.Clone(context.Background()))
	api.mutex.Unlock()
	if api.status != 0 {
		writer.WriteHeader(api.status)
		return
	}
	prefix := strings.TrimPrefix(request.URL.Path, "/range/")
	for hash, count := range api.counts {
		if strings.HasPrefix(hash, prefix) {
			fmt.Fprintf(writer, "%s:%d\r\n", hash[len(prefix):], count)
		}
	}
	fmt.Fprintf(writer, "%s:0\r\n", strings.Repeat("0", 35))
}

func newTestClient(t *testing.T, api *fakeRangeAPI) *Client {
	server := httptest.NewServer(api)
	t.Cleanup(server.Close)
	return NewClientWithTransport(server.URL+"/range/", server.Client().Transport)
}

func TestHash(t *testing.T) {
	if hash := Hash("password"); hash != "5BAA61E4C9B93F3F0682250B6CF8331B7EE68FD8" {
		t.Fatalf("Hash(password) = %s", hash)
	}
}

func TestCountAllSendsOnlyPrefixes(t *testing.T) {
	breached, safe := Hash("password"), Hash("correct horse battery staple elephant")
	api := &fakeRangeAPI{counts: map[string]int{breached: 9659365}}
	counts, err := newTestClient(t, api).CountAll(context.Background(), []string{breached, safe, breached})
	if err != nil {
		t.Fatal(err)
	}
	if len(counts) != 1 || counts[breached] != 9659365 {
		t.Fatalf("counts = %v", counts)
	}
	if len(api.requests) != 2 {
		t.Fatalf("%d requests, want one per prefix", len(api.requests))
	}
	for _, request := range api.requests {
		prefix := strings.TrimPrefix(request.URL.Path, "/range/")
		if len(prefix) != PrefixLength || request.URL.RawQuery != "" {
			t.Errorf("request %s sends more than a %d-character prefix", request.URL, PrefixLength)
		}
		if request.Header.Get("Add-Padding") != "true" {
			t.Error("the request does not ask for padding")
		}
		if request.Header.Get("User-Agent") != "Hisar" {
			t.Errorf("User-Agent = %q", request.Header.Get("User-Agent"))
		}
	}
}

func TestCountAllIgnoresPadding(t *testing.T) {
	hash := strings.Repeat("0", 5) + strings.Repeat("0", 35)
	counts, err := newTestClient(t, &fakeRangeAPI{}).CountAll(context.Background(), []string{hash})
	if err != nil || len(counts) != 0 {
		t.Fatalf("a padding line counted: %v, %v", counts, err)
	}
}

func TestCountAllFailsOnAnError(t *testing.T) {
	_, err := newTestClient(t, &fakeRangeAPI{status: http.StatusTooManyRequests}).CountAll(context.Background(), []string{Hash("a"), Hash("b")})
	if err == nil {
		t.Fatal("a failed request counted as no breaches")
	}
}

func TestCountAllRefusesInvalidHashes(t *testing.T) {
	for _, hash := range []string{"password", Hash("a")[:39], strings.Repeat("G", 40)} {
		if _, err := newTestClient(t, &fakeRangeAPI{}).CountAll(context.Background(), []string{hash}); !errors.Is(err, ErrInvalidHash) {
			t.Errorf("CountAll(%q): %v", hash, err)
		}
	}
}

func TestNewClientRefusesLocalAddresses(t *testing.T) {
	api := &fakeRangeAPI{}
	server := httptest.NewTLSServer(api)
	defer server.Close()
	client := NewClient(nil)
	client.baseURL = server.URL + "/range/"
	if _, err := client.CountAll(context.Background(), []string{Hash("a")}); !errors.Is(err, publicnet.ErrNotPublic) {
		t.Fatalf("a loopback address was not refused: %v", err)
	}
	if len(api.requests) != 0 {
		t.Fatal("the request reached a loopback server")
	}
}

func TestClientFollowsNoRedirect(t *testing.T) {
	api := http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		http.Redirect(writer, request, "http://127.0.0.1:1/range/00000", http.StatusFound)
	})
	server := httptest.NewServer(api)
	defer server.Close()
	client := NewClientWithTransport(server.URL+"/range/", server.Client().Transport)
	if _, err := client.CountAll(context.Background(), []string{Hash("a")}); err == nil || !strings.Contains(err.Error(), "302") {
		t.Fatalf("a redirect was followed or not reported: %v", err)
	}
}
