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

// Package manifest is the format that a generator writes and a renderer reads. A manifest says,
// for one resource and one target, how each API field is shown in the target: its path, its
// shape, its enum spelling, whether it is a secret, or why it is not shown.
//
// A renderer needs only the manifest and the model of the resource. So the manifest holds every
// shape fact that the target applies when it reads the API. It holds nothing that the model
// already holds (lifecycle, request paths, types, limits), except the facts of version 3 for a
// reader that has no document to build the model from.
//
// A manifest is one JSON file for one resource and one target:
//
//	{
//	  "formatVersion": 1,
//	  "component": "RuleSet",
//	  "target": {"type": "resource", "name": "things_rule_set"},
//	  "fields": [
//	    {"path": "id", "omit": "identity"},
//	    {"path": "rules", "target": "rules", "collection": "set", "absent": "zero"},
//	    {"path": "rules[].entityType", "target": "rules[].entity_type"},
//	    {"path": "rules[].allocation", "target": "rules[].allocation", "number": "float32"},
//	    {"path": "rules[].allocationType", "target": "rules[].allocation_type",
//	     "enum": {"TYPE_UNSPECIFIED": "percentage", "TYPE_PERCENTAGE": "percentage", "TYPE_UNITS": "units"}},
//	    {"path": "rules[].cxManaged", "omit": "filter", "dropItemWhen": true}
//	  ]
//	}
//
// # Paths
//
// A field path names a field of the API, in JSON names, from the root of the resource. A
// segment is a name. A list or set item adds "[]" to the name of the list, and a map value adds
// "{}" to the name of the map:
//
//	rules                 the list or set field
//	rules[].entityType    the field entityType of each item of rules
//	labels{}.color        the field color of each value of the map labels
//
// A wrapper object that the API holds around a value is part of the path: the API JSON
// {"query": {"value": "x"}} has the field path "query.value". A target path uses the same syntax,
// in the names of the target. A path always ends in a name, never in "[]" or "{}".
//
// # Entries
//
// Every field of the resource has exactly one entry in one of three forms. A field is a property
// of the resource, of an object, or an arm of a oneOf. A list item, a map value, and a wrapper
// object are not fields.
//
//   - shown: "target" is the path in the target. The shape facts below say how the value looks.
//   - omitted: "omit" is the reason. The field is not shown.
//   - refused: "refuse" says why the target cannot show the value, and what the user does instead.
//
// An omitted or refused field covers all the fields below it. The manifest has no entry for them.
//
// # Shape facts of a shown field
//
//	collection    "list" or "set": a list or set field is shown as this collection.
//	absent        "omit" (the default) or "zero": how a missing or empty value is shown.
//	              "zero" writes false, 0, "", [] or {} instead of nothing. On an enum it writes the
//	              spelling of the zero value of the API enum, so enum must map that value.
//	default       the value that the target assumes for a missing value, in the shape of the target.
//	              Not on a oneOf arm.
//	              The renderer writes it even when the value equals it. A number with "quoted" has a
//	              quoted default: "50". An object default is {}: the format does not check the
//	              properties of a default object. The default of an enum is one of its spellings.
//	              A secret has no default and no "zero".
//	number        "float32" (the shortest decimal that reads back as the same float32),
//	              "float64", or "int" (a whole number, never through a float64).
//	quoted        true: the number is written as a quoted decimal, for example "50".
//	enum          the shown spelling of each API value. null: the value is shown as absent.
//	              A spelling is never empty.
//	enumRefused   the API values that the target cannot show, each with a reason.
//	equality      "json" or "yaml": a string that holds a document is written in its canonical form.
//	secret        the value is a credential. standIn says what is written in place of it.
//
// # Format version 2
//
// Version 2 adds the facts below. A manifest that uses none of them keeps formatVersion 1, and its
// bytes do not change: Write stamps the lowest version that holds the manifest.
//
//	inline        a fourth form of entry, for an object: the object has no place of its own in the
//	              target. Each field below it has its own entry, with a full target path. It does not
//	              cover the entries below it.
//	joinedBy      the API holds one string, and the target shows the pieces of it, split at this
//	              separator, as a list or set. collection says which.
//	negate        true: the target shows the opposite of the API bool.
//	keyedBy       the API holds a list of objects, and the target shows a map keyed by this string
//	              property of the item. The property has the entry omit "key".
//	              A default is a map (an object), in the shape of the target.
//	absentWhenSet a list of paths of sibling fields. When the API holds a value for any of them in
//	              the same object, this field reads as missing: the server filled it, and the user
//	              never wrote it. "Holds a value" is the renderer's own rule for absent. The zero
//	              value of an enum is absent, and an object that is present is a value.
//	api           a top-level block with the facts that the model of the resource needs and the API
//	              contract does not state. See API.
//
// An empty list is already absent in the format, so a target that reads an empty list as null needs
// no fact: leave absent out ("omit").
//
// # Format version 3
//
// Version 3 adds the top-level block requestShapes, for a reader that has the manifest and no
// OpenAPI document of the resource: the model needs the document, and the facts about a Create
// request are in the model. A manifest with no block keeps its version and its bytes.
//
//	requestShapes   by the path of the field in the model (a wrapper object that a target shows as
//	                a value is not part of it), how the Create request holds the field when that
//	                is not how the API returns it. See RequestShape. RequestShapes derives it.
//	  path          the property path that holds the field in the request object of its parent,
//	                as names, when it is not the field name: ["policy", "name"].
//	  negated       the request holds the opposite of the boolean.
//	  required      the request requires this object, so it holds {} when the resource has nothing
//	                in it.
//	  readOnly      the contract marks the response field read-only and the request does not have
//	                it: the server sets it, and an export drops it.
//
// The block is a fact about the API, so two manifests of one resource hold the same one.
package manifest

