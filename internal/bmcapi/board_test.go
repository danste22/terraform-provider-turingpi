package bmcapi

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/freed-dev-llc/turingpi-terraform-provider/internal/bmctest"
)

func options(mock *bmctest.Board) Options {
	return Options{Endpoint: mock.URL, Username: bmctest.Username, Password: bmctest.Password, UserAgent: "test/1", Poll: 5 * time.Millisecond}
}

func connect(t *testing.T) (*bmctest.Board, *Board) {
	t.Helper()
	mock := bmctest.New(t)
	board, err := Connect(t.Context(), options(mock))
	if err != nil {
		t.Fatal(err)
	}
	return mock, board
}

func restart(mock *bmctest.Board) {
	mock.Lock()
	defer mock.Unlock()
	mock.Restart()
}

func logins(mock *bmctest.Board) int {
	mock.Lock()
	defer mock.Unlock()
	return mock.Logins
}

func wantError(t *testing.T, err error, parts ...string) {
	t.Helper()
	if err == nil {
		t.Fatalf("no error, want one with %q", parts)
	}
	for _, part := range parts {
		if !strings.Contains(err.Error(), part) {
			t.Errorf("error %q does not say %q", err, part)
		}
	}
}

// Every GET the generated client has: the mock answers it, the answer matches
// bmcd's description, and the generated type can hold it.
func TestEveryReadOperation(t *testing.T) {
	t.Parallel()
	_, board := connect(t)
	client, count := reflect.ValueOf(board.ClientWithResponses), 0
	for i := range client.NumMethod() {
		name := client.Type().Method(i).Name
		if !strings.HasPrefix(name, "Get") || !strings.HasSuffix(name, "WithResponse") {
			continue
		}
		count++
		call := client.Method(i)
		in := []reflect.Value{reflect.ValueOf(t.Context())}
		for p := 1; p < call.Type().NumIn()-1; p++ {
			in = append(in, reflect.New(call.Type().In(p).Elem()))
		}
		out := call.Call(in)
		err, _ := out[1].Interface().(error)
		if err = Done(out[0].Interface().(answer), err); err != nil {
			t.Errorf("%s: %v", name, err)
			continue
		}
		if typed := out[0].MethodByName("GetJSON200"); typed.IsValid() && typed.Call(nil)[0].IsNil() {
			t.Errorf("%s: no typed answer", name)
		}
	}
	if count < 30 {
		t.Errorf("only %d read operations were found", count)
	}
}

func TestLogsInAgainAfterARestart(t *testing.T) {
	t.Parallel()
	mock, board := connect(t)
	restart(mock)
	name := "other"
	if err := Done(board.PostHostnameWithResponse(t.Context(), PostHostnameJSONRequestBody{Name: name})); err != nil {
		t.Fatal(err)
	}
	if calls := mock.Called(); len(calls) != 1 || logins(mock) != 2 {
		t.Errorf("calls %v and %d logins, want one call and two logins", calls, logins(mock))
	}
}

func TestParallelRequestsShareOneNewLogin(t *testing.T) {
	t.Parallel()
	mock, board := connect(t)
	restart(mock)
	var all sync.WaitGroup
	for range 10 {
		all.Go(func() {
			if err := Done(board.GetAboutWithResponse(t.Context())); err != nil {
				t.Error(err)
			}
		})
	}
	all.Wait()
	if got := logins(mock); got != 2 {
		t.Errorf("%d logins, want 2", got)
	}
}

// bmcd bans a client that keeps sending a wrong password.
func TestARefusedPasswordIsNotTriedAgain(t *testing.T) {
	t.Parallel()
	mock := bmctest.New(t)
	wrong := options(mock)
	wrong.Password = "guess"
	if _, err := Connect(t.Context(), wrong); !errors.Is(err, ErrCredentials) {
		t.Fatalf("error = %v, want ErrCredentials", err)
	}

	mock, board := connect(t)
	tries := 0
	mock.Lock()
	mock.Password = "changed by somebody"
	mock.Restart()
	mock.Unlock()
	board.transport = count(board.transport, "/authenticate", &tries)
	for range 3 {
		if err := Done(board.GetAboutWithResponse(t.Context())); !errors.Is(err, ErrCredentials) {
			t.Fatalf("error = %v, want ErrCredentials", err)
		}
	}
	if tries != 1 {
		t.Errorf("%d logins with the wrong password, want 1", tries)
	}
}

