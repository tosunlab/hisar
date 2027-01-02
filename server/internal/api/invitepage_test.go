package api

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"html"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	"golang.org/x/time/rate"

	"github.com/tryhisar/hisar/core/apiclient"
	"github.com/tryhisar/hisar/core/apitypes"
	"github.com/tryhisar/hisar/core/project"
	"github.com/tryhisar/hisar/core/session"
	"github.com/tryhisar/hisar/server/internal/ratelimit"
	"github.com/tryhisar/hisar/server/internal/service"
)

func fetchInvitePage(t *testing.T, baseURL, token string) (*http.Response, string) {
	t.Helper()
	response, err := http.Get(baseURL + "/invite/" + token)
	if err != nil {
		t.Fatal(err)
	}
	defer response.Body.Close()
	body, _ := io.ReadAll(response.Body)
	return response, string(body)
}

func checkInvitePageHeader(t *testing.T, response *http.Response, body string) {
	t.Helper()
	if !strings.HasPrefix(response.Header.Get("Content-Type"), "text/html") {
		t.Errorf("content type %q", response.Header.Get("Content-Type"))
	}
	for header, want := range map[string]string{
		"Referrer-Policy": "no-referrer", "Cache-Control": "no-store", "X-Robots-Tag": "noindex, nofollow", "X-Frame-Options": "DENY",
		"X-Content-Type-Options": "nosniff", "Cross-Origin-Opener-Policy": "same-origin",
	} {
		if got := response.Header.Get(header); got != want {
			t.Errorf("%s = %q, want %q", header, got, want)
		}
	}
	script := regexp.MustCompile(`(?s)<script>(.*)</script>`).FindStringSubmatch(body)
	style := regexp.MustCompile(`(?s)<style>(.*)</style>`).FindStringSubmatch(body)
	if script == nil || style == nil {
		t.Fatal("the page has no inline script or style")
	}
	hashOf := func(content string) string {
		hash := sha256.Sum256([]byte(content))
		return "'sha256-" + base64.StdEncoding.EncodeToString(hash[:]) + "'"
	}
	wantPolicy := "default-src 'none'; script-src " + hashOf(script[1]) + "; style-src " + hashOf(style[1]) +
		"; img-src data:; base-uri 'none'; form-action 'none'; frame-ancestors 'none'"
	if policy := response.Header.Get("Content-Security-Policy"); policy != wantPolicy {
		t.Errorf("content security policy = %q, want %q", policy, wantPolicy)
	}
	if strings.Count(body, "<script") != 1 || strings.Count(body, "<style") != 1 {
		t.Error("the page has more than one script or style")
	}
	for _, forbidden := range []string{"<script src", " style=", " onclick=", " onload=", "unsafe-inline", "@@style@@", "@@script@@", "{{", "innerHTML"} {
		if strings.Contains(body, forbidden) {
			t.Errorf("the page contains %q", forbidden)
		}
	}
}

