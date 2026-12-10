// Copyright 2026 Coralogix Ltd.
//
// Licensed under the Apache License, Version 2.0 (the "License");
// you may not use this file except in compliance with the License.
// You may obtain a copy of the License at
//
//     http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
// See the License for the specific language governing permissions and
// limitations under the License.

package manifest

import (
	"bytes"
	"encoding/json"
	"maps"
	"slices"
	"strconv"
	"strings"
)

func itoa(n int) string { return strconv.Itoa(n) }

// Write returns the bytes of the manifest file. The output is stable: the entries are sorted by
// path, the keys of a map are sorted, and each entry is on one line. It refuses a manifest that
// Check finds a problem in, so a tool cannot write a file that Read rejects. It stamps the lowest
// format version that holds the manifest: a manifest of version 1 that uses a fact of version 2 is
// written as version 2, and one that uses none keeps its version and its bytes.
func Write(m *Manifest) ([]byte, error) {
	if need := RequiredVersion(m); m.FormatVersion >= FormatVersion && m.FormatVersion < need {
		raised := *m
		raised.FormatVersion = need
		m = &raised
	}
	if report := Check(m); len(report) > 0 {
		return nil, report.Normalize()
	}
	api := m.API
	if api != nil {
		n := api.normalized()
		api = &n
	}
	fields := slices.Clone(m.Fields)
	for i := range fields {
		if len(fields[i].AbsentWhenSet) > 1 {
			fields[i].AbsentWhenSet = slices.Sorted(slices.Values(fields[i].AbsentWhenSet))
		}
	}
	slices.SortStableFunc(fields, func(a, b Field) int { return strings.Compare(a.Path, b.Path) })

	var b bytes.Buffer
	b.WriteString("{\n")
	for _, kv := range []struct {
		key string
		val any
	}{{"formatVersion", m.FormatVersion}, {"component", m.Component}, {"target", m.Target}, {"api", api}} {
		if kv.key == "api" && api == nil {
			continue
		}
		line, err := compact(kv.val)
		if err != nil {
			return nil, err
		}
		b.WriteString("  \"" + kv.key + "\": " + line + ",\n")
	}
	if len(m.RequestShapes) > 0 {
		b.WriteString("  \"requestShapes\": {")
		for i, path := range slices.Sorted(maps.Keys(m.RequestShapes)) {
			key, err := compact(path)
			if err != nil {
				return nil, err
			}
			line, err := compact(m.RequestShapes[path])
			if err != nil {
				return nil, err
			}
			if i > 0 {
				b.WriteString(",")
			}
			b.WriteString("\n    " + key + ": " + line)
		}
		b.WriteString("\n  },\n")
	}
	b.WriteString("  \"fields\": [")
	for i, f := range fields {
		line, err := compact(f)
		if err != nil {
			return nil, err
		}
		if i > 0 {
			b.WriteString(",")
		}
		b.WriteString("\n    " + line)
	}
	if len(fields) > 0 {
		b.WriteString("\n  ")
	}
	b.WriteString("]\n}\n")
	return b.Bytes(), nil
}

// compact encodes v on one line, without HTML escaping.
func compact(v any) (string, error) {
	var b bytes.Buffer
	enc := json.NewEncoder(&b)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(v); err != nil {
		return "", err
	}
	return strings.TrimSuffix(b.String(), "\n"), nil
}
