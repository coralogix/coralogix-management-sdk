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
	"maps"
	"slices"
	"strings"

	"github.com/coralogix/coralogix-management-sdk/iac/issue"
	"github.com/coralogix/coralogix-management-sdk/iac/model"
)

// API is the block of a manifest (format version 2) that holds the facts that the model of the
// resource needs and the API contract does not state. A renderer that has the contract and the
// manifest builds the same model that the generator built, with Apply. The keys are the keys of
// model.Policy that shape the model, with the names that the behavior-overrides file gives them.
//
//	{
//	  "operations": {"create": "ThingsService_Overwrite", "get": "ThingsService_List",
//	                 "update": "ThingsService_Overwrite", "delete": "ThingsService_Overwrite"},
//	  "overwrite": {"getQuery": {"kind": "THING_KIND_A"}},
//	  "requestWrappers": {"Thing": "thing"},
//	  "requestNames": {"Thing.enabled": "disabled"},
//	  "requestNegated": ["Thing.enabled"],
//	  "unwrap": ["Owner"]
//	}
//
// The block says nothing about a target, except for unwrap. Two manifests of one resource, for two
// targets, hold the same block except for unwrap: which single-property components a target shows
// as the value of that property is a choice of the target, so each target lists its own.
type API struct {
	// Operations names the operationIds that the contract does not resolve by name. The four
	// lifecycle slots are set together, or not at all. List can stand alone.
	Operations *Operations `json:"operations,omitempty"`
	// Overwrite says that the resource is the whole list that one write replaces.
	Overwrite *Overwrite `json:"overwrite,omitempty"`
	// RequestWrappers maps a nested component to the property of its request object that holds its
	// fields (Policy.RequestWrappers).
	RequestWrappers map[string]string `json:"requestWrappers,omitempty"`
	// RequestNames maps "Component.field" to the path of the request property that holds it
	// (Policy.RequestNames).
	RequestNames map[string]string `json:"requestNames,omitempty"`
	// RequestNegated lists the "Component.field" booleans that a request sends negated
	// (Policy.RequestNegated).
	RequestNegated []string `json:"requestNegated,omitempty"`
	// Unwrap lists the components with one property that the target shows as the value of that
	// property (Policy.Unwrap). The paths of the manifest hold the wrapper. It is the one key that
	// is a choice of the target: two targets of one resource can list different components.
	Unwrap []string `json:"unwrap,omitempty"`
}

// Operations is model.OperationIDs, in JSON.
type Operations struct {
	Create string `json:"create,omitempty"`
	Get    string `json:"get,omitempty"`
	Update string `json:"update,omitempty"`
	Delete string `json:"delete,omitempty"`
	List   string `json:"list,omitempty"`
}

// Overwrite says that Create, Update, and Delete are one write that replaces every item of the
// resource (Policy.Overwrite).
type Overwrite struct {
	// GetQuery holds the query parameters that Get always sends (Policy.GetQuery).
	GetQuery map[string]string `json:"getQuery,omitempty"`
	// WriteReturnsResource: the write returns the resource (Policy.WriteReturnsResource).
	WriteReturnsResource bool `json:"writeReturnsResource,omitempty"`
	// DeleteMakesNoCall: the target makes no call on Delete (Policy.DeleteMakesNoCall).
	DeleteMakesNoCall bool `json:"deleteMakesNoCall,omitempty"`
}

// APIOf returns the block for the policy that the generator built the model with, or nil when the
// policy has none of the facts of the block. A generator sets Manifest.API with it only for a
// resource whose renderer needs it: the block makes the manifest format version 2.
func APIOf(p model.Policy) *API {
	a := &API{
		RequestWrappers: nonEmptyMap(p.RequestWrappers),
		RequestNames:    nonEmptyMap(p.RequestNames),
		RequestNegated:  sortedClone(p.RequestNegated),
		Unwrap:          sortedClone(p.Unwrap),
	}
	if ops := (Operations{Create: p.Operations.Create, Get: p.Operations.Get, Update: p.Operations.Update,
		Delete: p.Operations.Delete, List: p.Operations.List}); ops != (Operations{}) {
		a.Operations = &ops
	}
	if p.Overwrite {
		a.Overwrite = &Overwrite{GetQuery: nonEmptyMap(p.GetQuery), WriteReturnsResource: p.WriteReturnsResource,
			DeleteMakesNoCall: p.DeleteMakesNoCall}
	}
	if a.empty() {
		return nil
	}
	return a
}

