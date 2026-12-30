package v3

import (
	"encoding/json"
	"testing"
)

func TestKafkaJSONPresenceBoundaries(t *testing.T) {
	for _, body := range []string{
		`{}`, `{"ip-filter":null}`, `{"ip-filter":[]}`,
		`{"kafka-settings":null}`, `{"kafka-settings":{}}`,
		`{"kafka-settings":{"group_initial_rebalance_delay_ms":null}}`,
		`{"kafka-settings":{"future_setting":9223372036854775807}}`,
	} {
		t.Run(body, func(t *testing.T) {
			var request UpdateDBAASServiceKafkaRequest
			if err := json.Unmarshal([]byte(body), &request); err != nil {
				t.Fatal(err)
			}
			kafkaJSONEqual(t, body, request)
		})
	}
}

func TestKafkaJSONDecodeErrors(t *testing.T) {
	for _, body := range []string{`{`, `[]`, `true`, `{"group_initial_rebalance_delay_ms":"invalid"}`} {
		var settings JSONSchemaKafka
		if err := json.Unmarshal([]byte(body), &settings); err == nil {
			t.Errorf("invalid settings accepted: %s", body)
		}
	}
}

func TestKafkaJSONNullKeepsExistingValue(t *testing.T) {
	var settings JSONSchemaKafka
	for _, body := range []string{`{"group_initial_rebalance_delay_ms":0}`, ` null `} {
		if err := json.Unmarshal([]byte(body), &settings); err != nil {
			t.Fatal(err)
		}
	}
	kafkaJSONEqual(t, `{"group_initial_rebalance_delay_ms":0}`, settings)
}
