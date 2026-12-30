package provider

import (
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"sync"
	"time"
)

// errCredentials means the board refused the user name or the password. It is
// never tried again: bmcd bans a client that keeps guessing.
var errCredentials = errors.New("BMC rejected credentials")

// session is the provider's login. bmcd keeps sessions in memory, so a restart
// or a password change ends them. As a RoundTripper it puts the current token
// on every authenticated request and, on a 401, logs in again once and repeats
// the request. A 401 means the board did nothing, so repeating is safe.
type session struct {
	endpoint string
	username string
	insecure bool
	poll     time.Duration

	mu        sync.Mutex
	password  string
	token     string
	refused   error
	transport http.RoundTripper
}

func newSession(endpoint, username, password string, insecure bool) *session {
	return &session{
		endpoint:  endpoint,
		username:  username,
		password:  password,
		insecure:  insecure,
		poll:      time.Second,
		transport: newRetryTransport(newTransport(insecure, "")),
	}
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

func (s *session) current() (string, http.RoundTripper) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.token, s.transport
}

func withToken(req *http.Request, token string) *http.Request {
	out := req.Clone(req.Context())
	out.Header.Set("Authorization", "Bearer "+token)
	return out
}

func (s *session) RoundTrip(req *http.Request) (*http.Response, error) {
	token, transport := s.current()
	if req.Header.Get("Authorization") == "" {
		return transport.RoundTrip(req)
	}
	resp, err := transport.RoundTrip(withToken(req, token))
	if err != nil || resp.StatusCode != http.StatusUnauthorized {
		return resp, err
	}
	fresh, err := s.renew(req.Context(), token)
	if err != nil {
		_ = resp.Body.Close()
		return nil, fmt.Errorf("the BMC session ended and logging in again failed: %w", err)
	}
	again := withToken(req, fresh)
	if req.Body != nil {
		if req.GetBody == nil { // a streamed upload cannot be sent twice
			return resp, nil
		}
		if again.Body, err = req.GetBody(); err != nil {
			return resp, nil
		}
	}
	_ = resp.Body.Close()
	return transport.RoundTrip(again)
}

// renew logs in, unless another request already replaced the stale token.
func (s *session) renew(ctx context.Context, stale string) (string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.refused != nil {
		return "", s.refused
	}
	if s.token != stale {
		return s.token, nil
	}
	token, err := authenticate(ctx, &http.Client{Transport: s.transport}, s.endpoint, s.username, s.password)
	if errors.Is(err, errCredentials) {
		s.refused = err
	}
	if err != nil {
		return "", err
	}
	s.token = token
	return token, nil
}

// passwordChanged keeps the session usable after turingpi_password changed the
// password it logs in with. bmcd ends every session opened with the old one.
func (s *session) passwordChanged(username, password string) {
	if s == nil || username != s.username {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.password, s.refused = password, nil
}

// probe asks for a path with one token over one transport, and never logs in.
func (s *session) probe(ctx context.Context, transport http.RoundTripper, token, path string) (*http.Response, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, s.endpoint+path, nil)
	if err != nil {
		return nil, err
	}
	return transport.RoundTrip(withToken(req, token))
}

// waitForRestart returns once the board has restarted and accepts a login. A
// board that still honours the old session has not restarted yet.
func (s *session) waitForRestart(ctx context.Context, timeout time.Duration) error {
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	stale, transport := s.current()
	last := errors.New("no answer from the BMC")
	for {
		attempt, done := context.WithTimeout(ctx, 10*time.Second)
		resp, err := s.probe(attempt, transport, stale, "/api/bmc/about")
		switch {
		case err != nil:
			if ctx.Err() == nil {
				last = err
			}
		case resp.StatusCode == http.StatusUnauthorized:
			_ = resp.Body.Close()
			if _, err = s.renew(attempt, stale); err == nil || errors.Is(err, errCredentials) {
				done()
				return err
			}
			last = err
		default:
			_ = resp.Body.Close()
			last = fmt.Errorf("the BMC has not restarted yet (status %d on the old session)", resp.StatusCode)
		}
		done()
		if err := pause(ctx, s.poll); err != nil {
			return fmt.Errorf("gave up after %s: %w", timeout, last)
		}
	}
}

// moveTo sends every later connection to address, or looks the endpoint's name
// up again when address is empty.
func (s *session) moveTo(address string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.transport = newRetryTransport(newTransport(s.insecure, address))
}

// host is the host part of the endpoint.
func (s *session) host() string {
	u, err := url.Parse(s.endpoint)
	if err != nil {
		return ""
	}
	return u.Hostname()
}

func pause(ctx context.Context, d time.Duration) error {
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-time.After(d):
		return nil
	}
}