import "encoding/json"

// FormatVersion is the version of a manifest that uses no fact of a later version. A generator
// sets it, and Write raises it when the manifest needs a later one.
const FormatVersion = 1

// MaxFormatVersion is the highest version that this package reads and writes.
const MaxFormatVersion = 3

// Manifest is the content of one manifest file.
type Manifest struct {
	FormatVersion int `json:"formatVersion"`
	// Component is the name of the OpenAPI component of the resource.
	Component string `json:"component"`
	Target    Target `json:"target"`
	// API holds the facts that the model of the resource needs and the contract does not state
	// (format version 2). nil means that the manifest has none.
	API *API `json:"api,omitempty"`
	// RequestShapes holds, by the path of the field in the API, how the Create request holds a
	// field that it does not hold as the API returns it (format version 3). nil means that the
	// manifest has none.
	RequestShapes map[string]RequestShape `json:"requestShapes,omitempty"`
	Fields        []Field                 `json:"fields"`
}

// Kinds of target.
const (
	// TargetResource is a resource of a provider. Name is its type name.
	TargetResource = "resource"
	// TargetObject is an object of a cluster. APIVersion and Kind identify it. Target paths start
	// at its spec.
	TargetObject = "object"
)

// Target says which resource of which tool the manifest describes.
type Target struct {
	Type       string `json:"type"`
	Name       string `json:"name,omitempty"`
	APIVersion string `json:"apiVersion,omitempty"`
	Kind       string `json:"kind,omitempty"`
}

// Reasons to omit a field.
const (
	// OmitComputed: the server owns the value. The target never takes it as input.
	OmitComputed = "computed"
	// OmitIdentity: the value is the id of the resource. The target keeps it outside the
	// configuration (a state id, a status).
	OmitIdentity = "identity"
	// OmitSkipped: the target chose not to show the field.
	OmitSkipped = "skipped"
	// OmitFixed: the target always sends a fixed value, so the field never shows.
	OmitFixed = "fixed"
	// OmitFilter: the target drops the item that holds the field when the field has the value of
	// DropItemWhen. The field itself is never shown.
	OmitFilter = "filter"
	// OmitKey (format version 2): the value is the key of the map that the target shows for its
	// list (the keyedBy of the field that holds the list). The map holds it as the key, not as a
	// field.
	OmitKey = "key"
)

// Values of Field.Collection.
const (
	CollectionList = "list"
	CollectionSet  = "set"
)

// Values of Field.Absent.
const (
	AbsentOmit = "omit"
	AbsentZero = "zero"
)

// Values of Field.Number.
const (
	NumberFloat32 = "float32"
	NumberFloat64 = "float64"
	NumberInt     = "int"
)

// Values of Field.Equality.
const (
	EqualityJSON = "json"
	EqualityYAML = "yaml"
)

