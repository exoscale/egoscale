package v3

import (
	"encoding/json"
	"reflect"
	"testing"
)

func kafkaJSONEqual(t *testing.T, want string, value any) {
	t.Helper()
	body, err := json.Marshal(value)
	if err != nil {
		t.Fatal(err)
	}
	var expected, actual any
	if err := json.Unmarshal([]byte(want), &expected); err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(body, &actual); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(expected, actual) {
		t.Errorf("JSON = %s, want %s", body, want)
	}
}

func TestKafkaJSONSettingsRoundTrip(t *testing.T) {
	for _, tc := range []struct {
		name  string
		value any
		body  string
	}{
		{"broker", &JSONSchemaKafka{}, `{"auto_create_topics_enable":false,"group_initial_rebalance_delay_ms":0,"future_setting":0}`},
		{"connect", &JSONSchemaKafkaConnect{}, `{"producer_linger_ms":0,"future_setting":{"enabled":false}}`},
		{"rest", &JSONSchemaKafkaRest{}, `{"producer_linger_ms":0,"consumer_enable_auto_commit":false}`},
		{"registry", &JSONSchemaSchemaRegistry{}, `{"leader_eligibility":false,"future_setting":0}`},
		{"nested", &JSONSchemaKafka{}, `{"log-cleanup-and-compaction":{"future_setting":0}}`},
		{"schema", &GetDBAASSettingsKafkaResponseSettingsKafka{}, `{"type":"object","properties":{},"required":["future_setting"],"additionalProperties":false}`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if err := json.Unmarshal([]byte(tc.body), tc.value); err != nil {
				t.Fatal(err)
			}
			kafkaJSONEqual(t, tc.body, tc.value)
		})
	}
}

func TestKafkaJSONUpdateFilter(t *testing.T) {
	for _, tc := range []struct {
		name string
		ips  []string
		body string
	}{
		{"unchanged", nil, `{"version":"4.3"}`},
		{"clear", []string{}, `{"ip-filter":[],"version":"4.3"}`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			kafkaJSONEqual(t, tc.body, UpdateDBAASServiceKafkaRequest{Version: "4.3", IPFilter: tc.ips})
		})
	}
}

func TestKafkaJSONSettingsTypedEdits(t *testing.T) {
	var settings JSONSchemaKafka
	if err := json.Unmarshal([]byte(`{"group_initial_rebalance_delay_ms":10,"future_setting":7}`), &settings); err != nil {
		t.Fatal(err)
	}
	settings.GroupInitialRebalanceDelayMS = 0
	kafkaJSONEqual(t, `{"group_initial_rebalance_delay_ms":0,"future_setting":7}`, settings)
	copy := settings
	if err := json.Unmarshal([]byte(`{"future_setting":8}`), &copy); err != nil {
		t.Fatal(err)
	}
	kafkaJSONEqual(t, `{"group_initial_rebalance_delay_ms":0,"future_setting":7}`, settings)
}
