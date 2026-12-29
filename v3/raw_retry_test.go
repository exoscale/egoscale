package v3

import (
	"io"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"

	"github.com/exoscale/egoscale/v3/credentials"
	"github.com/hashicorp/go-retryablehttp"
)

func TestRawJSONRequestRetries(t *testing.T) {
	const body = `{"kafka-settings":{"group_initial_rebalance_delay_ms":0}}`
	var requests atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got, err := io.ReadAll(r.Body)
		if err != nil || string(got) != body {
			t.Errorf("request body = %s, %v, want %s", got, err, body)
		}
		if requests.Add(1) == 1 {
			w.WriteHeader(http.StatusServiceUnavailable)
		}
		_, _ = io.WriteString(w, `{"state":"success"}`)
	}))
	defer server.Close()
	retry := retryablehttp.NewClient()
	retry.RetryMax, retry.RetryWaitMin, retry.RetryWaitMax = 1, 0, 0
	retry.Logger = nil
	client, err := NewClient(credentials.NewStaticCredentials(testAPIKey, testAPISecret),
		ClientOptWithEndpoint(Endpoint(server.URL)), ClientOptWithHTTPClient(retry.StandardClient()))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := client.RawJSONRequest(t.Context(), http.MethodPut, "/dbaas-kafka/repro", []byte(body)); err != nil {
		t.Fatal(err)
	}
	if got := requests.Load(); got != 2 {
		t.Errorf("requests = %d, want 2", got)
	}
}
