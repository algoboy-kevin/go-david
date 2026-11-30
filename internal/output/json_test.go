package output

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestBuildEnvelopeHeaderAndOrder(t *testing.T) {
	tests := []struct {
		name    string
		command string
		ok      bool
		finding any
		fields  []Field
		want    string
	}{
		{
			name: "success with payload", command: "list", ok: true,
			fields: []Field{
				{Name: "kind", Value: json.RawMessage(`"R"`)},
				{Name: "count", Value: json.RawMessage(`1`)},
			},
			want: `{"schema":1,"command":"list","ok":true,"kind":"R","count":1}`,
		},
		{
			name: "finding", command: "show", ok: false,
			finding: Finding{Code: "unresolved_ref", Message: "no such item", Fix: "run david list"},
			want:    `{"schema":1,"command":"show","ok":false,"error":{"code":"unresolved_ref","message":"no such item","fix":"run david list"}}`,
		},
		{
			name: "no payload", command: "check", ok: true,
			want: `{"schema":1,"command":"check","ok":true}`,
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got, err := BuildEnvelope(tc.command, tc.ok, tc.finding, tc.fields...)
			if err != nil {
				t.Fatalf("BuildEnvelope: %v", err)
			}
			if string(got) != tc.want {
				t.Errorf("BuildEnvelope = %s, want %s", got, tc.want)
			}
			if err := CheckEnvelope(got, tc.command); err != nil {
				t.Errorf("CheckEnvelope(%s): %v", got, err)
			}
		})
	}
}

func TestBuildEnvelopeIsDeterministic(t *testing.T) {
	fields := make([]Field, 0, 32)
	for i := 0; i < 32; i++ {
		fields = append(fields, Field{Name: string(rune('a' + i)), Value: json.RawMessage(`1`)})
	}
	first, err := BuildEnvelope("graph", true, nil, fields...)
	if err != nil {
		t.Fatalf("BuildEnvelope: %v", err)
	}
	for i := 0; i < 10; i++ {
		again, err := BuildEnvelope("graph", true, nil, fields...)
		if err != nil {
			t.Fatalf("BuildEnvelope: %v", err)
		}
		if string(again) != string(first) {
			t.Fatalf("build %d = %s, want byte-identical %s", i, again, first)
		}
	}
}

func TestBuildEnvelopeRejectsReservedNames(t *testing.T) {
	for _, name := range []string{"schema", "command", "ok", "error", ""} {
		_, err := BuildEnvelope("list", true, nil, Field{Name: name, Value: json.RawMessage(`1`)})
		if err == nil {
			t.Errorf("BuildEnvelope accepted reserved payload field %q", name)
		}
	}
	if _, err := BuildEnvelope("", true, nil); err == nil {
		t.Error("BuildEnvelope accepted an empty command")
	}
}

func TestDecodeEnvelopeRejectsBadHeaders(t *testing.T) {
	tests := []struct {
		name string
		data string
	}{
		{"schema version", `{"schema":2,"command":"list","ok":true}`},
		{"missing schema", `{"command":"list","ok":true}`},
		{"missing command", `{"schema":1,"ok":true}`},
		{"missing ok", `{"schema":1,"command":"list"}`},
		{"ok as string", `{"schema":1,"command":"list","ok":"true"}`},
		{"array", `[{"schema":1,"command":"list","ok":true}]`},
		{"trailing object", `{"schema":1,"command":"list","ok":true}{"schema":1}`},
		{"invalid json", `{"schema":1,`},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if err := CheckEnvelope([]byte(tc.data), "list"); err == nil {
				t.Errorf("CheckEnvelope(%s) = nil, want an error", tc.data)
			}
		})
	}
	if err := CheckEnvelope([]byte(`{"schema":1,"command":"show","ok":true}`), "list"); err == nil {
		t.Error("CheckEnvelope accepted the wrong command")
	}
}

func TestValidateFinding(t *testing.T) {
	if err := ValidateFinding(json.RawMessage(`{"code":"unresolved_ref","message":"no such item","fix":"run david list"}`)); err != nil {
		t.Errorf("valid finding: %v", err)
	}
	for _, raw := range []string{
		`{"code":"","message":"m","fix":"f"}`,
		`{"code":"c","message":"","fix":"f"}`,
		`{"code":"c","message":"m","fix":""}`,
		`[]`,
	} {
		if err := ValidateFinding(json.RawMessage(raw)); err == nil {
			t.Errorf("ValidateFinding(%s) = nil, want an error", raw)
		}
	}
}

// TestFieldsRoundTrip is the drop-in proof: any current envelope can be split
// into its ordered payload and rebuilt byte for byte by the shared builder.
func TestFieldsRoundTrip(t *testing.T) {
	originals := []string{
		`{"schema":1,"command":"check","ok":true,"errors":0,"warnings":0,"findings":[]}`,
		`{"schema":1,"command":"list","ok":true,"kind":"R","count":0,"items":[],"project":null}`,
		`{"schema":1,"command":"show","ok":false,"error":{"code":"unresolved_ref","message":"no such item","fix":"run david list"}}`,
		`{"schema":1,"command":"next","ok":true,"limit":1,"count":1,"actions":[{"action":"done","read":[]}],"action":"done","read":[]}`,
	}
	for _, original := range originals {
		t.Run(strings.Split(original, ",")[1], func(t *testing.T) {
			fields, err := Fields([]byte(original))
			if err != nil {
				t.Fatalf("Fields: %v", err)
			}
			h, _, err := DecodeEnvelope([]byte(original))
			if err != nil {
				t.Fatalf("DecodeEnvelope: %v", err)
			}
			var finding any
			for _, f := range fields {
				if f.Name == "error" {
					finding = f.Value
				}
			}
			payload := make([]Field, 0, len(fields))
			for _, f := range fields {
				if f.Name != "error" {
					payload = append(payload, f)
				}
			}
			got, err := BuildEnvelope(h.Command, h.OK, finding, payload...)
			if err != nil {
				t.Fatalf("BuildEnvelope: %v", err)
			}
			if string(got) != original {
				t.Errorf("round trip = %s, want %s", got, original)
			}
		})
	}
}

// TestLegacySortedEnvelopesDecodes documents a known deviation: list and graph
// render their envelopes from a map, so schema/command/ok are not first. They
// still pass the shared header check, but replaying their bytes through
// BuildEnvelope would reorder fields and break their recorded golden bytes.
func TestLegacySortedEnvelopesDecodes(t *testing.T) {
	legacy := []struct {
		command string
		data    string
	}{
		{"list", `{"command":"list","count":0,"items":[],"kind":"","ok":true,"project":null,"schema":1}`},
		{"graph", `{"command":"graph","critical_path":[],"edges":[],"nodes":[],"ok":true,"schema":1}`},
	}
	for _, tc := range legacy {
		if err := CheckEnvelope([]byte(tc.data), tc.command); err != nil {
			t.Errorf("legacy envelope %s: %v", tc.data, err)
		}
	}
}
