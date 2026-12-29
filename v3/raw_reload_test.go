package v3

import (
	"log/slog"
	"net/http"
	"strings"
	"testing"
)

func TestRawJSONRequestReloadsCredentials(t *testing.T) {
	for _, debugLogs := range []bool{false, true} {
		name := "without logs"
		if debugLogs {
			name = "with debug logs"
		}
		t.Run(name, func(t *testing.T) {
			api := newFakeAPI(t, testNewKey)
			source := newRotatingSource(testOldKey, testOldSecret)
			client := newTestClient(t, api, newReloadableTestCredentials(t, source))
			if debugLogs {
				client = client.WithLogHandler(slog.NewTextHandler(&strings.Builder{}, &slog.HandlerOptions{Level: slog.LevelDebug}))
			}
			source.set(testNewKey, testNewSecret)
			const body = `{"kafka-settings":{"group_initial_rebalance_delay_ms":0}}`
			if _, err := client.RawJSONRequest(t.Context(), http.MethodPut, "/dbaas-kafka/repro", []byte(body)); err != nil {
				t.Fatal(err)
			}
			requests := api.received()
			checkKeys(t, requests, testOldKey, testNewKey)
			for _, request := range requests {
				if request.body != body || request.method != http.MethodPut || request.path != "/dbaas-kafka/repro" {
					t.Errorf("request changed during credential reload: %+v", request)
				}
			}
		})
	}
}
