package bmcapi

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"reflect"
	"time"
)

// WaitForRestart returns once the board has restarted and accepts a login. A
// board that still honours the old session has not restarted yet.
func (b *Board) WaitForRestart(ctx context.Context, timeout time.Duration) error {
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	stale, transport := b.current()
	old, err := b.over(roundTrip(func(r *http.Request) (*http.Response, error) {
		return transport.RoundTrip(withToken(r, stale))
	}))
	if err != nil {
		return err
	}
	last := errors.New("no answer from the BMC")
	for {
		attempt, done := context.WithTimeout(ctx, 10*time.Second)
		err := Done(old.GetAboutWithResponse(attempt))
		var refusal *Refusal
		if err == nil {
			err = errors.New("the BMC still honours the old session, so it has not restarted yet")
		} else if errors.As(err, &refusal) && refusal.Status == http.StatusUnauthorized {
			if _, err = b.login(attempt, stale); err == nil || errors.Is(err, ErrCredentials) {
				done()
				return err
			}
		}
		done()
		if ctx.Err() == nil {
			last = err
		}
		if pause(ctx, b.options.Poll) != nil {
			return fmt.Errorf("gave up after %s: %w", timeout, last)
		}
	}
}

// DefaultConfirmWindow is how long bmcd waits for the confirmation of a network
// change when the request does not say.
const DefaultConfirmWindow = 30 * time.Second

// ChangeAddress applies an address and confirms it at the new address, in one
// go. bmcd takes the old address away before it answers, so the answer is
// usually lost and proves nothing. The request is left running meanwhile:
// hanging up could stop the board halfway through the change.
//
// confirmAt is the IP address to confirm at. If it is empty, a static address
// is taken from the change and dhcp uses the name in the endpoint again. Later
// requests go to the new address. It returns the address that was used.
func (b *Board) ChangeAddress(ctx context.Context, change ApplyAddressJSONRequestBody, confirmAt string) (string, error) {
	if confirmAt == "" && change.Mode == ApplyAddressJSONBodyModeStatic && change.Address != nil {
		confirmAt = *change.Address
	}
	window := DefaultConfirmWindow
	if change.WindowS != nil {
		window = time.Duration(*change.WindowS) * time.Second
	}
	ctx, cancel := context.WithTimeout(ctx, window+5*b.options.Poll)
	defer cancel()

	applied := make(chan error, 1)
	go func() { applied <- Done(b.ApplyAddressWithResponse(ctx, change)) }()

	transport := newTransport(b.options.Insecure, confirmAt)
	defer transport.CloseIdleConnections()
	// No login here: if another host has this address, it must not get the
	// password.
	there, err := b.over(roundTrip(func(r *http.Request) (*http.Response, error) {
		token, _ := b.current()
		return transport.RoundTrip(withToken(r, token))
	}))
	if err != nil {
		return "", err
	}
	last := errors.New("no answer")
	for {
		select {
		case err := <-applied:
			if err != nil && !answerLost(err) {
				return "", err
			}
		default:
		}
		proof, err := waiting(ctx, there, change)
		if err != nil && ctx.Err() == nil { // running out of time is not the reason
			last = err
		}
		if proof != "" {
			if err := Done(there.ConfirmAddressWithResponse(ctx, ConfirmAddressJSONRequestBody{Token: proof})); err != nil {
				_ = Done(there.RevertAddressWithResponse(ctx))
				return "", fmt.Errorf("confirming the change: %w", err)
			}
			b.mu.Lock()
			defer b.mu.Unlock()
			b.transport = newRetryTransport(newTransport(b.options.Insecure, confirmAt))
			return confirmAt, nil
		}
		if pause(ctx, b.options.Poll) != nil {
			return "", b.notConfirmed(confirmAt, window, last)
		}
	}
}

// answerLost tells a request that may have reached the board from a refusal and
// from one that was never sent.
func answerLost(err error) bool {
	var transport *url.Error
	if !errors.As(err, &transport) || errors.Is(err, ErrCredentials) {
		return false
	}
	var network *net.OpError
	return !errors.As(err, &network) || network.Op != "dial"
}

// waiting returns the token of the change that waits for a confirmation, if it
// is ours.
func waiting(ctx context.Context, board *ClientWithResponses, change ApplyAddressJSONRequestBody) (string, error) {
	ctx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	view, err := Value(board.GetAddressWithResponse(ctx))
	if err != nil {
		return "", err
	}
	asked := AddressDocument{Mode: AddressDocumentMode(change.Mode), Address: change.Address, Prefix: change.Prefix,
		Gateway: change.Gateway, Dns: change.Dns, Search: change.Search}
	if view.Pending == nil || !SameAddress(asked, view.Pending.Document) {
		return "", errors.New("the board answers, but shows no such change waiting")
	}
	return view.Pending.Token, nil
}

// SameAddress compares two documents. bmcd leaves out what is empty.
func SameAddress(a, b AddressDocument) bool {
	for _, d := range []*AddressDocument{&a, &b} {
		if d.Dns != nil && len(*d.Dns) == 0 {
			d.Dns = nil
		}
		if d.Gateway != nil && *d.Gateway == "" {
			d.Gateway = nil
		}
		if d.Search != nil && *d.Search == "" {
			d.Search = nil
		}
	}
	return reflect.DeepEqual(a, b)
}

func (b *Board) notConfirmed(at string, window time.Duration, last error) error {
	hint := "This host must be able to reach that address."
	if at == "" {
		at = b.Host()
		hint = "With dhcp the new address is not known here: set confirm_address to the address the DHCP server " +
			"reserves for the board, or use an endpoint name that follows it."
	}
	return fmt.Errorf("the change could not be confirmed at %s within %s, so the board goes back to its old address by itself. %s Last error: %w",
		at, window, hint, last)
}