func count(next http.RoundTripper, suffix string, n *int) http.RoundTripper {
	return roundTrip(func(r *http.Request) (*http.Response, error) {
		if strings.HasSuffix(r.URL.Path, suffix) {
			*n++
		}
		return next.RoundTrip(r)
	})
}

func TestAChangedPasswordKeepsTheClientUsable(t *testing.T) {
	t.Parallel()
	_, board := connect(t)
	const fresh = "a much longer password"
	err := Done(board.SetPasswordWithResponse(t.Context(), SetPasswordJSONRequestBody{
		Username: bmctest.Username, CurrentPassword: bmctest.Password, NewPassword: fresh}))
	if err != nil {
		t.Fatal(err)
	}
	board.PasswordChanged("somebody else", "not this one")
	board.PasswordChanged(bmctest.Username, fresh)
	if err := Done(board.GetAboutWithResponse(t.Context())); err != nil {
		t.Fatal(err)
	}
}

func TestTwoBoardsKeepTheirOwnSession(t *testing.T) {
	t.Parallel()
	one, first := connect(t)
	_, second := connect(t)
	restart(one)
	for _, board := range []*Board{first, second, first} {
		if err := Done(board.GetAboutWithResponse(t.Context())); err != nil {
			t.Fatal(err)
		}
	}
	if got := logins(one); got != 2 {
		t.Errorf("%d logins on the first board, want 2", got)
	}
}

func TestUserAgentIsSent(t *testing.T) {
	t.Parallel()
	mock, board := connect(t)
	var agent string
	mock.Handle["getAbout"] = func(r bmctest.Request) *bmctest.Answer {
		agent = r.Header.Get("User-Agent")
		return nil
	}
	if err := Done(board.GetAboutWithResponse(t.Context())); err != nil || agent != "test/1" {
		t.Errorf("agent %q, error %v", agent, err)
	}
}

func TestRefusalsAreReadable(t *testing.T) {
	t.Parallel()
	for body, want := range map[string]string{
		`{"title":"Bad Request","status":400,"detail":"no such node"}`: "no such node (status 400)",
		`{"title":"Bad Request","status":400}`:                         "Bad Request (status 400)",
		`{"response":[{"result":"not now"}]}`:                          "not now (status 400)",
		"plain words\n":                                                "plain words (status 400)",
		"":                                                             "the BMC answered with status 400",
	} {
		if got := (&Refusal{Status: 400, Message: reason([]byte(body))}).Error(); got != want {
			t.Errorf("%s: %q, want %q", body, got, want)
		}
	}
}

func TestValueNeedsData(t *testing.T) {
	t.Parallel()
	mock, board := connect(t)
	mock.Handle["getAbout"] = func(bmctest.Request) *bmctest.Answer { return &bmctest.Answer{Status: http.StatusNoContent} }
	_, err := Value(board.GetAboutWithResponse(t.Context()))
	wantError(t, err, "no data")
}

func TestTransportKeepsTheDefaults(t *testing.T) {
	t.Parallel()
	transport := newTransport(true, "")
	if !transport.TLSClientConfig.InsecureSkipVerify || transport.Proxy == nil || transport.TLSHandshakeTimeout == 0 {
		t.Error("the insecure transport lost the proxy or the timeouts")
	}
	if c := newTransport(false, "").TLSClientConfig; c != nil && c.InsecureSkipVerify {
		t.Error("TLS verification is off by default")
	}
}

