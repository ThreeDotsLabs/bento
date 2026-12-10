package settingsback

import (
	"bytes"
	"encoding/json"
	"fmt"
	"regexp"
	"strings"

	"github.com/pelletier/go-toml/v2"
)

func ReadTOML(b []byte, keys []string) (Values, error) {
	out := Values{}
	var m map[string]any
	if err := toml.Unmarshal(b, &m); err != nil {
		return nil, fmt.Errorf("it isn't TOML: %w", err)
	}
	for _, k := range keys {
		v, ok := tomlAt(m, k)
		if !ok {
			continue
		}
		j, err := json.Marshal(v)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", k, err)
		}
		out[k] = string(j)
	}
	return out, nil
}

func tomlAt(m map[string]any, key string) (any, bool) {
	parts := strings.Split(key, ".")
	var cur any = m
	for _, p := range parts {
		t, ok := cur.(map[string]any)
		if !ok {
			return nil, false
		}
		if cur, ok = t[p]; !ok {
			return nil, false
		}
	}
	return cur, true
}

var (
	tomlHeader = regexp.MustCompile(`^\s*\[\s*([A-Za-z0-9_.\-]+)\s*\]\s*(#.*)?$`)
	tomlArray  = regexp.MustCompile(`^\s*\[\[`)
	tomlKey    = regexp.MustCompile(`^(\s*)([A-Za-z0-9_.\-]+)\s*=`)
)

func SetTOML(b []byte, changes []Change) ([]byte, error) {
	if len(changes) == 0 {
		return b, nil
	}
	var lines []string
	if len(b) > 0 {
		lines = strings.Split(string(b), "\n")
	}
	trailing := strings.HasSuffix(string(b), "\n")
	if trailing {
		lines = lines[:len(lines)-1]
	}
	for _, c := range changes {
		var value string
		if !c.Remove {
			v, err := tomlScalar(c.Value)
			if err != nil {
				return nil, fmt.Errorf("%s: %w", c.Key, err)
			}
			value = v
		}
		table, leaf := "", c.Key
		if i := strings.LastIndex(c.Key, "."); i >= 0 {
			table, leaf = c.Key[:i], c.Key[i+1:]
		}
		var err error
		if lines, err = setTOMLLine(lines, c.Key, table, leaf, value, c.Remove); err != nil {
			return nil, fmt.Errorf("%s: %w", c.Key, err)
		}
	}
	out := strings.Join(lines, "\n")
	if trailing || len(lines) > 0 {
		out += "\n"
	}
	return []byte(out), nil
}

func setTOMLLine(lines []string, key, table, leaf, value string, remove bool) ([]string, error) {
	cur, header, lastInTable, firstHeader := "", -1, -1, -1
	at := -1
	for i, l := range lines {
		if tomlArray.MatchString(l) {
			cur = "[["
			if firstHeader < 0 {
				firstHeader = i
			}
			continue
		}
		if m := tomlHeader.FindStringSubmatch(l); m != nil {
			cur = m[1]
			if firstHeader < 0 {
				firstHeader = i
			}
			if cur == table {
				header, lastInTable = i, i
			}
			continue
		}
		m := tomlKey.FindStringSubmatch(l)
		if m == nil {
			continue
		}
		if cur == table && table != "" {
			lastInTable = i
		}
		if (cur == table && m[2] == leaf) || (cur == "" && m[2] == key) {
			at = i
		}
	}
	if at >= 0 {
		l := lines[at]
		if strings.Contains(l, `"""`) || strings.Contains(l, `'''`) || strings.Count(l, "[") != strings.Count(l, "]") || strings.Count(l, "{") != strings.Count(l, "}") {
			return nil, fmt.Errorf("its line holds more than one line's value")
		}
		if remove {
			return append(lines[:at], lines[at+1:]...), nil
		}
		m := tomlKey.FindStringSubmatch(l)
		lines[at] = m[1] + m[2] + " = " + value
		return lines, nil
	}
	if remove {
		return lines, nil
	}
	switch {
	case table == "":
		line := leaf + " = " + value
		if firstHeader < 0 {
			return append(lines, line), nil
		}
		i := firstHeader
		for i > 0 && strings.TrimSpace(lines[i-1]) == "" {
			i--
		}
		return insertAt(lines, i, line), nil
	case header >= 0:
		return insertAt(lines, lastInTable+1, leaf+" = "+value), nil
	default:
		if len(lines) > 0 && strings.TrimSpace(lines[len(lines)-1]) != "" {
			lines = append(lines, "")
		}
		return append(lines, "["+table+"]", leaf+" = "+value), nil
	}
}

func insertAt(lines []string, i int, line string) []string {
	lines = append(lines, "")
	copy(lines[i+1:], lines[i:])
	lines[i] = line
	return lines
}

func tomlScalar(j string) (string, error) {
	var v any
	dec := json.NewDecoder(bytes.NewReader([]byte(j)))
	dec.UseNumber()
	if err := dec.Decode(&v); err != nil {
		return "", err
	}
	switch v.(type) {
	case string, bool, json.Number:
		return j, nil
	}
	return "", fmt.Errorf("%s isn't a string, a number or true or false", j)
}
