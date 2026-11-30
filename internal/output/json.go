// Package output renders the CLI's public text and JSON surfaces.
package output

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
)

// SchemaVersion is the A8 version of every --json envelope. Changing it is a
// breaking change to the CLI surface.
const SchemaVersion = 1

// Header is the part every --json envelope shares, in the order it is printed.
type Header struct {
	Schema  int    `json:"schema"`
	Command string `json:"command"`
	OK      bool   `json:"ok"`
}

// Finding is the A8 finding shape: a stable code, a message and the fix.
type Finding struct {
	Code    string `json:"code"`
	Message string `json:"message"`
	Fix     string `json:"fix"`
}

// Field is one payload member of an envelope. Value is marshalled with
// encoding/json; pass a json.RawMessage to preserve already-rendered bytes.
// Fields are written in the order supplied, so a verb owns its field order.
type Field struct {
	Name  string
	Value any
}

var reserved = map[string]bool{"schema": true, "command": true, "ok": true, "error": true}

// BuildEnvelope renders one schema:1 envelope: schema, command and ok first,
// then the payload fields in the caller's order, then the finding (if any).
// It is the single place that decides what "versioned envelope" means; no
// byte of an existing verb's output is changed by adding it.
func BuildEnvelope(command string, ok bool, finding any, payload ...Field) ([]byte, error) {
	if command == "" {
		return nil, fmt.Errorf("build envelope: empty command")
	}
	var buf bytes.Buffer
	buf.WriteByte('{')
	write := func(name string, value any) error {
		b, err := json.Marshal(value)
		if err != nil {
			return fmt.Errorf("build envelope %s field %q: %w", command, name, err)
		}
		if buf.Len() > 1 {
			buf.WriteByte(',')
		}
		key, err := json.Marshal(name)
		if err != nil {
			return fmt.Errorf("build envelope %s field %q: %w", command, name, err)
		}
		buf.Write(key)
		buf.WriteByte(':')
		buf.Write(b)
		return nil
	}
	if err := write("schema", SchemaVersion); err != nil {
		return nil, err
	}
	if err := write("command", command); err != nil {
		return nil, err
	}
	if err := write("ok", ok); err != nil {
		return nil, err
	}
	for _, f := range payload {
		if f.Name == "" || reserved[f.Name] {
			return nil, fmt.Errorf("build envelope %s: invalid payload field %q", command, f.Name)
		}
		if err := write(f.Name, f.Value); err != nil {
			return nil, err
		}
	}
	if finding != nil {
		if err := write("error", finding); err != nil {
			return nil, err
		}
	}
	buf.WriteByte('}')
	return buf.Bytes(), nil
}

// DecodeEnvelope parses one JSON object and checks the shared header. It
// returns the whole object as raw fields so a caller can inspect a verb's
// payload without knowing its shape. Trailing objects are rejected: a JSON
// consumer must see exactly one envelope on stdout.
func DecodeEnvelope(data []byte) (Header, map[string]json.RawMessage, error) {
	var fields map[string]json.RawMessage
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.UseNumber()
	if err := dec.Decode(&fields); err != nil {
		return Header{}, nil, fmt.Errorf("decode envelope: %w", err)
	}
	var extra json.RawMessage
	if err := dec.Decode(&extra); err != io.EOF {
		if err == nil {
			return Header{}, nil, fmt.Errorf("decode envelope: more than one JSON value")
		}
		return Header{}, nil, fmt.Errorf("decode envelope: trailing bytes: %w", err)
	}
	if fields == nil {
		return Header{}, nil, fmt.Errorf("decode envelope: not an object")
	}
	var h Header
	if err := json.Unmarshal(fields["schema"], &h.Schema); err != nil || h.Schema != SchemaVersion {
		return Header{}, nil, fmt.Errorf("decode envelope: schema = %s, want %d", fields["schema"], SchemaVersion)
	}
	if err := json.Unmarshal(fields["command"], &h.Command); err != nil || h.Command == "" {
		return Header{}, nil, fmt.Errorf("decode envelope: command = %s, want a non-empty string", fields["command"])
	}
	if err := json.Unmarshal(fields["ok"], &h.OK); err != nil {
		return Header{}, nil, fmt.Errorf("decode envelope: ok = %s, want a boolean", fields["ok"])
	}
	return h, fields, nil
}

// CheckEnvelope asserts that data is one schema:1 envelope for command.
func CheckEnvelope(data []byte, command string) error {
	h, _, err := DecodeEnvelope(data)
	if err != nil {
		return err
	}
	if h.Command != command {
		return fmt.Errorf("envelope command = %q, want %q", h.Command, command)
	}
	return nil
}

// ValidateFinding checks the A8 error shape: code, message and fix are all
// non-empty strings. Verbs that report findings in an array do not have an
// "error" member and are unaffected.
func ValidateFinding(raw json.RawMessage) error {
	var f Finding
	if err := json.Unmarshal(raw, &f); err != nil {
		return fmt.Errorf("finding is not an object: %w", err)
	}
	if f.Code == "" || f.Message == "" || f.Fix == "" {
		return fmt.Errorf("finding = %s, want non-empty code, message and fix", raw)
	}
	return nil
}

// Fields returns the object's non-header members in the order they were
// printed. Replaying them through BuildEnvelope must reproduce the original
// bytes, which is what makes BuildEnvelope a drop-in for existing verbs.
func Fields(data []byte) ([]Field, error) {
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.UseNumber()
	tok, err := dec.Token()
	if err != nil {
		return nil, fmt.Errorf("envelope fields: %w", err)
	}
	if d, ok := tok.(json.Delim); !ok || d != '{' {
		return nil, fmt.Errorf("envelope fields: not an object")
	}
	out := make([]Field, 0)
	for dec.More() {
		tok, err := dec.Token()
		if err != nil {
			return nil, fmt.Errorf("envelope fields: %w", err)
		}
		name, ok := tok.(string)
		if !ok {
			return nil, fmt.Errorf("envelope fields: key %v is not a string", tok)
		}
		var value json.RawMessage
		if err := dec.Decode(&value); err != nil {
			return nil, fmt.Errorf("envelope field %q: %w", name, err)
		}
		if name == "schema" || name == "command" || name == "ok" {
			continue
		}
		out = append(out, Field{Name: name, Value: value})
	}
	return out, nil
}
