// Package bmctest is a Turing Pi 2 board for tests. It keeps the settings a
// real board keeps, and fails the test when a request or an answer does not
// match bmcd's own API description.
package bmctest

//go:generate go tool -modfile=../../tools/go.mod oapi-codegen -config config.yaml ../bmcapi/openapi.json
//go:generate go run ../answers/generate ../answers/answers.gen.json

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"testing"

	"github.com/getkin/kin-openapi/openapi3filter"
	"github.com/getkin/kin-openapi/routers"
	"github.com/getkin/kin-openapi/routers/legacy"
)

const (
	// Username and Password log in to a new board.
	Username = "root"
	Password = "correct horse battery"
)

// JSON is any object.
type JSON = map[string]any

// Request is one call, already checked against the API description.
type Request struct {
	Operation string
	Params    url.Values // query, path and form fields together
	Body      JSON       // a JSON body
	Raw       []byte
	Header    http.Header
}

// Answer is what a board says. A nil Body sends no body, and bytes are sent as
// they are.
type Answer struct {
	Status int
	Body   any
	Text   bool // send the JSON as text/plain, as bmcd does for transfers
	HangUp bool // close the connection without an answer
	Wrong  bool // the answer does not match the API description, on purpose
}

// Refuse is a refusal in the form most of bmcd uses.
func Refuse(status int, message string) *Answer {
	return &Answer{Status: status, Body: JSON{"response": []JSON{{"result": message}}}}
}

// Board is the mock. Lock it to change its settings while it runs.
type Board struct {
	sync.Mutex
	URL string

	// Settings are the answers of the GET operations, by operation id.
	Settings map[string]any
	// Handle answers one operation instead of the defaults, by operation id.
	Handle map[string]func(Request) *Answer
	// Password is the one that logs in.
	Password string
	// Logins counts the sessions.
	Logins int
	// Calls are the operations that change something, in order.
	Calls []string
	// Address is the only local address that is answered; empty is any.
	Address string
	// Lease is the address that dhcp gives.
	Lease string
	// Both lets the board answer everywhere again after a confirmed change, as
	// if the endpoint were a name that follows it.
	Both bool
	// Uploaded is the last file that was uploaded.
	Uploaded []byte

	t         *testing.T
	token     string
	router    routers.Router
	announced string // length of the upload to come
	old       string // address before the change that waits
	next      JSON   // switch configuration that waits
	before    any    // QoS ports before the trial
}

// New starts a board. It listens on every loopback address, so that a test can
// move it from 127.0.0.1 to 127.0.0.2.
func New(t *testing.T) *Board {
	t.Helper()
	spec, err := GetSpec()
	if err != nil {
		t.Fatalf("reading the API description: %v", err)
	}
	spec.Servers = nil
	router, err := legacy.NewRouter(spec)
	if err != nil {
		t.Fatalf("API description: %v", err)
	}
	b := &Board{t: t, router: router, Password: Password, Settings: defaults(), Handle: map[string]func(Request) *Answer{}}
	listener, err := net.Listen("tcp4", "0.0.0.0:0") // #nosec G102 -- the tests need several loopback addresses
	if err != nil {
		t.Fatal(err)
	}
	server := &httptest.Server{Listener: listener, Config: &http.Server{Handler: http.HandlerFunc(b.serve)}} // #nosec G112 -- tests only
	server.Start()
	t.Cleanup(server.Close)
	_, port, _ := net.SplitHostPort(listener.Addr().String())
	b.URL = "http://127.0.0.1:" + port
	return b
}

// Restart forgets every session. Call it with the lock held.
func (b *Board) Restart() { b.token = "" }

// Called returns the calls since the last time it was asked.
func (b *Board) Called() []string {
	b.Lock()
	defer b.Unlock()
	calls := b.Calls
	b.Calls = nil
	return calls
}

// Set changes a setting, as if somebody else did it.
func (b *Board) Set(operation string, value any) {
	b.Lock()
	defer b.Unlock()
	b.Settings[operation] = value
}

// Save returns the settings.
func (b *Board) Save() []byte {
	b.Lock()
	defer b.Unlock()
	raw, _ := json.Marshal(saved{b.Settings, b.Address})
	return raw
}

// Load brings back what Save returned.
func (b *Board) Load(raw []byte) {
	b.Lock()
	defer b.Unlock()
	var s saved
	if err := json.Unmarshal(raw, &s); err != nil {
		b.t.Fatal(err)
	}
	b.Settings, b.Address = s.Settings, s.Address
	b.Settings["postBackup"] = defaults()["postBackup"]
	for name, value := range b.Settings {
		b.Settings[name] = objects(value)
	}
}

type saved struct {
	Settings map[string]any
	Address  string
}

// objects gives decoded JSON the types that changes work with.
func objects(value any) any {
	switch value := value.(type) {
	case JSON:
		for name, item := range value {
			value[name] = objects(item)
		}
	case []any:
		out := make([]JSON, len(value))
		for i, item := range value {
			object, is := objects(item).(JSON)
			if !is {
				return value
			}
			out[i] = object
		}
		return out
	}
	return value
}

