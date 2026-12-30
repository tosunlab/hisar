// Package breach asks Have I Been Pwned's Pwned Passwords range API how often a password appears in known data
// breaches, with k-anonymity: only the first five hex characters of the password's SHA-1 leave the device, the response
// is padded so its size tells nothing, and the suffixes are compared on the device.
package breach

import (
	"bufio"
	"context"
	"crypto/sha1"
	"crypto/tls"
	"crypto/x509"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/tryhisar/hisar/core/publicnet"
)

const (
	// DefaultBaseURL is the Pwned Passwords range API; a prefix is appended to it.
	DefaultBaseURL = "https://api.pwnedpasswords.com/range/"
	// PrefixLength is how many hex characters of the SHA-1 are sent.
	PrefixLength = 5
	// maxResponseSize bounds a range response; a padded one has about 800 to 1,000 lines of 40 bytes.
	maxResponseSize = 1 << 20
	requestTimeout  = 10 * time.Second
	// maxConcurrentRequests is how many prefixes are asked at once.
	maxConcurrentRequests = 4
	// userAgent names the app only: nothing about the user or the device.
	userAgent = "Hisar"
)

// ErrInvalidHash is returned for a hash that is not 40 hex characters.
var ErrInvalidHash = errors.New("breach: not a SHA-1 hash")

// Client asks the range API. It connects only to public internet addresses, never through a proxy, and follows no
// redirects.
type Client struct {
	baseURL string
	client  *http.Client
}

// NewClient returns a client of the Pwned Passwords API that trusts roots, or the system's roots when nil.
func NewClient(roots *x509.CertPool) *Client {
	dialer := &net.Dialer{Timeout: requestTimeout, Control: publicnet.RefuseNonPublic}
	transport := &http.Transport{
		// No proxy: the address check must see the API's own address.
		Proxy:                 nil,
		DialContext:           dialer.DialContext,
		TLSClientConfig:       &tls.Config{RootCAs: roots},
		TLSHandshakeTimeout:   requestTimeout,
		ResponseHeaderTimeout: requestTimeout,
		MaxIdleConns:          maxConcurrentRequests,
		IdleConnTimeout:       30 * time.Second,
		ForceAttemptHTTP2:     true,
	}
	return NewClientWithTransport(DefaultBaseURL, transport)
}

// NewClientWithTransport asks baseURL through transport; tests point it at a fake server.
func NewClientWithTransport(baseURL string, transport http.RoundTripper) *Client {
	return &Client{baseURL: baseURL, client: &http.Client{
		Transport: transport,
		Timeout:   requestTimeout,
		CheckRedirect: func(*http.Request, []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}}
}

// Hash returns the upper-case hex SHA-1 of password, the form the range API uses.
func Hash(password string) string {
	sum := sha1.Sum([]byte(password))
	return strings.ToUpper(hex.EncodeToString(sum[:]))
}

// CountAll returns how often each SHA-1 hash (as Hash returns it) appears in known breaches; a hash that appears in
// none is left out. Each prefix is asked once. Any failed request fails the whole check, so a partial answer never
// reads as "no breaches".
func (c *Client) CountAll(ctx context.Context, hashes []string) (map[string]int, error) {
	hashesByPrefix := map[string][]string{}
	for _, hash := range hashes {
		hash = strings.ToUpper(hash)
		if len(hash) != sha1.Size*2 || strings.Trim(hash, "0123456789ABCDEF") != "" {
			return nil, ErrInvalidHash
		}
		prefix := hash[:PrefixLength]
		hashesByPrefix[prefix] = append(hashesByPrefix[prefix], hash)
	}
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	var (
		mutex    sync.Mutex
		counts   = map[string]int{}
		firstErr error
		wait     sync.WaitGroup
		slots    = make(chan struct{}, maxConcurrentRequests)
	)
	for prefix, prefixHashes := range hashesByPrefix {
		wait.Add(1)
		go func() {
			defer wait.Done()
			select {
			case slots <- struct{}{}:
				defer func() { <-slots }()
			case <-ctx.Done():
				return
			}
			countsBySuffix, err := c.countPrefix(ctx, prefix)
			mutex.Lock()
			defer mutex.Unlock()
			if err != nil {
				if firstErr == nil {
					firstErr = err
					cancel()
				}
				return
			}
			for _, hash := range prefixHashes {
				if count := countsBySuffix[hash[PrefixLength:]]; count > 0 {
					counts[hash] = count
				}
			}
		}()
	}
	wait.Wait()
	if firstErr == nil && ctx.Err() != nil {
		firstErr = ctx.Err()
	}
	if firstErr != nil {
		return nil, firstErr
	}
	return counts, nil
}

// countPrefix asks for one prefix and returns the count of each suffix; padding lines, whose count is 0, are left out.
func (c *Client) countPrefix(ctx context.Context, prefix string) (map[string]int, error) {
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, c.baseURL+prefix, nil)
	if err != nil {
		return nil, err
	}
	request.Header.Set("User-Agent", userAgent)
	request.Header.Set("Add-Padding", "true")
	response, err := c.client.Do(request)
	if err != nil {
		return nil, fmt.Errorf("breach: %w", err)
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("breach: the breach check answered with status %d", response.StatusCode)
	}
	countsBySuffix := map[string]int{}
	scanner := bufio.NewScanner(io.LimitReader(response.Body, maxResponseSize))
	for scanner.Scan() {
		suffix, countText, isPair := strings.Cut(strings.TrimSpace(scanner.Text()), ":")
		if !isPair {
			continue
		}
		count, err := strconv.Atoi(countText)
		if err != nil || count <= 0 {
			continue
		}
		countsBySuffix[strings.ToUpper(suffix)] = count
	}
	if err := scanner.Err(); err != nil {
		return nil, fmt.Errorf("breach: %w", err)
	}
	return countsBySuffix, nil
}
