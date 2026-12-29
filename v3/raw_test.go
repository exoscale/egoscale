package v3

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/exoscale/egoscale/v3/credentials"
)

func TestRawJSONRequestKafkaSettings(t *testing.T) {
	const settings = `{"ip-filter":[],"kafka-settings":{"auto_create_topics_enable":false,"group_initial_rebalance_delay_ms":0},"kafka-connect-settings":{"producer_linger_ms":0},"kafka-rest-settings":{"producer_linger_ms":0},"schema-registry-settings":{"leader_eligibility":false}}`
	const operation = `{"id":"upgrade","state":"success"}`
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v2/dbaas-kafka/repro" || r.URL.RawQuery != "filter=a%2Fb" {
			t.Errorf("unexpected URL: %s", r.URL)
		}
		if key, _ := signedAPIKey(r); key != testAPIKey {
			t.Errorf("request not signed with configured credentials: %q", key)
		}
		if !strings.HasPrefix(r.UserAgent(), "raw-test ") || r.Header.Get("X-Test") != "intercepted" {
			t.Error("configured user agent or interceptor missing")
		}
		body, err := io.ReadAll(r.Body)
		if err != nil {
			t.Error(err)
		}
		w.Header().Set("Content-Type", "application/json")
		switch r.Method {
		case http.MethodPut:
			if string(body) != settings || r.Header.Get("Content-Type") != "application/json" {
				t.Errorf("request body = %s, want %s", body, settings)
			}
			_, _ = io.WriteString(w, operation)
		case http.MethodGet:
			if len(body) != 0 || r.Header.Get("Content-Type") != "" {
				t.Error("body or content type added to GET request")
			}
			_, _ = io.WriteString(w, settings)
		default:
			t.Errorf("unexpected method: %s", r.Method)
		}
	}))
	defer server.Close()
	client, err := NewClient(credentials.NewStaticCredentials(testAPIKey, testAPISecret),
		ClientOptWithEndpoint(Endpoint(server.URL+"/v2")),
		ClientOptWithHTTPClient(server.Client()),
		ClientOptWithUserAgent("raw-test"),
		ClientOptWithRequestInterceptors(func(_ context.Context, r *http.Request) error {
			r.Header.Set("X-Test", "intercepted")
			return nil
		}))
	if err != nil {
		t.Fatal(err)
	}
	reply, err := client.RawJSONRequest(t.Context(), http.MethodPut, "/dbaas-kafka/repro?filter=a%2Fb", json.RawMessage(settings))
	if err != nil {
		t.Fatal(err)
	}
	var op Operation
	if err := json.Unmarshal(reply, &op); err != nil {
		t.Fatal(err)
	}
	if _, err := client.Wait(t.Context(), &op, OperationStateSuccess); err != nil {
		t.Fatal(err)
	}
	body, err := client.RawJSONRequest(t.Context(), http.MethodGet, "/dbaas-kafka/repro?filter=a%2Fb", nil)
	if err != nil {
		t.Fatal(err)
	}
	if string(body) != settings {
		t.Errorf("response body = %s, want %s", body, settings)
	}
}