func TestWaitForRestart(t *testing.T) {
	t.Parallel()
	mock, board := connect(t)
	if err := Done(board.PostRebootWithResponse(t.Context(), PostRebootJSONRequestBody{})); err != nil {
		t.Fatal(err)
	}
	if err := board.WaitForRestart(t.Context()); err != nil || logins(mock) != 2 {
		t.Fatalf("error %v after %d logins", err, logins(mock))
	}

	// A board that never went away is not ready, it has not restarted.
	ctx, cancel := context.WithTimeout(t.Context(), 50*time.Millisecond)
	defer cancel()
	wantError(t, board.WaitForRestart(ctx), "gave up after", "has not restarted yet")

	mock.Lock()
	mock.Password = "changed by somebody"
	mock.Restart()
	mock.Unlock()
	if err := board.WaitForRestart(t.Context()); !errors.Is(err, ErrCredentials) {
		t.Fatalf("error = %v, want ErrCredentials at once", err)
	}
}

func static(address string) ApplyAddressJSONRequestBody {
	prefix, dns := 24, []string{}
	return ApplyAddressJSONRequestBody{Mode: ApplyAddressJSONBodyModeStatic, Address: &address, Prefix: &prefix, Dns: &dns}
}

func TestChangeAddress(t *testing.T) {
	t.Parallel()
	for name, test := range map[string]struct {
		change    ApplyAddressJSONRequestBody
		confirmAt string
	}{
		"static": {change: static("127.0.0.2")},
		"dhcp":   {change: ApplyAddressJSONRequestBody{Mode: ApplyAddressJSONBodyModeDhcp}, confirmAt: "127.0.0.2"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			mock, board := connect(t)
			mock.Lock()
			mock.Address, mock.Lease = "127.0.0.1", "127.0.0.2"
			mock.Unlock()
			at, err := board.ChangeAddress(t.Context(), test.change, test.confirmAt)
			if err != nil || at != "127.0.0.2" {
				t.Fatalf("address %q, error %v", at, err)
			}
			// Later requests follow the board, although the endpoint has its old address.
			view, err := Value(board.GetAddressWithResponse(t.Context()))
			if err != nil {
				t.Fatal(err)
			}
			if view.Pending != nil || string(view.Running.Mode) != string(test.change.Mode) {
				t.Errorf("the board says %+v", view)
			}
			if calls := fmt.Sprint(mock.Called()); calls != "[applyAddress confirmAddress]" {
				t.Errorf("calls %s", calls)
			}
		})
	}
}

func TestChangeAddressSaysWhyItFailed(t *testing.T) {
	t.Parallel()
	t.Run("refused", func(t *testing.T) {
		t.Parallel()
		mock, board := connect(t)
		mock.Handle["applyAddress"] = func(bmctest.Request) *bmctest.Answer {
			return bmctest.Refuse(http.StatusConflict, "another change is waiting")
		}
		_, err := board.ChangeAddress(t.Context(), static("127.0.0.2"), "")
		wantError(t, err, "another change is waiting")
	})
	t.Run("dhcp and an address that is not known", func(t *testing.T) {
		t.Parallel()
		mock, board := connect(t)
		mock.Lock()
		mock.Address, mock.Lease = "127.0.0.1", "127.0.0.2"
		mock.Unlock()
		ctx, cancel := context.WithTimeout(t.Context(), 100*time.Millisecond)
		defer cancel()
		window := 60
		_, err := board.ChangeAddress(ctx, ApplyAddressJSONRequestBody{Mode: ApplyAddressJSONBodyModeDhcp, WindowS: &window}, "")
		wantError(t, err, "could not be confirmed at 127.0.0.1 within 1m0s", "confirm_address")
	})
	t.Run("confirmation refused", func(t *testing.T) {
		t.Parallel()
		mock, board := connect(t)
		mock.Handle["confirmAddress"] = func(bmctest.Request) *bmctest.Answer {
			return bmctest.Refuse(http.StatusGone, "too late")
		}
		_, err := board.ChangeAddress(t.Context(), static("127.0.0.2"), "")
		wantError(t, err, "confirming the change", "too late")
		if calls := fmt.Sprint(mock.Called()); !strings.HasSuffix(calls, "revertAddress]") {
			t.Errorf("calls %s, want a revert at the end", calls)
		}
	})
	t.Run("somebody else's change is not confirmed", func(t *testing.T) {
		t.Parallel()
		mock, board := connect(t)
		mock.Handle["applyAddress"] = func(bmctest.Request) *bmctest.Answer {
			mock.Object("getAddress")["pending"] = bmctest.JSON{"token": "theirs", "document": bmctest.JSON{"mode": "static", "address": "192.0.2.9", "prefix": 24}}
			return &bmctest.Answer{HangUp: true}
		}
		ctx, cancel := context.WithTimeout(t.Context(), 100*time.Millisecond)
		defer cancel()
		_, err := board.ChangeAddress(ctx, static("127.0.0.2"), "")
		wantError(t, err, "no such change waiting")
	})
}

