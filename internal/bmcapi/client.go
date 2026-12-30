// Package bmcapi talks to the bmcd API of a Turing Pi 2.
//
// The operations and types are generated from bmcd's own openapi.json, plus
// overlay.yaml for what that file leaves out. Only the login, uploads and the
// two calls that make the board disappear for a while are written by hand.
package bmcapi

//go:generate go tool -modfile=../../tools/go.mod oapi-codegen -config config.yaml openapi.json

import (
	"context"
	"crypto/tls"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"
)

// ErrCredentials means the board refused the user name or the password. It is
// never tried again: bmcd bans a client that keeps guessing.
var ErrCredentials = errors.New("the BMC rejected the credentials")

// Options says which board to talk to, and as whom.
type Options struct {
	Endpoint  string
	Username  string
	Password  string
	Insecure  bool // skip TLS verification
	UserAgent string
	Poll      time.Duration // time between two looks at the board; 1 s if zero
}

// Board is a login on one board. bmcd keeps sessions in memory, so a restart
// or a password change ends them. The client then logs in again once and
// repeats the request: a 401 means the board did nothing, so that is safe.
type Board struct {
	*ClientWithResponses
	options Options

	mu        sync.Mutex
	password  string
	token     string
	refused   error
	transport http.RoundTripper
}

// Connect logs in.
func Connect(ctx context.Context, options Options) (*Board, error) {
	options.Endpoint = strings.TrimRight(options.Endpoint, "/")
	if options.Poll == 0 {
		options.Poll = time.Second
	}
	b := &Board{
		options:   options,
		password:  options.Password,
		transport: newRetryTransport(newTransport(options.Insecure, "")),
	}
	var err error
	if b.ClientWithResponses, err = b.over(roundTrip(b.send)); err != nil {
		return nil, err
	}
	_, err = b.login(ctx, "")
	return b, err
}

type roundTrip func(*http.Request) (*http.Response, error)

func (f roundTrip) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

// over returns the generated client on another transport.
func (b *Board) over(transport http.RoundTripper) (*ClientWithResponses, error) {
	return NewClientWithResponses(b.options.Endpoint,
		WithHTTPClient(&http.Client{Transport: transport}),
		WithRequestEditorFn(func(_ context.Context, r *http.Request) error {
			if b.options.UserAgent != "" {
				r.Header.Set("User-Agent", b.options.UserAgent)
			}
			return nil
		}))
}

// newTransport keeps Go's proxy and timeout defaults. With address set, every
// connection goes there instead of to the host in the URL. The URL still
// decides the Host header and the name the certificate is checked against.
func newTransport(insecure bool, address string) *http.Transport {
	transport := http.DefaultTransport.(*http.Transport).Clone()
	if insecure {
		// #nosec G402 -- operator opt-in for BMC self-signed certificates
		transport.TLSClientConfig = &tls.Config{InsecureSkipVerify: true} //nolint:gosec // G402: operator opt-in
	}
	if address != "" {
		dial := transport.DialContext
		transport.Proxy = nil
		transport.DialContext = func(ctx context.Context, network, target string) (net.Conn, error) {
			_, port, err := net.SplitHostPort(target)
			if err != nil {
				return nil, err
			}
			return dial(ctx, network, net.JoinHostPort(address, port))
		}
	}
	return transport
}

func withToken(r *http.Request, token string) *http.Request {
	out := r.Clone(r.Context())
	out.Header.Set("Authorization", "Bearer "+token)
	return out
}

func (b *Board) current() (string, http.RoundTripper) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.token, b.transport
}

// send adds the token, and logs in again when the board no longer knows it.
func (b *Board) send(r *http.Request) (*http.Response, error) {
	token, transport := b.current()
	resp, err := transport.RoundTrip(withToken(r, token))
	if err != nil || resp.StatusCode != http.StatusUnauthorized {
		return resp, err
	}
	fresh, err := b.login(r.Context(), token)
	if err != nil {
		_ = resp.Body.Close()
		return nil, fmt.Errorf("the BMC session ended and logging in again failed: %w", err)
	}
	again := withToken(r, fresh)
	if r.Body != nil {
		if r.GetBody == nil { // a streamed upload cannot be sent twice
			return resp, nil
		}
		if again.Body, err = r.GetBody(); err != nil {
			return resp, nil
		}
	}
	_ = resp.Body.Close()
	return transport.RoundTrip(again)
}

