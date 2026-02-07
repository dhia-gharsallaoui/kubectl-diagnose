package output

import (
	"bytes"
	"encoding/json"
	"testing"
)

func TestJSONFormatter_Format(t *testing.T) {
	f := NewJSONFormatter(false)
	var buf bytes.Buffer

	err := f.Format(&buf, sampleResult())
	if err != nil {
		t.Fatalf("Format() error: %v", err)
	}

	// Verify valid JSON
	var parsed map[string]interface{}
	if err := json.Unmarshal(buf.Bytes(), &parsed); err != nil {
		t.Fatalf("invalid JSON output: %v", err)
	}

	// Check key fields
	if parsed["signal_count"].(float64) != 15 {
		t.Errorf("signal_count = %v; want 15", parsed["signal_count"])
	}

	hypotheses, ok := parsed["hypotheses"].([]interface{})
	if !ok {
		t.Fatal("expected hypotheses array")
	}
	if len(hypotheses) != 3 {
		t.Errorf("expected 3 hypotheses; got %d", len(hypotheses))
	}

	first := hypotheses[0].(map[string]interface{})
	if first["id"] != "cpu-throttling" {
		t.Errorf("first hypothesis id = %v; want cpu-throttling", first["id"])
	}
	if first["classification"] != "primary" {
		t.Errorf("first classification = %v; want primary", first["classification"])
	}
}

func TestJSONFormatter_Roundtrip(t *testing.T) {
	f := NewJSONFormatter(true)
	var buf bytes.Buffer

	err := f.Format(&buf, sampleResult())
	if err != nil {
		t.Fatalf("Format() error: %v", err)
	}

	// Unmarshal back to struct
	var jr jsonResult
	if err := json.Unmarshal(buf.Bytes(), &jr); err != nil {
		t.Fatalf("Unmarshal error: %v", err)
	}

	if jr.Target.Name != "web-abc" {
		t.Errorf("target name = %q; want web-abc", jr.Target.Name)
	}
	if jr.SignalCount != 15 {
		t.Errorf("signal count = %d; want 15", jr.SignalCount)
	}
	if len(jr.Hypotheses) != 3 {
		t.Errorf("hypotheses count = %d; want 3", len(jr.Hypotheses))
	}
	if jr.Hypotheses[0].ID != "cpu-throttling" {
		t.Errorf("first hypothesis = %q; want cpu-throttling", jr.Hypotheses[0].ID)
	}
	if len(jr.Hypotheses[0].Findings) != 2 {
		t.Errorf("findings count = %d; want 2", len(jr.Hypotheses[0].Findings))
	}
	if len(jr.Hypotheses[0].Remediations) != 1 {
		t.Errorf("remediations count = %d; want 1", len(jr.Hypotheses[0].Remediations))
	}
}