// Values of Secret.StandIn.
const (
	// StandInVariable: a variable of the target holds the value, for example a sensitive input.
	StandInVariable = "variable"
	// StandInSecretRef: a reference to a secret of the target holds the value. Secret.Target is
	// the path of the reference field.
	StandInSecretRef = "secretRef"
	// StandInPlaceholder: a fixed text that is not a credential takes its place.
	StandInPlaceholder = "placeholder"
)

// Field is the entry of one field. Exactly one of Target, Omit, and Refuse is set. The shape
// facts apply only to a shown field.
type Field struct {
	// Path is the path of the field in the API.
	Path string `json:"path"`

	// Target is the path of the field in the target. It makes the entry a shown one.
	Target string `json:"target,omitempty"`
	// Omit is the reason that the field is not shown. See the Omit constants.
	Omit string `json:"omit,omitempty"`
	// DropItemWhen is the API value (as JSON) that makes the target drop the item that holds the
	// field. It is written as the API JSON holds it: an integer that the
	// API sends as a string is a string here. It goes with OmitFilter, and only there.
	DropItemWhen json.RawMessage `json:"dropItemWhen,omitempty"`
	// Refuse makes the entry a refused one.
	Refuse *Refusal `json:"refuse,omitempty"`
	// Inline makes the entry an inline one (format version 2): an object that the target does not
	// show as a place of its own. The entries of its fields hold the target paths.
	Inline bool `json:"inline,omitempty"`

	Collection  string             `json:"collection,omitempty"`
	Absent      string             `json:"absent,omitempty"`
	Default     json.RawMessage    `json:"default,omitempty"`
	Number      string             `json:"number,omitempty"`
	Quoted      bool               `json:"quoted,omitempty"`
	Enum        map[string]*string `json:"enum,omitempty"`
	EnumRefused map[string]string  `json:"enumRefused,omitempty"`
	Equality    string             `json:"equality,omitempty"`
	Secret      *Secret            `json:"secret,omitempty"`

	// JoinedBy (format version 2) is the separator of a string that the target shows as the list
	// or set of its pieces. Collection says which.
	JoinedBy string `json:"joinedBy,omitempty"`
	// Negate (format version 2): the target shows the opposite of the bool.
	Negate bool `json:"negate,omitempty"`
	// KeyedBy (format version 2) is the string property of the items of a list of objects that is
	// the key of the map that the target shows.
	KeyedBy string `json:"keyedBy,omitempty"`
	// AbsentWhenSet (format version 2) lists the paths of sibling fields, in the API. When the API
	// holds a value for any of them in the same object, the field reads as missing. Each path is a
	// field of the same object, with a shown entry of its own.
	AbsentWhenSet []string `json:"absentWhenSet,omitempty"`
}

// Values of Refusal.When.
const (
	// WhenSet: the renderer refuses when the API holds a value in the field. This is the default.
	WhenSet = "set"
	// WhenUnset: the renderer refuses when the API holds no value in the field.
	WhenUnset = "unset"
)

// Refusal says why a value cannot be shown, and what the user does instead. A renderer fails
// with it only when the data has a real value in the field (or none, for WhenUnset).
type Refusal struct {
	// Code names the reason in upper case, for example UNSUPPORTED_ARM.
	Code string `json:"code"`
	// When is WhenSet (also "") or WhenUnset.
	When string `json:"when,omitempty"`
	// Message says what the target cannot show.
	Message string `json:"message"`
	// Remedy says what the user can do.
	Remedy string `json:"remedy"`
}

// Secret marks a field whose value is a credential.
type Secret struct {
	StandIn string `json:"standIn"`
	// Target is the target path of the reference field. It is set for StandInSecretRef, and only there.
	Target string `json:"target,omitempty"`
}

// shown reports whether the entry is a shown one.
func (f Field) shown() bool { return f.Target != "" }

// covers reports whether the entry omits or refuses the fields below it. A shown entry and an
// inline entry leave them to their own entries.
func (f Field) covers() bool { return !f.shown() && !f.Inline }

// hasFacts reports whether the entry has a shape fact.
func (f Field) hasFacts() bool {
	return f.Collection != "" || f.Absent != "" || f.Default != nil || f.Number != "" || f.Quoted ||
		f.Enum != nil || f.EnumRefused != nil || f.Equality != "" || f.Secret != nil ||
		f.JoinedBy != "" || f.Negate || f.KeyedBy != "" || len(f.AbsentWhenSet) > 0
}
