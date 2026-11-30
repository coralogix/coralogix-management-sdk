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
	"slices"
	"strings"

	"github.com/coralogix/coralogix-management-sdk/iac/model"
)

// node is one field of the resource, as the API JSON holds it.
type node struct {
	path string
	// parent is the path of the field that holds this one. It is "" for a field of the resource.
	parent string
	// typ is the type of the value. A skipped field has none: the policy removed it from the model.
	typ     *model.Type
	skipped bool
	// arm is true for an arm of a oneOf.
	arm bool
}

// walker lists the fields of a resource.
type walker struct {
	skip  []string
	nodes []node
	seen  map[string]bool
}

// walkResource lists the paths of every field of the resource: the properties of the resource and of
// its objects, and the arms of its oneOf values. A field that the policy skips is not in the
// model, but the API still sends it, so it is listed as a skipped field. A skipped field is
// opaque: the paths below it are not known.
func walkResource(r *model.Resource) []node {
	w := &walker{skip: r.Policy.Skip, seen: map[string]bool{}}
	arms := map[string]bool{}
	for _, g := range r.Groups {
		for _, a := range g.Arms {
			arms[a] = true
		}
	}
	for _, f := range r.Fields {
		w.field("", "", f.Name, f.Type, arms[f.Name])
	}
	w.skippedFields(r.Name, "", "", r.Fields, nil)
	return w.nodes
}

func (w *walker) add(n node) {
	if w.seen[n.path] {
		return
	}
	w.seen[n.path] = true
	w.nodes = append(w.nodes, n)
}

// field adds one field and everything below it. A wrapper object that the API holds around the
// value is part of the path.
func (w *walker) field(prefix, parent, name string, t *model.Type, arm bool) {
	path := joinPath(prefix, name)
	if wrapper := t.WrapperPath(); wrapper != "" {
		path += "." + wrapper
	}
	w.add(node{path: path, parent: parent, typ: t, arm: arm})
	switch {
	case t.Keyed != nil:
		w.fields(path+string(ElemItem), path, t.Keyed.Item)
	case t.Projected != nil:
		w.add(node{path: path + string(ElemItem) + "." + t.Projected.Property, parent: path, typ: &model.Type{Kind: model.String}})
	default:
		w.below(path, t)
	}
}

// wireKind is the collection kind that the API JSON has. The kind of the model can differ: a
// collection: set line shows a map of objects as a set, and the API still holds a map.
func wireKind(t *model.Type) model.Kind {
	if t.WireKind != "" {
		return t.WireKind
	}
	return t.Kind
}

// elemPrefix is the path of an element of a collection. A wrapper object that the API holds
// around each element is part of the path, as for a field.
func elemPrefix(path string, elem Elem, e *model.Type) string {
	prefix := path + string(elem)
	if wrapper := e.WrapperPath(); wrapper != "" {
		prefix += "." + wrapper
	}
	return prefix
}

// below adds the fields below a value. The path follows the API JSON, not the shape in the target.
func (w *walker) below(path string, t *model.Type) {
	switch wireKind(t) {
	case model.Object, model.OneOf:
		w.fields(path, path, t)
	case model.List, model.Set:
		if t.Elem != nil {
			w.fields(elemPrefix(path, ElemItem, t.Elem), path, t.Elem)
		}
	case model.Map:
		if t.Elem != nil {
			w.fields(elemPrefix(path, ElemValue, t.Elem), path, t.Elem)
		}
	}
}

// fields adds the fields of an object or a oneOf value.
func (w *walker) fields(prefix, parent string, t *model.Type) {
	if t.Kind != model.Object && t.Kind != model.OneOf {
		return
	}
	arms := map[string]bool{}
	for _, g := range t.Groups {
		for _, a := range g.Arms {
			arms[a] = true
		}
	}
	for _, f := range t.Fields {
		w.field(prefix, parent, f.Name, f.Type, t.Kind == model.OneOf || arms[f.Name])
	}
	have := make([]string, 0, len(t.Fields))
	for _, f := range t.Fields {
		have = append(have, f.Name)
	}
	w.skippedFields(t.Schema, prefix, parent, nil, have)
}

// skippedFields adds the fields that a skip line of the policy removed from a component.
func (w *walker) skippedFields(component, prefix, parent string, top []*model.ResourceField, have []string) {
	if component == "" {
		return
	}
	for _, f := range top {
		have = append(have, f.Name)
	}
	for _, key := range w.skip {
		i := strings.LastIndexByte(key, '.')
		if i < 0 || key[:i] != component || slices.Contains(have, key[i+1:]) {
			continue
		}
		w.add(node{path: joinPath(prefix, key[i+1:]), parent: parent, skipped: true})
	}
}

func joinPath(prefix, name string) string {
	if prefix == "" {
		return name
	}
	return prefix + "." + name
}