func TestInvitePage(t *testing.T) {
	baseURL, server, _ := setupServer(t)
	ctx := context.Background()

	operatorInvite := requireValue[*apitypes.InviteResponse](t)(server.CreateInvite(ctx, "ada@example.com", apitypes.RoleAdmin, nil))
	response, body := fetchInvitePage(t, baseURL, operatorInvite.Token)
	if response.StatusCode != http.StatusOK {
		t.Fatalf("valid operator invite: %d", response.StatusCode)
	}
	checkInvitePageHeader(t, response, body)
	for _, expected := range []string{
		"<title>You're invited · Hisar</title>",
		"You're invited to Hisar</h1>",
		`data-testid="invitee-email">ada@example.com</strong>`,
		`data-testid="invite-code">` + operatorInvite.Token + `</code>`,
		`data-testid="signup-command">hisar signup ` + baseURL + `/invite/` + operatorInvite.Token + `</code>`,
		`href="hisar://invite/` + operatorInvite.Token + `?email=ada%40example.com&amp;server=` + url.QueryEscape(baseURL) + `"`,
		`href="https://tryhisar.com/download" rel="noopener noreferrer" data-testid="download">Download for Mac</a>`,
		`href="https://tryhisar.com/download#linux" rel="noopener noreferrer" data-testid="download-linux">Download for Linux</a>`,
		"On Linux, the Hisar package installs it.",
		`data-copy="invite-code" aria-label="Copy invite code" hidden>Copy</button>`,
		"Install command-line tool",
		service.FormatExpiry(time.Now().Add(server.service.InviteTTL)),
	} {
		if !strings.Contains(body, expected) {
			t.Errorf("valid page lacks %q", expected)
		}
	}
	if strings.Contains(body, `data-testid="inviter"`) {
		t.Error("an operator invite named an inviter")
	}

	adaPassword := []byte("ada master password")
	ada, _, err := session.SignUp(ctx, apiclient.New(baseURL), operatorInvite.Token, "ada@example.com", `Ada <b>"Lovelace"</b>`, adaPassword, testDevice)
	if err != nil {
		t.Fatal(err)
	}
	userInvite := requireValue[*apitypes.InviteResponse](t)(server.CreateInvite(ctx, "grace@example.com", apitypes.RoleMember, &ada.AccountID))
	response, body = fetchInvitePage(t, baseURL, userInvite.Token)
	if response.StatusCode != http.StatusOK {
		t.Fatalf("valid invite from a user: %d", response.StatusCode)
	}
	checkInvitePageHeader(t, response, body)
	for _, expected := range []string{
		"Ada &lt;b&gt;&#34;Lovelace&#34;&lt;/b&gt; invited you to Hisar</h1>",
		`data-testid="inviter">Ada &lt;b&gt;&#34;Lovelace&#34;&lt;/b&gt; (ada@example.com)</span>`,
		`data-testid="invitee-email">grace@example.com</strong>`,
	} {
		if !strings.Contains(body, expected) {
			t.Errorf("page of a user's invite lacks %q", expected)
		}
	}
	if strings.Contains(body, "<b>") {
		t.Error("the inviter's name was not escaped")
	}

	server.service.InviteTTL = -time.Minute
	expiredInvite := requireValue[*apitypes.InviteResponse](t)(server.CreateInvite(ctx, "late@example.com", apitypes.RoleMember, &ada.AccountID))
	response, invalidBody := fetchInvitePage(t, baseURL, "never-issued-token")
	if response.StatusCode != http.StatusNotFound {
		t.Errorf("unknown invite: %d", response.StatusCode)
	}
	checkInvitePageHeader(t, response, invalidBody)
	for _, expected := range []string{"This invite isn't valid</h1>", "Ask the person who invited you to send a new one."} {
		if !strings.Contains(invalidBody, expected) {
			t.Errorf("invalid page lacks %q", expected)
		}
	}
	for name, token := range map[string]string{"used": operatorInvite.Token, "expired": expiredInvite.Token, "malformed": "not%20a%20code", "too long": strings.Repeat("a", 200)} {
		response, body := fetchInvitePage(t, baseURL, token)
		if response.StatusCode != http.StatusNotFound || body != invalidBody {
			t.Errorf("%s invite: %d, and the page differs from an unknown invite's: %v", name, response.StatusCode, body != invalidBody)
		}
	}
	for _, leaked := range []string{"@example.com", "Ada", "hisar://", "signup"} {
		if strings.Contains(invalidBody, leaked) {
			t.Errorf("invalid page reveals %q", leaked)
		}
	}
}