// slow gives a file in small pieces, and can fail at the end.
type slow struct {
	left int
	err  error
}

func (s *slow) Read(p []byte) (int, error) {
	if s.left == 0 {
		return 0, s.err
	}
	n := min(len(p), s.left, 1000)
	for i := range p[:n] {
		p[i] = 'x'
	}
	s.left -= n
	return n, nil
}

func TestFlashUpload(t *testing.T) {
	t.Parallel()
	mock, board := connect(t)
	const size = 100_000
	err := board.Flash(t.Context(), StartFlashParams{Node: 1}, &Upload{Name: "node.img", Size: size, Body: &slow{size, io.EOF}}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(mock.Uploaded) != size {
		t.Errorf("%d bytes arrived, want %d", len(mock.Uploaded), size)
	}
}

func TestFlashFromTheBoardItself(t *testing.T) {
	t.Parallel()
	mock, board := connect(t)
	if err := board.Flash(t.Context(), StartFlashParams{Node: 0, File: "https://example.com/node.img"}, nil, nil); err != nil {
		t.Fatal(err)
	}
	if calls := fmt.Sprint(mock.Called()); calls != "[startFlash]" {
		t.Errorf("calls %s", calls)
	}
}

func TestUpgradeNamesTheFile(t *testing.T) {
	t.Parallel()
	mock, board := connect(t)
	if err := board.Upgrade(t.Context(), StartFirmwareUpgradeParams{}, &Upload{Name: "tp2.tpu", Size: 5, Body: strings.NewReader("image")}, nil); err != nil {
		t.Fatal(err)
	}
	staged := mock.Object("getFirmwareSlots")["staged"].(bmctest.JSON)
	if staged["file"] != "tp2.tpu" || string(mock.Uploaded) != "image" {
		t.Errorf("staged %v, uploaded %q", staged, mock.Uploaded)
	}
}

func TestABrokenUploadIsCancelled(t *testing.T) {
	t.Parallel()
	mock, board := connect(t)
	err := board.Flash(t.Context(), StartFlashParams{}, &Upload{Name: "node.img", Size: 5000, Body: &slow{1000, errors.New("disk is gone")}}, nil)
	wantError(t, err, "uploading node.img", "disk is gone")
	if calls := mock.Called(); calls[len(calls)-1] != "postUploadCancel" {
		t.Errorf("calls %v, want a cancel at the end", calls)
	}
}

// A stream can be read once. If the session ends before the upload, the user has
// to start again, and the board must not wait for the file.
func TestAnUploadIsNotSentTwice(t *testing.T) {
	t.Parallel()
	mock, board := connect(t)
	mock.Handle["startFlash"] = func(bmctest.Request) *bmctest.Answer {
		mock.Restart()
		return &bmctest.Answer{Status: http.StatusOK, Body: bmctest.JSON{"handle": 1}, Text: true}
	}
	err := board.Flash(t.Context(), StartFlashParams{}, &Upload{Name: "node.img", Size: 1000, Body: &slow{1000, io.EOF}}, nil)
	wantError(t, err, "uploading node.img", "status 401")
	if calls := fmt.Sprint(mock.Called()); calls != "[startFlash postUploadCancel]" {
		t.Errorf("calls %s", calls)
	}
}

func TestNothingIsUploadedWithoutAHandle(t *testing.T) {
	t.Parallel()
	mock, board := connect(t)
	mock.Handle["startFlash"] = func(bmctest.Request) *bmctest.Answer {
		return &bmctest.Answer{Status: http.StatusOK, Body: []byte("<html>"), Wrong: true}
	}
	err := board.Flash(t.Context(), StartFlashParams{}, &Upload{Name: "node.img", Size: 5, Body: strings.NewReader("image")}, nil)
	wantError(t, err, "reading the BMC's answer")
	if calls := fmt.Sprint(mock.Called()); calls != "[startFlash]" {
		t.Errorf("calls %s", calls)
	}
}

func TestABoardThatIsNotThere(t *testing.T) {
	t.Parallel()
	gone := httptest.NewServer(http.NotFoundHandler())
	gone.Close()
	_, err := Connect(t.Context(), Options{Endpoint: gone.URL, Username: "root", Password: "x"})
	wantError(t, err, "logging in to the BMC at "+gone.URL, "refused")
	if errors.Is(err, ErrCredentials) {
		t.Error("a board that does not answer has not refused the password")
	}
}

func TestSameAddress(t *testing.T) {
	t.Parallel()
	empty, router, other := "", "192.0.2.1", "192.0.2.2"
	for name, test := range map[string]struct {
		a, b AddressDocument
		want bool
	}{
		"empty is absent": {AddressDocument{Gateway: &empty, Search: &empty, Dns: &[]string{}}, AddressDocument{}, true},
		"another gateway": {AddressDocument{Gateway: &router}, AddressDocument{Gateway: &other}, false},
		"no gateway":      {AddressDocument{Gateway: &router}, AddressDocument{Gateway: &empty}, false},
	} {
		if got := SameAddress(test.a, test.b); got != test.want {
			t.Errorf("%s: %v", name, got)
		}
	}
}

func TestTransferOutcomes(t *testing.T) {
	t.Parallel()
	running := bmctest.JSON{"Transferring": bmctest.JSON{"size": 100, "bytes_written": 40}}
	for name, test := range map[string]struct {
		statuses []any
		want     string // empty for success
	}{
		"done after a while": {[]any{running, running, bmctest.JSON{"Done": []int{1, 1}}}, ""},
		"error":              {[]any{running, bmctest.JSON{"Error": "checksum mismatch"}}, "checksum mismatch"},
		"restarted":          {[]any{running, "Ready"}, "may have restarted"},
		"never ends":         {[]any{running}, "gave up waiting"},
		"asked in vain once": {[]any{running, bmctest.Refuse(http.StatusInternalServerError, "busy"), bmctest.JSON{"Done": []int{1, 1}}}, ""},
		"asked in vain":      {[]any{running, bmctest.Refuse(http.StatusInternalServerError, "busy")}, "busy"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			mock, board := connect(t)
			next := 0
			mock.Handle["getTransferStatus"] = func(bmctest.Request) *bmctest.Answer {
				status := test.statuses[min(next, len(test.statuses)-1)]
				next++
				if refusal, is := status.(*bmctest.Answer); is {
					return refusal
				}
				return &bmctest.Answer{Status: http.StatusOK, Body: status, Text: true}
			}
			ctx, cancel := context.WithTimeout(t.Context(), 500*time.Millisecond)
			defer cancel()
			var written int64
			err := board.Flash(ctx, StartFlashParams{File: "/mnt/sdcard/a.img"}, nil, func(w, _ int64) { written = w })
			if written != 40 {
				t.Errorf("progress %d, want 40", written)
			}
			if test.want == "" {
				if err != nil {
					t.Fatal(err)
				}
				return
			}
			wantError(t, err, test.want)
		})
	}
}
