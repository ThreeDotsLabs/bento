package settingsback

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
)

func ReadJSON(b []byte, keys []string) (Values, error) {
	out := Values{}
	if len(bytes.TrimSpace(b)) == 0 {
		return out, nil
	}
	var m map[string]json.RawMessage
	if err := json.Unmarshal(b, &m); err != nil {
		return nil, fmt.Errorf("it isn't a JSON object: %w", err)
	}
	for _, k := range keys {
		raw, ok := m[k]
		if !ok {
			continue
		}
		var c bytes.Buffer
		if err := json.Compact(&c, raw); err != nil {
			return nil, fmt.Errorf("%s: %w", k, err)
		}
		out[k] = c.String()
	}
	return out, nil
}

type jsonField struct {
	key string
	raw json.RawMessage
}

func SetJSON(b []byte, changes []Change) ([]byte, error) {
	fields, err := jsonFields(b)
	if err != nil {
		return nil, err
	}
	for _, c := range changes {
		i := fieldIndex(fields, c.Key)
		switch {
		case c.Remove && i >= 0:
			fields = append(fields[:i], fields[i+1:]...)
		case c.Remove:
		case !json.Valid([]byte(c.Value)):
			return nil, fmt.Errorf("%s: %q isn't a JSON value", c.Key, c.Value)
		case i >= 0:
			fields[i].raw = json.RawMessage(c.Value)
		default:
			fields = append(fields, jsonField{c.Key, json.RawMessage(c.Value)})
		}
	}
	var out bytes.Buffer
	out.WriteString("{")
	for i, f := range fields {
		if i > 0 {
			out.WriteString(",")
		}
		key, _ := json.Marshal(f.key)
		out.WriteString("\n  ")
		out.Write(key)
		out.WriteString(": ")
		if err := json.Indent(&out, f.raw, "  ", "  "); err != nil {
			return nil, fmt.Errorf("%s: %w", f.key, err)
		}
	}
	if len(fields) > 0 {
		out.WriteString("\n")
	}
	out.WriteString("}")
	if bytes.HasSuffix(b, []byte("\n")) {
		out.WriteString("\n")
	}
	return out.Bytes(), nil
}

func fieldIndex(fields []jsonField, key string) int {
	for i, f := range fields {
		if f.key == key {
			return i
		}
	}
	return -1
}

func jsonFields(b []byte) ([]jsonField, error) {
	if len(bytes.TrimSpace(b)) == 0 {
		return nil, nil
	}
	dec := json.NewDecoder(bytes.NewReader(b))
	if t, err := dec.Token(); err != nil || t != json.Delim('{') {
		return nil, errors.New("it isn't a JSON object")
	}
	var fields []jsonField
	for dec.More() {
		t, err := dec.Token()
		if err != nil {
			return nil, fmt.Errorf("it isn't whole JSON: %w", err)
		}
		key, _ := t.(string)
		var raw json.RawMessage
		if err := dec.Decode(&raw); err != nil {
			return nil, fmt.Errorf("%s: %w", key, err)
		}
		if i := fieldIndex(fields, key); i >= 0 {
			fields = append(fields[:i], fields[i+1:]...)
		}
		fields = append(fields, jsonField{key, raw})
	}
	if t, err := dec.Token(); err != nil || t != json.Delim('}') {
		return nil, errors.New("it isn't whole JSON")
	}
	if _, err := dec.Token(); !errors.Is(err, io.EOF) {
		return nil, errors.New("there is more after its object")
	}
	return fields, nil
}