func TestInvitePageRateLimit(t *testing.T) {
	baseURL, server, _ := setupServer(t)
	server.invitePageLimiter = ratelimit.New(rate.Every(time.Hour), 2)
	for attempt := 1; attempt <= 3; attempt++ {
		response, body := fetchInvitePage(t, baseURL, "some-token")
		wantStatus := http.StatusNotFound
		if attempt == 3 {
			wantStatus = http.StatusTooManyRequests
		}
		if response.StatusCode != wantStatus {
			t.Errorf("attempt %d: %d %s", attempt, response.StatusCode, body)
		}
	}
}

func TestInviteDeepLink(t *testing.T) {
	for publicURL, expected := range map[string]string{
		"https://eu.tryhisar.com/":   "hisar://invite/abc_DEF-1?email=bob%40example.com&server=https%3A%2F%2Feu.tryhisar.com",
		"http://eu.tryhisar.com":     "hisar://invite/abc_DEF-1?email=bob%40example.com&server=https%3A%2F%2Feu.tryhisar.com",
		"http://127.0.0.1:19400/sub": "hisar://invite/abc_DEF-1?email=bob%40example.com&server=http%3A%2F%2F127.0.0.1%3A19400",
	} {
		server := &Server{config: Config{Config: service.Config{PublicURL: publicURL}}}
		if deepLink := server.buildInviteDeepLink("abc_DEF-1", "", "bob@example.com"); deepLink != expected {
			t.Errorf("%s: %s, want %s", publicURL, deepLink, expected)
		}
	}
	// A sign-up link an organization sent names that and its address, for an app already signed in to it.
	server := &Server{config: Config{Config: service.Config{PublicURL: "https://eu.tryhisar.com"}}}
	expected := "hisar://invite/abc_DEF-1?email=bob%40example.com&invitation=organization&server=https%3A%2F%2Feu.tryhisar.com"
	if deepLink := server.buildInviteDeepLink("abc_DEF-1", "organization", "bob@example.com"); deepLink != expected {
		t.Errorf("organization invite: %s, want %s", deepLink, expected)
	}
}

func TestInviteDeepLinkCarriesEmail(t *testing.T) {
	server := &Server{config: Config{Config: service.Config{PublicURL: "https://eu.tryhisar.com"}}}
	for _, test := range []struct {
		name   string
		source string
		email  string
	}{
		{name: "plain", email: "ada@example.com"},
		{name: "percent encoded", email: "ada+invite&team@example.com"},
		{name: "organization", source: "organization", email: "ada@example.com"},
		{name: "share", source: "share", email: "ada@example.com"},
		{name: "setup"},
	} {
		t.Run(test.name, func(t *testing.T) {
			link, err := url.Parse(server.buildInviteDeepLink("abc_DEF-1", test.source, test.email))
			if err != nil {
				t.Fatal(err)
			}
			if link.Scheme != "hisar" || link.Host != "invite" || link.Path != "/abc_DEF-1" {
				t.Errorf("invite destination = %s", link)
			}
			query := link.Query()
			if got := query.Get("server"); got != "https://eu.tryhisar.com" {
				t.Errorf("server = %q", got)
			}
			if got := query.Get("email"); got != test.email {
				t.Errorf("email = %q, want %q", got, test.email)
			}
			if query.Has("email") != (test.email != "") {
				t.Errorf("email parameter present = %v, email = %q", query.Has("email"), test.email)
			}
			if got := query.Get("invitation"); got != test.source {
				t.Errorf("invitation = %q, want %q", got, test.source)
			}
			if query.Has("invitation") != (test.source != "") {
				t.Errorf("invitation parameter present = %v, source = %q", query.Has("invitation"), test.source)
			}
		})
	}
}