// login gets a token, unless another request already replaced the stale one.
func (b *Board) login(ctx context.Context, stale string) (string, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.refused != nil {
		return "", b.refused
	}
	if b.token != stale {
		return b.token, nil
	}
	plain, err := b.over(b.transport)
	if err != nil {
		return "", err
	}
	answer, err := Value(plain.LoginWithResponse(ctx, LoginJSONRequestBody{Username: b.options.Username, Password: b.password}))
	var refusal *Refusal
	if errors.As(err, &refusal) && (refusal.Status == http.StatusUnauthorized || refusal.Status == http.StatusForbidden) {
		b.refused = fmt.Errorf("%w for %q: %w", ErrCredentials, b.options.Username, refusal)
		return "", b.refused
	}
	if err != nil {
		return "", fmt.Errorf("logging in to the BMC at %s: %w", b.options.Endpoint, err)
	}
	b.token = answer.Id
	return b.token, nil
}

// PasswordChanged keeps the client usable after the password it logs in with
// was changed. bmcd ends every session that was opened with the old one.
func (b *Board) PasswordChanged(username, password string) {
	if username != b.options.Username {
		return
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	b.password, b.refused = password, nil
}

// Host is the host part of the endpoint.
func (b *Board) Host() string {
	u, err := url.Parse(b.options.Endpoint)
	if err != nil {
		return ""
	}
	return u.Hostname()
}

// Refusal is an answer other than 2xx, in the board's own words.
type Refusal struct {
	Status  int
	Message string
}

func (r *Refusal) Error() string {
	if r.Message == "" {
		return fmt.Sprintf("the BMC answered with status %d", r.Status)
	}
	return fmt.Sprintf("%s (status %d)", r.Message, r.Status)
}

type answer interface {
	StatusCode() int
	GetBody() []byte
}

// Done checks an operation whose answer does not matter:
//
//	err := bmcapi.Done(client.PostReloadWithResponse(ctx))
func Done[R answer](resp R, err error) error {
	if err != nil {
		return err
	}
	if resp.StatusCode()/100 == 2 {
		return nil
	}
	return &Refusal{Status: resp.StatusCode(), Message: reason(resp.GetBody())}
}

// Value returns the typed answer of an operation:
//
//	about, err := bmcapi.Value(client.GetAboutWithResponse(ctx))
func Value[T any, R interface {
	answer
	GetJSON200() *T
}](resp R, err error) (*T, error) {
	if err := Done(resp, err); err != nil {
		return nil, err
	}
	if value := resp.GetJSON200(); value != nil {
		return value, nil
	}
	return nil, fmt.Errorf("the BMC answered with status %d and no data", resp.StatusCode())
}

// Decode is Value for answers the generated client has no 200 type for: a 202, or
// JSON that is sent as text/plain.
func Decode[T any, R answer](resp R, err error) (*T, error) {
	if err := Done(resp, err); err != nil {
		return nil, err
	}
	var value T
	if err := json.Unmarshal(resp.GetBody(), &value); err != nil {
		return nil, fmt.Errorf("reading the BMC's answer: %w", err)
	}
	return &value, nil
}

// reason finds the message in both forms bmcd uses.
func reason(body []byte) string {
	var problem Problem
	if json.Unmarshal(body, &problem) == nil {
		if problem.Detail != nil && *problem.Detail != "" {
			return *problem.Detail
		}
		if problem.Title != "" {
			return problem.Title
		}
	}
	var legacy LegacyRefusal
	if json.Unmarshal(body, &legacy) == nil && legacy.Response != nil && len(*legacy.Response) > 0 {
		if result := (*legacy.Response)[0].Result; result != nil {
			return *result
		}
	}
	return strings.TrimSpace(string(body))
}

// Settle gives the hardware a moment, for example between switching a node off
// and writing to it.
func (b *Board) Settle(ctx context.Context) error { return pause(ctx, 2*b.options.Poll) }

func pause(ctx context.Context, d time.Duration) error {
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-time.After(d):
		return nil
	}
}
