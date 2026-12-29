package v3

import (
	"context"
	"errors"
	"io"
	"net/http"
	"strings"
	"testing"
	"testing/iotest"

	"github.com/exoscale/egoscale/v3/credentials"
)

func TestRawJSONRequestErrors(t *testing.T) {
	errTest := errors.New("test failure")
	for _, tc := range []struct {
		name, path, body, response, wantError string
		status                                int
		interceptor, signing, transport, read bool
		wantSent                              bool
		wantCause                             error
	}{
		{name: "empty response", path: "/service", status: http.StatusNoContent, wantSent: true},
		{name: "raw fields and values", path: "/service", body: "null", status: http.StatusOK, response: `{"unknown":{"zero":0,"false":false,"empty":"","null":null,"list":[]}}`, wantSent: true},
		{name: "API error", path: "/service", status: http.StatusBadRequest, response: `{"message":"invalid setting"}`, wantError: "invalid setting", wantCause: ErrBadRequest, wantSent: true},
		{name: "permission denied", path: "/service", status: http.StatusForbidden, response: `{"message":"permission denied"}`, wantError: "permission denied", wantCause: ErrForbidden, wantSent: true},
		{name: "non-JSON response", path: "/service", status: http.StatusOK, response: "not JSON", wantError: "invalid JSON response", wantSent: true},
		{name: "invalid request JSON", path: "/service", body: "{", wantError: "invalid JSON request body"},
		{name: "empty path", wantError: "single slash"},
		{name: "relative path", path: "service", wantError: "single slash"},
		{name: "absolute URL", path: "https://example.net/service", wantError: "single slash"},
		{name: "network path", path: "//example.net/service", wantError: "single slash"},
		{name: "invalid URL escape", path: "/%", wantError: "new request"},
		{name: "interceptor error", path: "/service", interceptor: true, wantError: "execute request editors", wantCause: errTest},
		{name: "signing error", path: "/service", signing: true, wantError: "sign request"},
		{name: "transport error", path: "/service", transport: true, wantError: "http client do", wantCause: errTest, wantSent: true},
		{name: "response read error", path: "/service", status: http.StatusOK, read: true, wantError: "read response body", wantCause: errTest, wantSent: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var sent bool
			body := &rawJSONResponseBody{Reader: strings.NewReader(tc.response)}
			if tc.read {
				body.Reader = iotest.ErrReader(errTest)
			}
			hc := &http.Client{Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
				sent = true
				if tc.transport {
					return nil, errTest
				}
				return &http.Response{StatusCode: tc.status, Body: body, Request: r}, nil
			})}
			client, err := NewClient(credentials.NewStaticCredentials(testAPIKey, testAPISecret),
				ClientOptWithHTTPClient(hc), ClientOptWithEndpoint("https://api.example.net/v2"))
			if err != nil {
				t.Fatal(err)
			}
			if tc.interceptor {
				client = client.WithRequestInterceptor(func(context.Context, *http.Request) error { return errTest })
			}
			if tc.signing {
				client.credentials = nil
			}
			got, err := client.RawJSONRequest(t.Context(), http.MethodPut, tc.path, []byte(tc.body))
			if tc.wantError == "" {
				if err != nil || string(got) != tc.response {
					t.Fatalf("got %s, %v, want %s and no error", got, err, tc.response)
				}
				if tc.response == "" && got != nil {
					t.Error("empty response is not nil")
				}
			} else if err == nil || !strings.Contains(err.Error(), tc.wantError) {
				t.Fatalf("got error %v, want %q", err, tc.wantError)
			}
			if tc.wantCause != nil && !errors.Is(err, tc.wantCause) {
				t.Errorf("got error %v, want cause %v", err, tc.wantCause)
			}
			if tc.status >= http.StatusBadRequest {
				var apiErr *APIError
				if !errors.As(err, &apiErr) || apiErr.StatusCode != tc.status {
					t.Errorf("structured API error lost: %v", err)
				}
			}
			if sent != tc.wantSent {
				t.Errorf("request sent = %v, want %v", sent, tc.wantSent)
			}
			if sent && !tc.transport && !body.closed {
				t.Error("response body not closed")
			}
		})
	}
}

func TestRawJSONRequestCancelled(t *testing.T) {
	api := newFakeAPI(t, testOldKey)
	client := newTestClient(t, api, credentials.NewStaticCredentials(testOldKey, testOldSecret))
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := client.RawJSONRequest(ctx, http.MethodGet, "/quota", nil); !errors.Is(err, context.Canceled) {
		t.Fatalf("got error %v, want cancellation", err)
	}
	if len(api.received()) != 0 {
		t.Error("cancelled request reached API")
	}
}

type rawJSONResponseBody struct {
	io.Reader
	closed bool
}

func (b *rawJSONResponseBody) Close() error {
	b.closed = true
	return nil
}