func TestInvitePageLeadsWithOpenInHisarOnPhones(t *testing.T) {
	baseURL, server, _ := setupServer(t)
	invite := requireValue[*apitypes.InviteResponse](t)(server.CreateInvite(context.Background(), "ada+phone@example.com", apitypes.RoleAdmin, nil))
	deepLink := "hisar://invite/" + invite.Token + "?email=ada%2Bphone%40example.com&server=" + url.QueryEscape(baseURL)
	type buttonLink struct {
		label string
		url   string
		style string
	}
	buttonPattern := regexp.MustCompile(`<a class="button (primary|secondary)" href="([^"]+)"[^>]*>([^<]+)</a>`)
	for _, test := range []struct {
		name         string
		userAgent    string
		phoneLabel   string
		instructions string
	}{
		{
			name:         "iPhone",
			userAgent:    "Mozilla/5.0 (iPhone; CPU iPhone OS 18_0 like Mac OS X) AppleWebKit/605.1.15 Version/18.0 Mobile/15E148 Safari/604.1",
			phoneLabel:   "iPhone build instructions",
			instructions: "https://docs.tryhisar.com/contribute/build-from-source/#iphone",
		},
		{
			name:         "Android",
			userAgent:    "Mozilla/5.0 (Linux; Android 15; Pixel 9) AppleWebKit/537.36 Chrome/130.0.0.0 Mobile Safari/537.36",
			phoneLabel:   "Android build instructions",
			instructions: project.GitHubURL + "/blob/main/CLAUDE.md#commands",
		},
		{name: "desktop", userAgent: "Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/537.36 Chrome/130.0.0.0 Safari/537.36"},
		{name: "missing"},
		{name: "unknown", userAgent: "UnknownBrowser/1.0"},
	} {
		t.Run(test.name, func(t *testing.T) {
			request, err := http.NewRequest(http.MethodGet, baseURL+"/invite/"+invite.Token, nil)
			if err != nil {
				t.Fatal(err)
			}
			request.Header.Set("User-Agent", test.userAgent)
			response, err := http.DefaultClient.Do(request)
			if err != nil {
				t.Fatal(err)
			}
			defer response.Body.Close()
			bodyBytes, err := io.ReadAll(response.Body)
			if err != nil {
				t.Fatal(err)
			}
			body := string(bodyBytes)
			if response.StatusCode != http.StatusOK {
				t.Fatalf("invite page: %d %s", response.StatusCode, body)
			}
			checkInvitePageHeader(t, response, body)
			var links []buttonLink
			for _, match := range buttonPattern.FindAllStringSubmatch(body, -1) {
				links = append(links, buttonLink{label: html.UnescapeString(match[3]), url: html.UnescapeString(match[2]), style: match[1]})
			}
			want := []buttonLink{
				{label: "Download for Mac", url: "https://tryhisar.com/download", style: "primary"},
				{label: "Download for Linux", url: "https://tryhisar.com/download#linux", style: "secondary"},
				{label: "Open in Hisar", url: deepLink, style: "secondary"},
			}
			if test.phoneLabel != "" {
				want = []buttonLink{
					{label: "Open in Hisar", url: deepLink, style: "primary"},
					{label: test.phoneLabel, url: test.instructions, style: "secondary"},
					{label: "Other downloads", url: "https://tryhisar.com/download", style: "secondary"},
					{label: "Download for Mac", url: "https://tryhisar.com/download", style: "secondary"},
					{label: "Download for Linux", url: "https://tryhisar.com/download#linux", style: "secondary"},
				}
			}
			if !slices.Equal(links, want) {
				t.Errorf("invite actions = %#v, want %#v", links, want)
			}
			guidance := "Need Hisar? See how to build and install it on your phone."
			if strings.Contains(body, guidance) != (test.phoneLabel != "") {
				t.Errorf("phone installation guidance present = %v", strings.Contains(body, guidance))
			}
			for _, expected := range []string{
				`data-testid="invitee-email">ada&#43;phone@example.com</strong>`,
				`data-testid="invite-code">` + invite.Token + `</code>`,
				`data-testid="signup-command">hisar signup ` + baseURL + `/invite/` + invite.Token + `</code>`,
			} {
				if !strings.Contains(body, expected) {
					t.Errorf("invite page lacks %q", expected)
				}
			}
		})
	}
}
