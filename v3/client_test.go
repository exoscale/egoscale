package v3

import (
	"bytes"
	"context"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/exoscale/egoscale/v3/credentials"
)

func TestWithLogHandlerDoesNotLeakToOriginal(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"quotas":[]}`))
	}))
	defer srv.Close()

	client, err := NewClient(credentials.NewStaticCredentials("EXOxxx", "secret"),
		ClientOptWithEndpoint(Endpoint(srv.URL)))
	if err != nil {
		t.Fatal(err)
	}

	var logs bytes.Buffer
	_ = client.WithLogHandler(slog.NewTextHandler(&logs, &slog.HandlerOptions{Level: slog.LevelDebug}))

	if _, err := client.ListQuotas(t.Context()); err != nil {
		t.Fatal(err)
	}
	if logs.Len() > 0 {
		t.Errorf("original client logged through the clone's handler:\n%s", logs.String())
	}
}

type quotaRoundTripperFunc func(*http.Request) (*http.Response, error)

func (f quotaRoundTripperFunc) RoundTrip(req *http.Request) (*http.Response, error) {
	return f(req)
}

func TestWithRequestInterceptorKeepsDerivedClientsIndependent(t *testing.T) {
	const header = "X-Interceptor"
	var observed string
	transport := quotaRoundTripperFunc(func(req *http.Request) (*http.Response, error) {
		observed = req.Header.Get(header)
		return &http.Response{
			StatusCode: http.StatusOK,
			Header:     http.Header{"Content-Type": {"application/json"}},
			Body:       io.NopCloser(strings.NewReader(`{"quotas":[]}`)),
		}, nil
	})
	base, err := NewClient(credentials.NewStaticCredentials("EXOxxx", "secret"),
		ClientOptWithHTTPClient(&http.Client{Transport: transport}))
	if err != nil {
		t.Fatal(err)
	}

	mark := func(value string) RequestInterceptorFn {
		return func(_ context.Context, req *http.Request) error {
			req.Header.Set(header, value)
			return nil
		}
	}

	// Leave room for an append to reuse the backing array.
	base.requestInterceptors = make([]RequestInterceptorFn, 1, 2)
	base.requestInterceptors[0] = mark("base")

	first := base.WithRequestInterceptor(mark("first"))
	second := base.WithRequestInterceptor(mark("second"))

	for _, tc := range []struct {
		client *Client
		want   string
	}{
		{first, "first"},
		{second, "second"},
		{base, "base"},
	} {
		if _, err := tc.client.ListQuotas(t.Context()); err != nil {
			t.Fatal(err)
		}
		if observed != tc.want {
			t.Errorf("request header %s = %q, want %q", header, observed, tc.want)
		}
	}
}
