package provider

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"time"
)

const (
	addressPath          = "/api/bmc/network/address"
	defaultConfirmWindow = 30 * time.Second // bmcd DEFAULT_WINDOW
)

type addressChange struct {
	payload   map[string]interface{} // the PUT body
	document  map[string]interface{} // the address part of it
	window    time.Duration
	confirmAt string // address to confirm at; "" follows the endpoint's name
}

// changeAddress applies an address and confirms it at the new address, in one
// go. bmcd takes the old address away before it answers, so the answer to the
// PUT is usually lost and proves nothing. The PUT is left running meanwhile:
// hanging up could stop the board halfway through the change.
func (s *session) changeAddress(ctx context.Context, change addressChange) error {
	ctx, cancel := context.WithTimeout(ctx, change.window+5*s.poll)
	defer cancel()

	applied := make(chan error, 1)
	go func() {
		applied <- (&BMCClient{Endpoint: s.endpoint, Token: "session", HTTP: &http.Client{Transport: s}}).
			PutJSON(ctx, addressPath, change.payload, nil)
	}()

	transport := newTransport(s.insecure, change.confirmAt)
	defer transport.CloseIdleConnections()
	last := errors.New("no answer")
	for {
		select {
		case err := <-applied:
			if err != nil && !answerLost(err) {
				return fmt.Errorf("applying %s: %w", addressPath, err)
			}
		default:
		}
		// No login here: if another host has this address, it must not get the
		// password.
		token, _ := s.current()
		board := &BMCClient{Endpoint: s.endpoint, Token: token, HTTP: &http.Client{Transport: transport}}
		proof, err := pendingAddress(ctx, board, change.document)
		if err != nil {
			last = err
		}
		if proof != "" {
			if err := board.PostJSON(ctx, addressPath+"/confirm", map[string]string{"token": proof}, nil); err != nil {
				_ = board.PostJSON(ctx, addressPath+"/revert", nil, nil)
				return fmt.Errorf("confirming %s: %w", addressPath, err)
			}
			s.moveTo(change.confirmAt)
			return nil
		}
		if pause(ctx, s.poll) != nil {
			return s.notConfirmed(change, last)
		}
	}
}

// answerLost tells a request that may have reached the board from a refusal and
// from one that was never sent.
func answerLost(err error) bool {
	var transport *url.Error
	if !errors.As(err, &transport) || errors.Is(err, errCredentials) {
		return false
	}
	var network *net.OpError
	return !errors.As(err, &network) || network.Op != "dial"
}

// pendingAddress returns the token of the change that waits for a confirmation,
// if it is ours.
func pendingAddress(ctx context.Context, board *BMCClient, document map[string]interface{}) (string, error) {
	ctx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	var view struct {
		Pending *struct {
			Token    string                 `json:"token"`
			Document map[string]interface{} `json:"document"`
		} `json:"pending"`
	}
	if err := board.GetJSON(ctx, addressPath, nil, &view); err != nil {
		return "", err
	}
	if view.Pending == nil || !covers(document, view.Pending.Document, false) {
		return "", errors.New("the board answers, but shows no such change waiting")
	}
	return view.Pending.Token, nil
}

func (s *session) notConfirmed(change addressChange, last error) error {
	at, hint := change.confirmAt, "This host must be able to reach that address."
	if at == "" {
		at = s.host()
		hint = "With dhcp the new address is not known here: set confirm_address to the address the DHCP server " +
			"reserves for the board, or use an endpoint name that follows it."
	}
	return fmt.Errorf("the change could not be confirmed at %s within %s, so the board goes back to its old address by itself. %s Last error: %w",
		at, change.window, hint, last)
}