func (b *Board) serve(w http.ResponseWriter, r *http.Request) {
	b.Lock()
	defer b.Unlock()
	local := r.Context().Value(http.LocalAddrContextKey).(net.Addr).String()
	if b.Address != "" && !strings.HasPrefix(local, b.Address+":") {
		hangUp(w)
		return
	}
	raw, err := io.ReadAll(r.Body)
	if err != nil { // the client gave up halfway
		hangUp(w)
		return
	}
	request, input, err := b.read(r, raw)
	if err != nil {
		b.t.Errorf("%s %s does not match the API description: %v", r.Method, r.URL, err)
		w.WriteHeader(http.StatusNotImplemented)
		return
	}
	answer := b.answer(request)
	if answer.HangUp {
		hangUp(w)
		return
	}
	b.write(w, input, answer)
}

func hangUp(w http.ResponseWriter) {
	if conn, _, err := w.(http.Hijacker).Hijack(); err == nil {
		_ = conn.Close()
	}
}

func (b *Board) read(r *http.Request, raw []byte) (Request, *openapi3filter.RequestValidationInput, error) {
	r.Body = io.NopCloser(bytes.NewReader(raw))
	query := r.URL.Query()
	if r.URL.Path == "/api/bmc" { // described as one path per opt and type
		r = r.Clone(r.Context())
		r.URL.Path = fmt.Sprintf("/api/bmc?opt=%s&type=%s", query.Get("opt"), query.Get("type"))
	}
	route, path, err := b.router.FindRoute(r)
	if err != nil {
		return Request{}, nil, err
	}
	input := &openapi3filter.RequestValidationInput{Request: r, PathParams: path, Route: route,
		Options: &openapi3filter.Options{AuthenticationFunc: openapi3filter.NoopAuthenticationFunc}}
	if err := openapi3filter.ValidateRequest(r.Context(), input); err != nil {
		return Request{}, nil, err
	}
	out := Request{Operation: strings.ToLower(route.Operation.OperationID[:1]) + route.Operation.OperationID[1:],
		Params: query, Raw: raw, Header: r.Header}
	for name, value := range path {
		out.Params.Set(name, value)
	}
	switch r.Header.Get("Content-Type") {
	case "application/x-www-form-urlencoded":
		form, _ := url.ParseQuery(string(raw))
		for name, values := range form {
			out.Params[name] = values
		}
	case "application/json":
		_ = json.Unmarshal(raw, &out.Body)
	}
	return out, input, nil
}

func (b *Board) answer(r Request) *Answer {
	if r.Operation == "login" {
		if r.Body["username"] != Username || r.Body["password"] != b.Password {
			return Refuse(http.StatusUnauthorized, "credentials incorrect")
		}
		b.Logins++
		b.token = fmt.Sprintf("session-%d", b.Logins)
		return &Answer{Status: http.StatusOK, Body: JSON{"id": b.token}}
	}
	if b.token == "" || r.Header.Get("Authorization") != "Bearer "+b.token {
		return Refuse(http.StatusUnauthorized, "log in first")
	}
	if handle := b.Handle[r.Operation]; handle != nil {
		if !strings.HasPrefix(r.Operation, "get") {
			b.Calls = append(b.Calls, r.Operation)
		}
		if answer := handle(r); answer != nil {
			return answer
		}
	} else if change := changes[r.Operation]; change != nil {
		b.Calls = append(b.Calls, r.Operation)
		if answer := change(b, r); answer != nil {
			return answer
		}
		return &Answer{Status: http.StatusNoContent}
	}
	if r.Operation == "getConfig" && b.Settings[r.Operation] == nil {
		return ok(b.export())
	}
	if value, ok := b.Settings[r.Operation]; ok {
		return &Answer{Status: http.StatusOK, Body: value, Text: r.Operation == "getTransferStatus"}
	}
	b.t.Errorf("the mock board has no answer for %s", r.Operation)
	return Refuse(http.StatusNotImplemented, "not mocked")
}

// plain turns a value into what decoding its JSON gives.
func plain(value any) any {
	var out any
	raw, _ := json.Marshal(value)
	_ = json.Unmarshal(raw, &out)
	return out
}

func (b *Board) write(w http.ResponseWriter, input *openapi3filter.RequestValidationInput, answer *Answer) {
	var raw []byte
	header := http.Header{}
	switch body := answer.Body.(type) {
	case nil:
	case []byte:
		raw = body
		header.Set("Content-Type", "application/gzip")
	default:
		raw, _ = json.Marshal(body)
		header.Set("Content-Type", "application/json")
		if answer.Text {
			header.Set("Content-Type", "text/plain")
		}
	}
	check := &openapi3filter.ResponseValidationInput{RequestValidationInput: input, Status: answer.Status, Header: header}
	check.SetBodyBytes(raw)
	if err := openapi3filter.ValidateResponse(context.Background(), check); err != nil && answer.Status/100 == 2 && !answer.Wrong {
		b.t.Errorf("the mock's own answer to %s does not match the API description: %v", input.Route.Operation.OperationID, err)
	}
	for name, values := range header {
		w.Header()[name] = values
	}
	w.WriteHeader(answer.Status)
	_, _ = w.Write(raw) // #nosec G705 -- a test server that no browser visits
}