// Apply returns the policy with the facts of the block set. The base policy keeps what the block
// does not say, such as Existing. A nil block returns the base unchanged.
func (a *API) Apply(base model.Policy) model.Policy {
	if a == nil {
		return base
	}
	p := base
	if o := a.Operations; o != nil {
		p.Operations = model.OperationIDs{Create: o.Create, Get: o.Get, Update: o.Update, Delete: o.Delete, List: o.List}
	}
	if o := a.Overwrite; o != nil {
		p.Overwrite = true
		p.GetQuery = maps.Clone(o.GetQuery)
		p.WriteReturnsResource = o.WriteReturnsResource
		p.DeleteMakesNoCall = o.DeleteMakesNoCall
	}
	if a.RequestWrappers != nil {
		p.RequestWrappers = maps.Clone(a.RequestWrappers)
	}
	if a.RequestNames != nil {
		p.RequestNames = maps.Clone(a.RequestNames)
	}
	if a.RequestNegated != nil {
		p.RequestNegated = slices.Clone(a.RequestNegated)
	}
	if a.Unwrap != nil {
		p.Unwrap = slices.Clone(a.Unwrap)
	}
	return p
}

func (a *API) empty() bool {
	return a.Operations == nil && a.Overwrite == nil && len(a.RequestWrappers) == 0 && len(a.RequestNames) == 0 &&
		len(a.RequestNegated) == 0 && len(a.Unwrap) == 0
}

func nonEmptyMap(m map[string]string) map[string]string {
	if len(m) == 0 {
		return nil
	}
	return maps.Clone(m)
}

func sortedClone(s []string) []string {
	if len(s) == 0 {
		return nil
	}
	out := slices.Clone(s)
	slices.Sort(out)
	return out
}

// normalized returns the block in the form that APIOf makes, so two blocks compare with ==.
func (a *API) normalized() API {
	if a == nil {
		return API{}
	}
	n := *a
	n.RequestWrappers, n.RequestNames = nonEmptyMap(a.RequestWrappers), nonEmptyMap(a.RequestNames)
	n.RequestNegated, n.Unwrap = sortedClone(a.RequestNegated), sortedClone(a.Unwrap)
	return n
}

// differences lists the keys in which two blocks differ.
func (a *API) differences(other *API) []string {
	x, y := a.normalized(), other.normalized()
	var keys []string
	if x.Operations == nil || y.Operations == nil {
		if x.Operations != y.Operations {
			keys = append(keys, "operations")
		}
	} else if *x.Operations != *y.Operations {
		keys = append(keys, "operations")
	}
	if !sameOverwrite(x.Overwrite, y.Overwrite) {
		keys = append(keys, "overwrite")
	}
	if !maps.Equal(x.RequestWrappers, y.RequestWrappers) {
		keys = append(keys, "requestWrappers")
	}
	if !maps.Equal(x.RequestNames, y.RequestNames) {
		keys = append(keys, "requestNames")
	}
	if !slices.Equal(x.RequestNegated, y.RequestNegated) {
		keys = append(keys, "requestNegated")
	}
	if !slices.Equal(x.Unwrap, y.Unwrap) {
		keys = append(keys, "unwrap")
	}
	return keys
}

func sameOverwrite(a, b *Overwrite) bool {
	if a == nil || b == nil {
		return a == b
	}
	return maps.Equal(a.GetQuery, b.GetQuery) && a.WriteReturnsResource == b.WriteReturnsResource &&
		a.DeleteMakesNoCall == b.DeleteMakesNoCall
}

