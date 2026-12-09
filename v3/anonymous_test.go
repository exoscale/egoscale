package v3

import (
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync"
	"testing"

	"github.com/exoscale/egoscale/v3/credentials"
)

// anonymousAPI is a fake API endpoint that rejects the signed requests with a
// configurable status and serves public data to the unsigned ones, like the
// operations marked with an empty security requirement in the OpenAPI spec.
type anonymousAPI struct {
	*httptest.Server

	mu           sync.Mutex
	calls        []string // "true" if signed, "false" if unsigned, per request
	bodies       []string // request body per request
	reject       int      // status returned to the signed requests, 0 for 200
	rejectAll    bool     // also reject the unsigned requests
}

func newAnonymousAPI(t *testing.T, reject int, rejectAll bool) *anonymousAPI {
	t.Helper()

	api := &anonymousAPI{reject: reject, rejectAll: rejectAll}
	api.Server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)

		api.mu.Lock()
		defer api.mu.Unlock()

		api.calls = append(api.calls, strconv.FormatBool(r.Header.Get("Authorization") != ""))
		api.bodies = append(api.bodies, string(body))

		w.Header().Set("Content-Type", "application/json")
		if (r.Header.Get("Authorization") != "" && api.reject != 0) || rejectAll {
			w.WriteHeader(api.reject)
			_, _ = fmt.Fprintf(w, `{"message":"Forbidden: missing permission"}`)
			return
		}

		_, _ = io.WriteString(w, `{"zones":[{"name":"ch-gva-2"}]}`)
	}))
	t.Cleanup(api.Close)

	return api
}

func (a *anonymousAPI) callsAndBodies() ([]string, []string) {
	a.mu.Lock()
	defer a.mu.Unlock()

	return append([]string(nil), a.calls...), append([]string(nil), a.bodies...)
}

func newAnonymousTestClient(t *testing.T, api *anonymousAPI) *Client {
	t.Helper()

	client, err := NewClient(credentials.NewStaticCredentials(testOldKey, testOldSecret),
		ClientOptWithHTTPClient(api.Client()),
		ClientOptWithEndpoint(Endpoint(api.URL)))
	if err != nil {
		t.Fatal(err)
	}

	return client
}

// TestClientRetriesAnonymousOnForbidden checks that an operation available
// without credentials is retried unsigned once when the signed request is
// rejected with HTTP 403, such as a caller whose policy denies the operation.
func TestClientRetriesAnonymousOnForbidden(t *testing.T) { testClientRetriesAnonymous(t, http.StatusForbidden) }

// TestClientRetriesAnonymousOnUnauthorized checks the same for HTTP 401.
func TestClientRetriesAnonymousOnUnauthorized(t *testing.T) { testClientRetriesAnonymous(t, http.StatusUnauthorized) }

func testClientRetriesAnonymous(t *testing.T, reject int) {
	api := newAnonymousAPI(t, reject, false)
	client := newAnonymousTestClient(t, api)

	resp, err := client.ListZones(t.Context())
	if err != nil {
		t.Fatalf("ListZones error: %v", err)
	}
	if len(resp.Zones) != 1 || resp.Zones[0].Name != "ch-gva-2" {
		t.Fatalf("got zones %+v, want the public zone list", resp.Zones)
	}

	calls, _ := api.callsAndBodies()
	if len(calls) != 2 || calls[0] != "true" || calls[1] != "false" {
		t.Fatalf("got calls %v, want [true false]", calls)
	}
}

// TestClientRetriesAnonymousOnce checks that the unsigned retry happens at
// most once: when it is rejected in turn, the API error is returned.
func TestClientRetriesAnonymousOnce(t *testing.T) {
	api := newAnonymousAPI(t, http.StatusForbidden, true)
	client := newAnonymousTestClient(t, api)

	_, err := client.ListZones(t.Context())
	var apiErr *APIError
	if !errors.Is(err, ErrForbidden) || !errors.As(err, &apiErr) || apiErr.Message != "Forbidden: missing permission" {
		t.Fatalf("got error %v, want the API error", err)
	}

	calls, _ := api.callsAndBodies()
	if len(calls) != 2 || calls[0] != "true" || calls[1] != "false" {
		t.Fatalf("got calls %v, want [true false]", calls)
	}
}

// TestClientDoesNotRetryAnonymousOnOtherErrors checks that a signed request
// failing with another status is not retried unsigned.
func TestClientDoesNotRetryAnonymousOnOtherErrors(t *testing.T) {
	api := newAnonymousAPI(t, http.StatusServiceUnavailable, false)
	client := newAnonymousTestClient(t, api)

	_, err := client.ListZones(t.Context())
	if !errors.Is(err, ErrServiceUnavailable) {
		t.Fatalf("got error %v, want %v", err, ErrServiceUnavailable)
	}

	calls, _ := api.callsAndBodies()
	if len(calls) != 1 || calls[0] != "true" {
		t.Fatalf("got calls %v, want [true]", calls)
	}
}

// TestClientDoesNotRetryAnonymousWhenSignedWorks checks that a signed request
// accepted by the API is not retried.
func TestClientDoesNotRetryAnonymousWhenSignedWorks(t *testing.T) {
	api := newAnonymousAPI(t, 0, false)
	client := newAnonymousTestClient(t, api)

	if _, err := client.ListZones(t.Context()); err != nil {
		t.Fatalf("ListZones error: %v", err)
	}

	calls, _ := api.callsAndBodies()
	if len(calls) != 1 || calls[0] != "true" {
		t.Fatalf("got calls %v, want [true]", calls)
	}
}

// TestDoAnonymousRetriesWithBody checks that the unsigned retry re-sends the
// request body.
func TestDoAnonymousRetriesWithBody(t *testing.T) {
	api := newAnonymousAPI(t, http.StatusForbidden, false)
	client := newAnonymousTestClient(t, api)

	request, err := http.NewRequestWithContext(t.Context(), http.MethodPost, api.URL+"/template", strings.NewReader(`{"name":"t"}`))
	if err != nil {
		t.Fatal(err)
	}
	if err := client.signRequest(request); err != nil {
		t.Fatal(err)
	}

	if _, err := client.doAnonymous(request); err != nil {
		t.Fatalf("doAnonymous error: %v", err)
	}

	calls, bodies := api.callsAndBodies()
	if len(calls) != 2 || calls[0] != "true" || calls[1] != "false" {
		t.Fatalf("got calls %v, want [true false]", calls)
	}
	if bodies[1] != `{"name":"t"}` {
		t.Fatalf("unsigned request body %q, want the original one", bodies[1])
	}
}
