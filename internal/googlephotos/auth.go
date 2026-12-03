package googlephotos

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strings"
	"time"
)

// AuthURL is a package var so tests can swap in a local server.
var AuthURL = "https://accounts.google.com/o/oauth2/v2/auth"

// Scope is the least privilege this app needs: it only creates media items.
const Scope = "https://www.googleapis.com/auth/photoslibrary.appendonly"

// LoginTimeout bounds how long Login waits for the user to finish in the browser.
const LoginTimeout = 5 * time.Minute

// Login runs Google's desktop-app (installed application) OAuth flow: a loopback
// redirect on a random port plus PKCE, no client-side secret handling by the user.
// openBrowser shows the consent URL; the returned token is a long-lived refresh
// token that NewClient exchanges for access tokens.
//
// shortcut: the user still supplies their own OAuth "Desktop app" client id/secret —
// Google forbids shipping a shared client in a distributed binary.
func Login(ctx context.Context, clientID, clientSecret string, openBrowser func(authURL string) error) (string, error) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return "", fmt.Errorf("oauth: cannot listen for the redirect: %w", err)
	}
	defer ln.Close()
	redirectURI := fmt.Sprintf("http://127.0.0.1:%d/oauth2callback", ln.Addr().(*net.TCPAddr).Port)

	state, err := randomParam()
	if err != nil {
		return "", err
	}
	verifier, err := randomParam()
	if err != nil {
		return "", err
	}
	authURL := AuthURL + "?" + url.Values{
		"client_id":              {clientID},
		"redirect_uri":           {redirectURI},
		"response_type":          {"code"},
		"scope":                  {Scope},
		"access_type":            {"offline"},
		"prompt":                 {"consent"}, // without consent Google may not return a refresh token
		"include_granted_scopes": {"true"},
		"state":                  {state},
		"code_challenge":         {pkceChallenge(verifier)},
		"code_challenge_method":  {"S256"},
	}.Encode()

	type callback struct {
		code string
		err  error
	}
	done := make(chan callback, 1)
	srv := &http.Server{Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		if got := q.Get("state"); got != state {
			done <- callback{err: fmt.Errorf("oauth: state mismatch (possible CSRF)")}
			http.Error(w, "Sign-in failed: state mismatch. You can close this tab.", http.StatusBadRequest)
			return
		}
		if e := q.Get("error"); e != "" {
			done <- callback{err: fmt.Errorf("oauth: %s %s", e, q.Get("error_description"))}
			http.Error(w, "Sign-in failed: "+e+". You can close this tab.", http.StatusBadRequest)
			return
		}
		code := q.Get("code")
		if code == "" {
			done <- callback{err: fmt.Errorf("oauth: no authorization code in the redirect")}
			http.Error(w, "Sign-in failed: no code. You can close this tab.", http.StatusBadRequest)
			return
		}
		done <- callback{code: code}
		fmt.Fprint(w, "<p>Signed in to VRC Photo Sync. You can close this tab.</p>")
	})}
	go srv.Serve(ln)
	defer srv.Close()

	if err := openBrowser(authURL); err != nil {
		return "", fmt.Errorf("oauth: cannot open the browser (%w) — open this URL manually: %s", err, authURL)
	}

	var code string
	select {
	case <-ctx.Done():
		// Distinguish the 5-minute timeout from a user-initiated cancel.
		if errors.Is(ctx.Err(), context.DeadlineExceeded) {
			return "", fmt.Errorf("oauth: sign-in timed out after %v", LoginTimeout)
		}
		return "", fmt.Errorf("oauth: sign-in cancelled")
	case cb := <-done:
		if cb.err != nil {
			return "", cb.err
		}
		code = cb.code
	}
	return exchangeCode(ctx, clientID, clientSecret, code, redirectURI, verifier)
}

// exchangeCode trades the authorization code for a refresh token.
func exchangeCode(ctx context.Context, clientID, clientSecret, code, redirectURI, verifier string) (string, error) {
	form := url.Values{
		"grant_type":    {"authorization_code"},
		"code":          {code},
		"client_id":     {clientID},
		"client_secret": {clientSecret},
		"redirect_uri":  {redirectURI},
		"code_verifier": {verifier},
	}
	req, err := http.NewRequestWithContext(ctx, "POST", TokenURL, strings.NewReader(form.Encode()))
	if err != nil {
		return "", err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return "", err
	}
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("oauth: token exchange failed: %s (%s)", resp.Status, strings.TrimSpace(string(body)))
	}
	var out struct {
		RefreshToken string `json:"refresh_token"`
	}
	if err := json.Unmarshal(body, &out); err != nil {
		return "", fmt.Errorf("oauth: cannot parse token response: %w", err)
	}
	if out.RefreshToken == "" {
		return "", fmt.Errorf("oauth: Google returned no refresh token")
	}
	return out.RefreshToken, nil
}

// randomParam is a URL-safe nonce (OAuth state / PKCE verifier).
func randomParam() (string, error) {
	var b [32]byte
	if _, err := rand.Read(b[:]); err != nil {
		return "", fmt.Errorf("oauth: no randomness: %w", err)
	}
	return base64.RawURLEncoding.EncodeToString(b[:]), nil
}

func pkceChallenge(verifier string) string {
	sum := sha256.Sum256([]byte(verifier))
	return base64.RawURLEncoding.EncodeToString(sum[:])
}