// checkAPI reports the problems of the block that need no model.
func checkAPI(a *API) issue.Report {
	if a == nil {
		return nil
	}
	var report issue.Report
	add := func(msg, fix string) { report = append(report, problem(CodeAPIInvalid, "api", msg, fix)) }
	if a.empty() {
		add("The api block has no fact.", "Leave the block out, or set a key.")
		return report
	}
	if o := a.Operations; o != nil {
		lifecycle := []string{o.Create, o.Get, o.Update, o.Delete}
		set := 0
		for _, id := range lifecycle {
			if id != "" {
				set++
			}
		}
		switch {
		case set != 0 && set != 4:
			add("api.operations sets some of create, get, update, and delete.", "Set the four together, or none of them.")
		case set == 0 && o.List == "":
			add("api.operations names no operation.", "Set the operations, or leave the key out.")
		case a.Overwrite != nil && (set != 4 || o.Create != o.Update || o.Create != o.Delete):
			add("An overwrite resource has one write for create, update, and delete.", "Name the same operation three times, and the Get.")
		}
	} else if a.Overwrite != nil {
		add("api.overwrite needs api.operations: the contract does not say which operation is the write.", "Set api.operations.")
	}
	if o := a.Overwrite; o != nil {
		for name, value := range o.GetQuery {
			if name == "" || value == "" {
				add("api.overwrite.getQuery has an empty name or value.", "Name a query parameter and its value.")
			}
		}
	}
	for _, m := range []struct {
		key string
		v   map[string]string
		ref bool
	}{{"requestWrappers", a.RequestWrappers, false}, {"requestNames", a.RequestNames, true}} {
		for k, v := range m.v {
			if k == "" || v == "" || m.ref && !componentField(k) {
				add(fmt.Sprintf("api.%s has the entry %q: %q.", m.key, k, v),
					`Write "Component" (or "Component.field") as the key, and the request property as the value.`)
			}
		}
	}
	for _, key := range []struct {
		name string
		v    []string
		ref  bool
	}{{"requestNegated", a.RequestNegated, true}, {"unwrap", a.Unwrap, false}} {
		for i, v := range key.v {
			switch {
			case v == "" || key.ref && !componentField(v):
				add(fmt.Sprintf("api.%s[%d] is %q.", key.name, i, v), `Write "Component.field", or the component for unwrap.`)
			case slices.Contains(key.v[:i], v):
				add(fmt.Sprintf("api.%s names %q twice.", key.name, v), "Name it once.")
			}
		}
	}
	return report
}

// componentField reports whether s is "Component.field". A component name can hold dots, so the
// field is what follows the last one.
func componentField(s string) bool {
	i := strings.LastIndexByte(s, '.')
	return i > 0 && i < len(s)-1
}

// RequiredVersion returns the lowest format version that can hold the manifest. A manifest that
// uses no fact of version 2 or 3 is version 1, and keeps its bytes.
func RequiredVersion(m *Manifest) int {
	version, _ := requiredVersion(m)
	return version
}

// requiredVersion also returns the first thing that needs the version.
func requiredVersion(m *Manifest) (int, string) {
	if len(m.RequestShapes) > 0 {
		return 3, "the requestShapes block"
	}
	if m.API != nil {
		return 2, "the api block"
	}
	for _, f := range m.Fields {
		switch {
		case f.Inline:
			return 2, fmt.Sprintf("inline on %q", f.Path)
		case f.JoinedBy != "":
			return 2, fmt.Sprintf("joinedBy on %q", f.Path)
		case f.Negate:
			return 2, fmt.Sprintf("negate on %q", f.Path)
		case f.KeyedBy != "":
			return 2, fmt.Sprintf("keyedBy on %q", f.Path)
		case len(f.AbsentWhenSet) > 0:
			return 2, fmt.Sprintf("absentWhenSet on %q", f.Path)
		case f.Omit == OmitKey:
			return 2, fmt.Sprintf("omit %q on %q", OmitKey, f.Path)
		}
	}
	return 1, ""
}
