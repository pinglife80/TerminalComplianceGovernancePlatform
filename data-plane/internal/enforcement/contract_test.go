package enforcement_test

import (
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/tcgp/data-plane/internal/enforcement"
)

const (
	commandEventContract = "../../../contracts/events/action.command.v1.json"
	enforcementProto     = "../../../contracts/proto/tcgp/enforcement/v1/enforcement.proto"
)

func readFile(t *testing.T, path string) []byte {
	t.Helper()
	data, err := os.ReadFile(filepath.Clean(path))
	if err != nil {
		t.Fatalf("read %s: %v", path, err)
	}
	return data
}

func readJSONObject(t *testing.T, path string) map[string]any {
	t.Helper()
	var document map[string]any
	if err := json.Unmarshal(readFile(t, path), &document); err != nil {
		t.Fatalf("parse %s: %v", path, err)
	}
	return document
}

func objectField(t *testing.T, parent map[string]any, key string) map[string]any {
	t.Helper()
	value, ok := parent[key].(map[string]any)
	if !ok {
		t.Fatalf("field %s is not an object", key)
	}
	return value
}

func stringList(t *testing.T, parent map[string]any, key string) []string {
	t.Helper()
	raw, ok := parent[key].([]any)
	if !ok {
		t.Fatalf("field %s is not an array", key)
	}
	values := make([]string, 0, len(raw))
	for _, item := range raw {
		value, ok := item.(string)
		if !ok {
			t.Fatalf("field %s contains non-string value %v", key, item)
		}
		values = append(values, value)
	}
	return values
}

// TestCommandEventMatchesContract 校验 action.command.v1 的请求字段与枚举
// 与 contracts/ 下的 JSON Schema 保持一致。
func TestCommandEventMatchesContract(t *testing.T) {
	schema := readJSONObject(t, commandEventContract)
	properties := objectField(t, schema, "properties")

	if specVersion := objectField(t, properties, "specversion")["const"]; specVersion != "1.0" {
		t.Fatalf("contract specversion = %v, want 1.0", specVersion)
	}
	eventType, ok := objectField(t, properties, "type")["const"].(string)
	if !ok {
		t.Fatal("contract type const is missing")
	}
	if eventType != enforcement.CommandEventType {
		t.Fatalf("event type = %s, want %s", enforcement.CommandEventType, eventType)
	}

	required := stringList(t, schema, "required")
	action := baseAction()
	action.CommandID = enforcement.CommandID(action.DeviceIDHash, action.ActionType, action.Target, action.RuleVersion)
	action.IdempotencyKey = "idem-1"

	encoded, err := json.Marshal(enforcement.NewCommandEvent(action, "00-trace-01"))
	if err != nil {
		t.Fatalf("marshal event: %v", err)
	}
	var event map[string]any
	if err := json.Unmarshal(encoded, &event); err != nil {
		t.Fatalf("unmarshal event: %v", err)
	}

	for _, field := range required {
		if _, exists := event[field]; !exists {
			t.Fatalf("event missing required field %s", field)
		}
	}
	if event["specversion"] != "1.0" || event["type"] != eventType {
		t.Fatalf("unexpected envelope: %+v", event)
	}
	if event["source"] != "region/region-local/enforcement" {
		t.Fatalf("unexpected source: %v", event["source"])
	}
	if _, err := time.Parse(time.RFC3339, event["time"].(string)); err != nil {
		t.Fatalf("time is not RFC3339: %v", event["time"])
	}

	dataSchema := objectField(t, properties, "data")
	dataProperties := objectField(t, dataSchema, "properties")
	data, ok := event["data"].(map[string]any)
	if !ok {
		t.Fatal("event data is not an object")
	}
	for _, field := range stringList(t, dataSchema, "required") {
		if _, exists := data[field]; !exists {
			t.Fatalf("event data missing required field %s", field)
		}
	}
	contractActions := stringList(t, dataProperties["action_type"].(map[string]any), "enum")
	if len(contractActions) != len(enforcement.SupportedActionTypes) {
		t.Fatalf("action enum = %v, want %v", contractActions, enforcement.SupportedActionTypes)
	}
	for index, name := range contractActions {
		if enforcement.ActionType(name) != enforcement.SupportedActionTypes[index] {
			t.Fatalf("action enum[%d] = %s, want %s", index, name, enforcement.SupportedActionTypes[index])
		}
	}
	if data["command_id"] != event["id"] || event["subject"] != data["command_id"] {
		t.Fatalf("command id must be used as event id and subject: %+v", event)
	}
}

// TestProtoActionTypesMatch 校验 proto 动作枚举与消息字段同适配器模型一致。
func TestProtoActionTypesMatch(t *testing.T) {
	text := string(readFile(t, enforcementProto))
	enumBlock := regexp.MustCompile(`(?s)enum ActionType \{(.*?)\}`).FindStringSubmatch(text)
	if enumBlock == nil {
		t.Fatal("ActionType enum not found in proto")
	}
	values := regexp.MustCompile(`ACTION_TYPE_(\w+) = \d+;`).FindAllStringSubmatch(enumBlock[1], -1)
	protoActions := make([]string, 0, len(values))
	for _, value := range values {
		if value[1] == "UNSPECIFIED" {
			continue
		}
		protoActions = append(protoActions, value[1])
	}
	sort.Strings(protoActions)

	adapterActions := make([]string, 0, len(enforcement.SupportedActionTypes))
	for _, action := range enforcement.SupportedActionTypes {
		adapterActions = append(adapterActions, string(action))
	}
	sort.Strings(adapterActions)
	if strings.Join(protoActions, ",") != strings.Join(adapterActions, ",") {
		t.Fatalf("proto actions = %v, adapter actions = %v", protoActions, adapterActions)
	}

	requestBlock := regexp.MustCompile(`(?s)message SubmitActionRequest \{(.*?)\}`).FindStringSubmatch(text)
	if requestBlock == nil {
		t.Fatal("SubmitActionRequest message not found in proto")
	}
	for _, field := range []string{
		"tenant_id", "region_id", "device_id_hash", "action_type", "target", "rule_version", "idempotency_key",
	} {
		if !regexp.MustCompile(`\b` + field + `\s*=\s*\d+;`).MatchString(requestBlock[1]) {
			t.Fatalf("proto SubmitActionRequest missing field %s", field)
		}
	}
}
