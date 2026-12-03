package googlephotos

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
)

// stubGoogle serves /token and lets the test drive the loopback redirect.
func stubGoogle(t *testing.T, tokenBody string) *httptest.Server {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/token" {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprint(w, tokenBody)
	}))
	oldToken, oldAuth := TokenURL, AuthURL
	TokenURL = srv.URL + "/token"
	AuthURL = srv.URL + "/auth"
	t.Cleanup(func() { TokenURL, AuthURL = oldToken, oldAuth })
	return srv
}

// completeAuth mimics the user's browser: checks the auth request, then calls
// the loopback redirect with code+state (or an error).
func completeAuth(t *testing.T, authURL string, params url.Values) func(string) error {
	return func(got string) error {
		u, err := url.Parse(got)
		if err != nil {
			return err
		}
		q := u.Query()
		if q.Get("code_challenge_method") != "S256" || q.Get("code_challenge") == "" {
			return fmt.Errorf("missing PKCE params: %v", q)
		}
		if q.Get("access_type") != "offline" || q.Get("prompt") != "consent" {
			return fmt.Errorf("not an offline consent request: %v", q)
		}
		redirect := q.Get("redirect_uri")
		cb := url.Values{"state": {q.Get("state")}}
		for k, v := range params {
			cb[k] = v
		}
		resp, err := http.Get(redirect + "?" + cb.Encode())
		if err != nil {
			return err
		}
		resp.Body.Close()
		return nil
	}
}

func TestLoginFlow(t *testing.T) {
	stubGoogle(t, `{"refresh_token":"refresh-xyz","access_token":"a","expires_in":3600}`)
	token, err := Login(context.Background(), "cid", "secret", completeAuth(t, "", url.Values{"code": {"auth-code"}}))
	if err != nil {
		t.Fatalf("Login: %v", err)
	}
	if token != "refresh-xyz" {
		t.Fatalf("token = %q, want refresh-xyz", token)
	}
}

func TestLoginStateMismatch(t *testing.T) {
	stubGoogle(t, `{"refresh_token":"nope"}`)
	_, err := Login(context.Background(), "cid", "secret", completeAuth(t, "", url.Values{"code": {"c"}, "state": {"tampered"}}))
	if err == nil {
		t.Fatal("expected state mismatch error")
	}
}

func TestLoginUserDenied(t *testing.T) {
	stubGoogle(t, `{"refresh_token":"nope"}`)
	_, err := Login(context.Background(), "cid", "secret", completeAuth(t, "", url.Values{"error": {"access_denied"}}))
	if err == nil {
		t.Fatal("expected access_denied error")
	}
}

func TestLoginNoRefreshToken(t *testing.T) {
	stubGoogle(t, `{"access_token":"a","expires_in":3600}`)
	_, err := Login(context.Background(), "cid", "secret", completeAuth(t, "", url.Values{"code": {"c"}}))
	if err == nil {
		t.Fatal("expected missing-refresh-token error")
	}
}

func TestLoginCancelled(t *testing.T) {
	stubGoogle(t, `{"refresh_token":"nope"}`)
	ctx, cancel := context.WithCancel(context.Background())
	cancel() // user pressed Cancel before the browser finished
	_, err := Login(ctx, "cid", "secret", func(string) error { return nil })
	if err == nil || !strings.Contains(err.Error(), "cancelled") {
		t.Fatalf("expected cancelled error, got %v", err)
	}
}

func TestPKCEChallenge(t *testing.T) {
	// RFC 7636 appendix B vector.
	const verifier = "dBjftJeZ4CVP-mB92K27uhbUJU1p1r_wW1gFWFOEjXk"
	if got, want := pkceChallenge(verifier), "E9Melhoa2OwvFrEMTJguCHaoeK1t8URWbuGJSstw-cM"; got != want {
		t.Fatalf("pkceChallenge = %q, want %q", got, want)
	}
}
