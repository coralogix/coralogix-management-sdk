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
	"fmt"
	"strings"
)

// Elem says what a path segment adds to the name of a field.
type Elem string

const (
	// ElemNone: the segment is the field.
	ElemNone Elem = ""
	// ElemItem: the segment is each item of a list or set field. It is written "[]".
	ElemItem Elem = "[]"
	// ElemValue: the segment is each value of a map field. It is written "{}".
	ElemValue Elem = "{}"
)

// Segment is one step of a path: a field name, and what follows it.
type Segment struct {
	Name string
	Elem Elem
}

// ParsePath splits a path into its segments. It fails on an empty path or segment, a name with
// a character that the syntax uses, and a path that ends in "[]" or "{}".
func ParsePath(path string) ([]Segment, error) {
	if path == "" {
		return nil, fmt.Errorf("the path is empty")
	}
	parts := strings.Split(path, ".")
	out := make([]Segment, 0, len(parts))
	for i, part := range parts {
		seg := Segment{Name: part}
		switch {
		case strings.HasSuffix(part, string(ElemItem)):
			seg = Segment{Name: strings.TrimSuffix(part, string(ElemItem)), Elem: ElemItem}
		case strings.HasSuffix(part, string(ElemValue)):
			seg = Segment{Name: strings.TrimSuffix(part, string(ElemValue)), Elem: ElemValue}
		}
		if seg.Name == "" {
			return nil, fmt.Errorf("segment %d of %q has no name", i+1, path)
		}
		if strings.ContainsAny(seg.Name, "[]{} \t\n") {
			return nil, fmt.Errorf("the name %q in %q has a character that the path syntax uses", seg.Name, path)
		}
		out = append(out, seg)
	}
	if last := out[len(out)-1]; last.Elem != ElemNone {
		return nil, fmt.Errorf("%q ends in %q: a path ends in a field name", path, string(last.Elem))
	}
	return out, nil
}

// FormatPath joins segments into a path.
func FormatPath(segments []Segment) string {
	parts := make([]string, len(segments))
	for i, s := range segments {
		parts[i] = s.Name + string(s.Elem)
	}
	return strings.Join(parts, ".")
}

// inItem reports whether the path goes through a list item or a map value.
func inItem(path string) bool {
	return strings.Contains(path, string(ElemItem)) || strings.Contains(path, string(ElemValue))
}
