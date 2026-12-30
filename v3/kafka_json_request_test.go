package v3

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/exoscale/egoscale/v3/credentials"
)

func TestKafkaJSONGeneratedMethods(t *testing.T) {
	const input = `{"kafka-settings":{"group_initial_rebalance_delay_ms":0,"future_setting":0},"ip-filter":[]}`
	var create CreateDBAASServiceKafkaRequest
	var update UpdateDBAASServiceKafkaRequest
	if err := json.Unmarshal([]byte(input), &create); err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal([]byte(input), &update); err != nil {
		t.Fatal(err)
	}
	create.Plan = "business-4"
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v2/dbaas-kafka/repro" {
			t.Errorf("unexpected path: %s", r.URL.Path)
		}
		w.Header().Set("Content-Type", "application/json")
		switch r.Method {
		case http.MethodPost, http.MethodPut:
			var body map[string]any
			if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
				t.Error(err)
			}
			delete(body, "plan")
			kafkaJSONEqual(t, input, body)
			fmt.Fprint(w, `{"state":"success"}`)
		case http.MethodGet:
			fmt.Fprint(w, input)
		default:
			t.Errorf("unexpected method: %s", r.Method)
		}
	}))
	defer server.Close()
	client, err := NewClient(credentials.NewStaticCredentials(testAPIKey, testAPISecret),
		ClientOptWithEndpoint(Endpoint(server.URL+"/v2")), ClientOptWithHTTPClient(server.Client()))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := client.CreateDBAASServiceKafka(t.Context(), "repro", create); err != nil {
		t.Fatal(err)
	}
	if _, err := client.UpdateDBAASServiceKafka(t.Context(), "repro", update); err != nil {
		t.Fatal(err)
	}
	service, err := client.GetDBAASServiceKafka(t.Context(), "repro")
	if err != nil {
		t.Fatal(err)
	}
	kafkaJSONEqual(t, `{"group_initial_rebalance_delay_ms":0,"future_setting":0}`, service.KafkaSettings)
}
