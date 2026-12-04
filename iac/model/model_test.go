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

package model

import (
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/coralogix/coralogix-management-sdk/iac/issue"
	"github.com/pb33f/libopenapi/datamodel/high/base"
	v3 "github.com/pb33f/libopenapi/datamodel/high/v3"
)

func TestClassifyFieldLifecycle(t *testing.T) {
	tests := []struct {
		create bool
		update bool
		get    bool
		want   Behavior
		valid  bool
	}{
		{true, true, true, Normal, true},
		{true, false, true, Immutable, true},
		{false, false, true, Computed, true},
		{false, true, true, "", false},
		{true, true, false, "", false},
		{true, false, false, "", false},
	}
	for _, test := range tests {
		got, err := Classify(test.create, test.update, test.get)
		if (err == nil) != test.valid || got != test.want {
			t.Errorf("Classify(%t, %t, %t) = %q, %v; want %q, valid=%t", test.create, test.update, test.get, got, err, test.want, test.valid)
		}
	}
}

// With updateIDInBody, the id path parameter of Get is a computed field even when only
// Update sends it. The rule follows the parameter name, and no other field gets it.
func TestBodyOnlyUpdateIDIsComputed(t *testing.T) {
	inBody := Policy{UpdateIDInBody: true}
	tests := []struct {
		name    string
		policy  Policy
		idParam string
		field   string
		want    Behavior
		valid   bool
	}{
		{"id in the body", inBody, "id", "id", Computed, true},
		{"named id parameter", inBody, "folder_id", "folder_id", Computed, true},
		{"another field", inBody, "folder_id", "id", "", false},
		{"id in the path", Policy{}, "id", "id", "", false},
	}
	for _, test := range tests {
		got, err := classifyTopLevel(test.policy, test.idParam, test.field, false, true, true, false)
		if (err == nil) != test.valid || got != test.want {
			t.Errorf("%s: classifyTopLevel = %q, %v; want %q, valid=%t", test.name, got, err, test.want, test.valid)
		}
	}
}

func TestGoNameCollisionIsIneligible(t *testing.T) {
	doc := loadComponent(t, `
    Collision:
      type: object
      properties:
        foo-bar: {type: string}
        foo_bar: {type: string}
`)
	typeValue, problems := Survey(doc, "Collision")
	if len(problems) != 0 {
		t.Fatal(problems)
	}
	if codes := reportCodes(nameCollisions(Policy{}, "components.schemas.Collision", typeValue)); !slices.Contains(codes, "GO_NAME_COLLISION") {
		t.Fatalf("codes %v do not contain GO_NAME_COLLISION", codes)
	}
	if GoName("foo-bar") != "FooBar" || GoName("foo_bar") != "FooBar" {
		t.Fatal("GoName does not match generated field naming")
	}
}

func TestComponentGoNameCollisionIsIneligible(t *testing.T) {
	doc := loadComponent(t, `
    Root:
      type: object
      properties:
        first: {$ref: '#/components/schemas/FooBar'}
        second: {$ref: '#/components/schemas/fooBar'}
    FooBar:
      type: object
      properties:
        value: {type: string}
    fooBar:
      type: object
      properties:
        value: {type: string}
`)
	typeValue, problems := Survey(doc, "Root")
	if len(problems) != 0 {
		t.Fatal(problems)
	}
	if codes := reportCodes(componentNameCollisions(typeValue)); !slices.Contains(codes, "GO_COMPONENT_NAME_COLLISION") {
		t.Fatalf("codes %v do not contain GO_COMPONENT_NAME_COLLISION", codes)
	}
}

// The model keeps the format and the length limit of a 64-bit integer string. The model
// does not decide whether a tool can store the number: the tool checks these facts.
func TestUint64KeepsFormatAndLength(t *testing.T) {
	doc := loadComponent(t, `
    Counter:
      type: string
      format: uint64
      maxLength: 19
`)
	typeValue, problems := Survey(doc, "Counter")
	if len(problems) != 0 {
		t.Fatal(problems)
	}
	if typeValue.Kind != Integer || typeValue.Format != "uint64" || !typeValue.WireString || typeValue.MaxLength == nil || *typeValue.MaxLength != 19 {
		t.Fatalf("type = %+v, want an integer string with format uint64 and maxLength 19", typeValue)
	}
}

// protoc-gen-openapiv3 writes a 64-bit number as a digit string without a format. The same schema
// can be a string that a proto author validates as digits, so the model keeps a String and records
// the shape: the pattern without a sign is uint64, the one with a sign int64. Another digit pattern
// records nothing, and an explicit integer format is an integer string as before.
func TestDigitStringStaysAStringAndRecordsTheShape(t *testing.T) {
	for _, test := range []struct {
		pattern, format string
		kind            Kind
		wire            bool
		digits          string
	}{
		{pattern: "^[0-9]+$", kind: String, digits: "uint64"},
		{pattern: "^-?[0-9]+$", kind: String, digits: "int64"},
		{pattern: "^[A-Z0-9]+$", kind: String},
		{pattern: "^[0-9]+$", format: "uint64", kind: Integer, wire: true},
	} {
		format := ""
		if test.format != "" {
			format = "\n      format: " + test.format
		}
		doc := loadComponent(t, `
    Counter:
      type: string
      pattern: '`+test.pattern+`'`+format+`
      minLength: 1
      maxLength: 20
`)
		typeValue, problems := Survey(doc, "Counter")
		if len(problems) != 0 {
			t.Fatal(problems)
		}
		if typeValue.Kind != test.kind || typeValue.WireString != test.wire || typeValue.DigitString != test.digits {
			t.Errorf("%s %s: type = %+v, want kind %s, wire string %t, digit string %q", test.pattern, test.format, typeValue, test.kind, test.wire, test.digits)
		}
		if typeValue.MaxLength == nil || *typeValue.MaxLength != 20 {
			t.Errorf("%s %s: maxLength = %v, want 20", test.pattern, test.format, typeValue.MaxLength)
		}
	}
}

func TestPresenceContract(t *testing.T) {
	data := validSpec(t)
	doc, err := Load(data)
	if err != nil {
		t.Fatal(err)
	}
	if report := Validate(doc, "Thing", OperationIDs{}); len(report) != 0 {
		t.Fatal(report)
	}
	// Without a default, omission and zero both store zero, so presence adds nothing.
	noDefault := []byte(strings.Replace(string(data),
		"                description:\n                  type: string\n                  x-coralogix-presence: true\n",
		"                description:\n                  type: string\n", 1))
	doc, err = Load(noDefault)
	if err != nil {
		t.Fatal(err)
	}
	if report := Validate(doc, "Thing", OperationIDs{}); len(report) != 0 {
		t.Fatal(report)
	}
	// With the default true, an explicit false is stored as true unless the field has presence.
	nonZeroDefault := []byte(strings.Replace(string(data),
		"                  default: true\n                  x-coralogix-presence: true\n",
		"                  default: true\n", 1))
	doc, err = Load(nonZeroDefault)
	if err != nil {
		t.Fatal(err)
	}
	if codes := reportCodes(Validate(doc, "Thing", OperationIDs{})); !slices.Contains(codes, "FIELD_PRESENCE_UNKNOWN") {
		t.Fatalf("codes %v do not contain FIELD_PRESENCE_UNKNOWN", codes)
	}
}

// An optional scalar needs presence only when its declared default is not its zero value and
// the zero value is valid. The matrix is each scalar shape with no default, a zero default, and a
// default that is not zero.
func TestOptionalScalarPresenceNeedsNonZeroDefault(t *testing.T) {
	shapes := map[string]struct {
		schema, zero, other string
		zeroValid           bool
	}{
		"bool":                {"type: boolean", "false", "true", true},
		"int":                 {"type: integer, format: int32", "0", "3", true},
		"int min 1":           {"type: integer, format: int32, minimum: 1", "0", "3", false},
		"int exclusive min 0": {"type: integer, format: int32, minimum: 0, exclusiveMinimum: true", "0", "3", false},
		"string":              {"type: string", `""`, "plain", true},
		"digit string":        {"type: string, maxLength: 20, pattern: '^[0-9]+$'", "'0'", "'5'", true},
		"enum":                {"allOf: [{$ref: '#/components/schemas/Level'}]", "LEVEL_UNSPECIFIED", "LEVEL_HIGH", false},
	}
	for shape, s := range shapes {
		for name, test := range map[string]struct {
			field string
			want  bool
		}{
			"no default":                    {"{" + s.schema + "}", false},
			"zero default":                  {"{" + s.schema + ", default: " + s.zero + "}", false},
			"non-zero default":              {"{" + s.schema + ", default: " + s.other + "}", s.zeroValid},
			"non-zero default and presence": {"{" + s.schema + ", default: " + s.other + ", x-coralogix-presence: true}", false},
		} {
			t.Run(shape+"/"+name, func(t *testing.T) {
				doc := loadComponent(t, `
    Level:
      type: string
      enum: [LEVEL_UNSPECIFIED, LEVEL_HIGH]
    Nested:
      type: object
      properties:
        value: `+test.field+`
`)
				proxy := doc.Components.Schemas.GetOrZero("Nested")
				report := nestedPresenceIssues(Policy{}, "request.config", proxy, nil, nil, false, map[presenceVisit]bool{})
				if got := slices.Contains(reportCodes(report), "FIELD_PRESENCE_UNKNOWN"); got != test.want {
					t.Fatalf("FIELD_PRESENCE_UNKNOWN = %t, want %t: %v", got, test.want, report)
				}
			})
		}
	}
}

func TestRequiredScalarPresenceContract(t *testing.T) {
	spec := strings.Replace(string(validSpec(t)),
		"        endpoint:\n          type: string\n          minLength: 1\n",
		"        endpoint:\n          type: integer\n", 1)
	doc, err := Load([]byte(spec))
	if err != nil {
		t.Fatal(err)
	}
	if codes := reportCodes(Validate(doc, "Thing", OperationIDs{})); !slices.Contains(codes, "REQUIRED_SCALAR_PRESENCE_UNKNOWN") {
		t.Fatalf("codes %v do not contain REQUIRED_SCALAR_PRESENCE_UNKNOWN", codes)
	}
}

func TestRequiredValueCannotBeEmpty(t *testing.T) {
	tests := map[string]struct {
		old string
		new string
	}{
		"string": {
			old: "        endpoint:\n          type: string\n          minLength: 1\n",
			new: "        endpoint:\n          type: string\n",
		},
		"string with presence": {
			old: "        endpoint:\n          type: string\n          minLength: 1\n",
			new: "        endpoint:\n          type: string\n          x-coralogix-presence: true\n",
		},
		"list": {
			old: "        endpoint:\n          type: string\n          minLength: 1\n",
			new: "        endpoint:\n          type: array\n          items: {type: string}\n",
		},
		"map": {
			old: "        endpoint:\n          type: string\n          minLength: 1\n",
			new: "        endpoint:\n          type: object\n          additionalProperties: {type: string}\n",
		},
	}
	for name, test := range tests {
		t.Run(name, func(t *testing.T) {
			spec := strings.Replace(string(validSpec(t)), test.old, test.new, 1)
			doc, err := Load([]byte(spec))
			if err != nil {
				t.Fatal(err)
			}
			if codes := reportCodes(Validate(doc, "Thing", OperationIDs{})); !slices.Contains(codes, "REQUIRED_VALUE_CAN_BE_EMPTY") {
				t.Fatalf("codes %v do not contain REQUIRED_VALUE_CAN_BE_EMPTY", codes)
			}
		})
	}
}

func TestRequiredValueWithMinimumIsEligible(t *testing.T) {
	tests := map[string]string{
		"list": "        endpoint:\n          type: array\n          minItems: 1\n          items: {type: string}\n",
		"map":  "        endpoint:\n          type: object\n          minProperties: 1\n          maxProperties: 5\n          additionalProperties: {type: string}\n",
	}
	for name, field := range tests {
		t.Run(name, func(t *testing.T) {
			spec := strings.Replace(string(validSpec(t)), "        endpoint:\n          type: string\n          minLength: 1\n", field, 1)
			doc, err := Load([]byte(spec))
			if err != nil {
				t.Fatal(err)
			}
			if report := Validate(doc, "Thing", OperationIDs{}); len(report) != 0 {
				t.Fatalf("report = %v, want none", report)
			}
		})
	}
}

func TestPropertyCountOnlyOnMaps(t *testing.T) {
	spec := strings.Replace(string(validSpec(t)),
		"    HttpThingConfig:\n      type: object\n",
		"    HttpThingConfig:\n      type: object\n      minProperties: 1\n", 1)
	doc, err := Load([]byte(spec))
	if err != nil {
		t.Fatal(err)
	}
	if codes := reportCodes(Validate(doc, "Thing", OperationIDs{})); !slices.Contains(codes, "OBJECT_PROPERTY_COUNT_UNSUPPORTED") {
		t.Fatalf("codes %v do not contain OBJECT_PROPERTY_COUNT_UNSUPPORTED", codes)
	}
}

// TestCollectionsAndObjectsNeedNoPresence covers the real OpenAPI generator
// output: it writes x-coralogix-presence only on scalars and enums.
func TestCollectionsAndObjectsNeedNoPresence(t *testing.T) {
	spec := string(validSpec(t))
	if strings.Contains(spec, "type: array\n                  x-coralogix-presence") {
		t.Fatal("the synthetic spec must not mark collections with presence")
	}
	doc, err := Load([]byte(spec))
	if err != nil {
		t.Fatal(err)
	}
	if report := Validate(doc, "Thing", OperationIDs{}); len(report) != 0 {
		t.Fatalf("report = %v, want none", report)
	}
}

func TestMissingRequiredListMeansNoneRequired(t *testing.T) {
	tests := map[string]struct {
		old string
		new string
	}{
		"request root": {
			old: "              title: UpdateThingRequest\n              type: object\n              required: []\n              properties:\n",
			new: "              title: UpdateThingRequest\n              type: object\n              properties:\n",
		},
		"nested object": {
			old: "    ThingConfig:\n      type: object\n      required: []\n      properties:\n",
			new: "    ThingConfig:\n      type: object\n      properties:\n",
		},
	}
	for name, test := range tests {
		t.Run(name, func(t *testing.T) {
			spec := strings.Replace(string(validSpec(t)), test.old, test.new, 1)
			doc, err := Load([]byte(spec))
			if err != nil {
				t.Fatal(err)
			}
			// The OpenAPI fork cannot write an empty list, so a missing list
			// means that no field is required.
			if report := Validate(doc, "Thing", OperationIDs{}); len(report) != 0 {
				t.Fatalf("a missing required list is ineligible: %v", report)
			}
		})
	}
}

func TestRequestSchemasMustBeSeparate(t *testing.T) {
	spec := replaceOperationBodySchema(t, string(validSpec(t)), "ThingsService_CreateThing", "              $ref: '#/components/schemas/Thing'\n")
	doc, err := Load([]byte(spec))
	if err != nil {
		t.Fatal(err)
	}
	if codes := reportCodes(Validate(doc, "Thing", OperationIDs{})); !slices.Contains(codes, "REQUEST_SCHEMA_REUSED") {
		t.Fatalf("codes %v do not contain REQUEST_SCHEMA_REUSED", codes)
	}
}

func TestEnumZeroIsExact(t *testing.T) {
	doc, err := Load(validSpec(t))
	if err != nil {
		t.Fatal(err)
	}
	resource, err := Build(doc, "Thing")
	if err != nil {
		t.Fatal(err)
	}
	index := slices.IndexFunc(resource.Fields, func(field *ResourceField) bool { return field.Name == "kind" })
	if index < 0 {
		t.Fatal("kind field not found")
	}
	typeValue := resource.Fields[index].Type
	if typeValue.EnumZero != "THING_KIND_UNSPECIFIED" || !slices.Contains(typeValue.Values, "THING_KIND_P5_OR_UNSPECIFIED") {
		t.Fatalf("enum = zero %q, values %v", typeValue.EnumZero, typeValue.Values)
	}

	spec := strings.Replace(string(validSpec(t)), "THING_KIND_UNSPECIFIED", "THING_KIND_NOT_SET", 1)
	doc, err = Load([]byte(spec))
	if err != nil {
		t.Fatal(err)
	}
	_, problems := Survey(doc, "Thing")
	if len(problems) == 0 || !strings.Contains(fmt.Sprint(problems), "must be <PREFIX>_UNSPECIFIED") {
		t.Fatalf("problems = %v, want exact enum zero error", problems)
	}
}

func TestUpdateMaskPatternMustAcceptSeveralPaths(t *testing.T) {
	spec := strings.Replace(string(validSpec(t)),
		"pattern: '^[a-z][A-Za-z0-9]*(\\.[a-z][A-Za-z0-9]*)*(,[a-z][A-Za-z0-9]*(\\.[a-z][A-Za-z0-9]*)*)*$'",
		"pattern: '^[a-z][A-Za-z0-9]*(\\.[a-z][A-Za-z0-9]*)*$'", 1)
	doc, err := Load([]byte(spec))
	if err != nil {
		t.Fatal(err)
	}
	if codes := reportCodes(Validate(doc, "Thing", OperationIDs{})); !slices.Contains(codes, "UPDATE_MASK_CONTRACT_INVALID") {
		t.Fatalf("codes %v do not contain UPDATE_MASK_CONTRACT_INVALID", codes)
	}
}

func TestNestedOneOfNeedsDottedUpdateMask(t *testing.T) {
	spec := strings.Replace(string(validSpec(t)),
		"pattern: '^[a-z][A-Za-z0-9]*(\\.[a-z][A-Za-z0-9]*)*(,[a-z][A-Za-z0-9]*(\\.[a-z][A-Za-z0-9]*)*)*$'",
		"pattern: '^[a-z][A-Za-z0-9]*(,[a-z][A-Za-z0-9]*)*$'", 1)
	doc, err := Load([]byte(spec))
	if err != nil {
		t.Fatal(err)
	}
	if codes := reportCodes(Validate(doc, "Thing", OperationIDs{})); !slices.Contains(codes, "UPDATE_MASK_NESTED_ONEOF_UNSUPPORTED") {
		t.Fatalf("codes %v do not contain UPDATE_MASK_NESTED_ONEOF_UNSUPPORTED", codes)
	}
}

func TestNestedPresenceContract(t *testing.T) {
	doc := loadComponent(t, `
    Nested:
      type: object
      properties:
        enabled:
          type: boolean
          default: true
`)
	proxy := doc.Components.Schemas.GetOrZero("Nested")
	if codes := reportCodes(nestedPresenceIssues(Policy{}, "request.config", proxy, nil, nil, false, map[presenceVisit]bool{})); !slices.Contains(codes, "FIELD_PRESENCE_UNKNOWN") {
		t.Fatalf("codes %v do not contain FIELD_PRESENCE_UNKNOWN", codes)
	}

	doc = loadComponent(t, `
    Nested:
      type: object
      properties:
        enabled:
          type: boolean
          default: true
          x-coralogix-presence: true
`)
	proxy = doc.Components.Schemas.GetOrZero("Nested")
	if report := nestedPresenceIssues(Policy{}, "request.config", proxy, nil, nil, false, map[presenceVisit]bool{}); len(report) != 0 {
		t.Fatal(report)
	}

	doc = loadComponent(t, `
    Choice:
      type: object
      properties:
        a: {type: string}
        b: {type: string}
      oneOf:
        - required: [a]
        - required: [b]
`)
	proxy = doc.Components.Schemas.GetOrZero("Choice")
	if report := nestedPresenceIssues(Policy{}, "request.choice", proxy, nil, nil, false, map[presenceVisit]bool{}); len(report) != 0 {
		t.Fatalf("oneOf arms use their union presence and need no annotation: %v", report)
	}
}

// A field that Create requires is required in the client and never empty, so Update always sends a
// value. Update needs no presence mark for it, at the top level and nested. A field that Create
// does not require still needs the mark in Update.
func TestCreateRequiredFieldNeedsNoUpdatePresence(t *testing.T) {
	create, update, get := presenceContract(t)
	if report := validateFieldContract(Policy{}, "Thing", "id", "version", create, update, get); len(report) != 0 {
		t.Fatalf("top-level field that Create requires: %v", report)
	}
	report := validateFieldContract(Policy{}, "Thing", "id", "spec", create, update, get)
	if len(report) != 1 || report[0].Code != "FIELD_PRESENCE_UNKNOWN" || !strings.HasSuffix(report[0].Location, "spec.update.note") {
		t.Fatalf("report = %v, want only FIELD_PRESENCE_UNKNOWN on spec.update.note", report)
	}
}

// A skipped field is never sent, so the fields inside it need no presence mark. This holds for
// a skipped top-level field and for a skipped nested field.
func TestSkippedFieldNeedsNoPresence(t *testing.T) {
	create, update, get := presenceContract(t)
	for _, skip := range []string{"Thing.spec", "SpecUpdate.note"} {
		report := validateFieldContract(Policy{Skip: []string{skip}}, "Thing", "id", "spec", create, update, get)
		// Create requires spec, so skipping all of it is also SKIP_REQUIRED_FIELD. This test is
		// about presence only.
		report = slices.DeleteFunc(report, func(i issue.Issue) bool { return i.Code == "SKIP_REQUIRED_FIELD" })
		if len(report) != 0 {
			t.Fatalf("skip %s: %v", skip, report)
		}
	}
}

// presenceContract returns the Create, Update, and Get schemas of Thing. Create requires version
// and spec.version. spec.note is optional, has a default that is not "", and has no presence mark
// in Update.
func presenceContract(t *testing.T) (create, update, get *base.Schema) {
	t.Helper()
	doc := loadComponent(t, `
    SpecCreate:
      type: object
      required: [version]
      properties:
        version: {type: string, minLength: 1}
        note: {type: string, default: plain, x-coralogix-presence: true}
    SpecUpdate:
      type: object
      properties:
        version: {type: string, minLength: 1}
        note: {type: string, default: plain}
    Spec:
      type: object
      required: [version]
      properties:
        version: {type: string, minLength: 1}
        note: {type: string, default: plain}
    ThingCreate:
      type: object
      required: [version, spec]
      properties:
        version: {type: string, minLength: 1}
        spec:
          $ref: '#/components/schemas/SpecCreate'
    ThingUpdate:
      type: object
      properties:
        version: {type: string, minLength: 1}
        spec:
          $ref: '#/components/schemas/SpecUpdate'
    Thing:
      type: object
      required: [version, spec]
      properties:
        version: {type: string, minLength: 1}
        spec:
          $ref: '#/components/schemas/Spec'
`)
	schema := func(name string) *base.Schema {
		t.Helper()
		s, err := schemaOf(doc.Components.Schemas.GetOrZero(name))
		if err != nil {
			t.Fatal(err)
		}
		return s
	}
	return schema("ThingCreate"), schema("ThingUpdate"), schema("Thing")
}

// A described message is allOf of one $ref. The checks use the inner properties and the
// union of the required lists. A required string inside the ref is not an optional field.
func TestValidationWalksAllOfRef(t *testing.T) {
	doc := loadComponent(t, `
    Inner:
      type: object
      required: [name]
      properties:
        name:
          type: string
          minLength: 1
        enabled:
          type: boolean
          default: true
    Wrapped:
      description: a described message
      allOf:
        - $ref: '#/components/schemas/Inner'
`)
	proxy := doc.Components.Schemas.GetOrZero("Wrapped")
	report := nestedPresenceIssues(Policy{}, "request.family", proxy, nil, nil, false, map[presenceVisit]bool{})
	for _, item := range report {
		if item.Location == "request.family.name" {
			t.Fatalf("required name looks optional: %v", item)
		}
	}
	if !slices.Contains(reportCodes(report), "FIELD_PRESENCE_UNKNOWN") {
		t.Fatalf("codes %v do not contain FIELD_PRESENCE_UNKNOWN for enabled", report)
	}

	doc = loadComponent(t, `
    Inner:
      type: object
      properties:
        enabled:
          type: boolean
          x-coralogix-presence: true
    Wrapped:
      allOf:
        - $ref: '#/components/schemas/Inner'
`)
	proxy = doc.Components.Schemas.GetOrZero("Wrapped")
	if report := nestedPresenceIssues(Policy{}, "request.family", proxy, nil, nil, false, map[presenceVisit]bool{}); len(report) != 0 {
		t.Fatal(report)
	}

	doc = loadComponent(t, `
    Inner:
      type: object
      properties:
        enabled:
          type: boolean
          default: true
    Wrapped:
      allOf:
        - $ref: '#/components/schemas/Inner'
`)
	proxy = doc.Components.Schemas.GetOrZero("Wrapped")
	if codes := reportCodes(nestedDefaultIssues(Policy{}, "request.family", proxy, false, map[*base.Schema]bool{})); !slices.Contains(codes, "NESTED_FIELD_DEFAULT_UNSUPPORTED") {
		t.Fatalf("codes %v do not contain NESTED_FIELD_DEFAULT_UNSUPPORTED", codes)
	}

	// The default can sit on the wrapper of a field, next to allOf, not on the ref. The model
	// reads it there, so a new resource supports it.
	doc = loadComponent(t, `
    Mode:
      type: string
      enum: [MODE_UNSPECIFIED, MODE_FAST]
    Spec:
      type: object
      properties:
        mode:
          allOf:
            - $ref: '#/components/schemas/Mode'
          default: MODE_FAST
`)
	proxy = doc.Components.Schemas.GetOrZero("Spec")
	if codes := reportCodes(nestedDefaultIssues(Policy{}, "request.spec", proxy, false, map[*base.Schema]bool{})); slices.Contains(codes, "NESTED_FIELD_DEFAULT_UNSUPPORTED") {
		t.Fatalf("codes %v contain NESTED_FIELD_DEFAULT_UNSUPPORTED for a default on the wrapper", codes)
	}

	doc = loadComponent(t, `
    Inner:
      type: object
      properties:
        secret:
          type: string
          writeOnly: true
        name:
          type: string
          pattern: '^(?!x)[a-z]+$'
    Wrapped:
      allOf:
        - $ref: '#/components/schemas/Inner'
`)
	proxy = doc.Components.Schemas.GetOrZero("Wrapped")
	codes := reportCodes(unsupportedSchemaIssues(Policy{}, "request.family", proxy, true, map[*base.Schema]bool{}))
	for _, want := range []string{"FIELD_WRITE_ONLY_UNSUPPORTED", "STRING_PATTERN_UNSUPPORTED"} {
		if !slices.Contains(codes, want) {
			t.Fatalf("codes %v do not contain %s", codes, want)
		}
	}

	// The response schema is also allOf of one $ref. The inner component is a wrapper
	// that collapses, so the property inside it needs no presence mark.
	doc = loadComponent(t, `
    Box:
      type: object
      required: [value]
      properties:
        value:
          type: string
    Holder:
      type: object
      properties:
        box:
          allOf:
            - $ref: '#/components/schemas/Box'
    Request:
      allOf:
        - $ref: '#/components/schemas/Holder'
    Response:
      allOf:
        - $ref: '#/components/schemas/Holder'
`)
	request := doc.Components.Schemas.GetOrZero("Request")
	response := doc.Components.Schemas.GetOrZero("Response")
	policy := Policy{Existing: true, Unwrap: []string{"Box"}}
	if report := nestedPresenceIssues(policy, "request", request, response, nil, false, map[presenceVisit]bool{}); len(report) != 0 {
		t.Fatalf("collapsed wrapper property needs no presence mark: %v", report)
	}
}

func TestRequiredLifecycleParametersAreIneligible(t *testing.T) {
	spec := strings.Replace(string(validSpec(t)),
		"      operationId: ThingsService_CreateThing\n",
		"      operationId: ThingsService_CreateThing\n      parameters:\n        - name: tenantId\n          in: query\n          required: true\n          schema: {type: string}\n        - name: If-Match\n          in: header\n          required: true\n          schema: {type: string}\n", 1)
	doc, err := Load([]byte(spec))
	if err != nil {
		t.Fatal(err)
	}
	report := Validate(doc, "Thing", OperationIDs{})
	count := 0
	for _, item := range report {
		if item.Code == "REQUIRED_PARAMETER_UNSUPPORTED" {
			count++
		}
	}
	if count != 2 {
		t.Fatalf("got %d required-parameter issues, want 2: %v", count, report)
	}
	if _, err := Build(doc, "Thing"); err == nil || !strings.Contains(err.Error(), "required query parameter \"tenantId\"") {
		t.Fatalf("Build error = %v, want unsupported required parameter", err)
	}
}

func TestServerDefaultContract(t *testing.T) {
	base := string(validSpec(t))
	defaultBlock := "                enabled:\n                  type: boolean\n                  default: true\n                  x-coralogix-presence: true"
	noDefaultBlock := "                enabled:\n                  type: boolean\n                  x-coralogix-presence: true"
	undeclared := strings.ReplaceAll(base, defaultBlock, noDefaultBlock)
	doc, err := Load([]byte(undeclared))
	if err != nil {
		t.Fatal(err)
	}
	if codes := reportCodes(Validate(doc, "Thing", OperationIDs{})); !slices.Contains(codes, "FIELD_SERVER_DEFAULT_UNDECLARED") {
		t.Fatalf("codes %v do not contain FIELD_SERVER_DEFAULT_UNDECLARED", codes)
	}

	doc, err = Load([]byte(base))
	if err != nil {
		t.Fatal(err)
	}
	if report := Validate(doc, "Thing", OperationIDs{}); len(report) != 0 {
		t.Fatal(report)
	}

	// The first block is the Create field and the last block is the Update field.
	updateBlock := strings.LastIndex(base, defaultBlock)
	withUpdate := func(block string) string {
		return base[:updateBlock] + block + base[updateBlock+len(defaultBlock):]
	}
	doc, err = Load([]byte(withUpdate(noDefaultBlock)))
	if err != nil {
		t.Fatal(err)
	}
	if report := Validate(doc, "Thing", OperationIDs{}); len(report) != 0 {
		t.Fatalf("Update without the Create default: %v", report)
	}

	for name, spec := range map[string]string{
		"Update default only":      strings.Replace(base, defaultBlock, noDefaultBlock, 1),
		"different Update default": withUpdate(strings.Replace(defaultBlock, "default: true", "default: false", 1)),
	} {
		doc, err = Load([]byte(spec))
		if err != nil {
			t.Fatal(err)
		}
		if codes := reportCodes(Validate(doc, "Thing", OperationIDs{})); !slices.Contains(codes, "FIELD_DEFAULT_CONTRACT_INCONSISTENT") {
			t.Fatalf("%s: codes %v do not contain FIELD_DEFAULT_CONTRACT_INCONSISTENT", name, codes)
		}
	}

	invalid := strings.ReplaceAll(base, "default: true", "default: not-a-boolean")
	doc, err = Load([]byte(invalid))
	if err != nil {
		t.Fatal(err)
	}
	if codes := reportCodes(Validate(doc, "Thing", OperationIDs{})); !slices.Contains(codes, "FIELD_DEFAULT_INVALID") {
		t.Fatalf("codes %v do not contain FIELD_DEFAULT_INVALID", codes)
	}
}

// In existing mode, only a default line replaces the declared server default. Another line
// keeps the generated resource on the declared default, so the contract of it is still checked.
func TestExistingModeServerDefaultContract(t *testing.T) {
	base := string(validSpec(t))
	defaultBlock := "                enabled:\n                  type: boolean\n                  default: true\n                  x-coralogix-presence: true"
	noDefaultBlock := "                enabled:\n                  type: boolean\n                  x-coralogix-presence: true"
	updateBlock := strings.LastIndex(base, defaultBlock)
	different := base[:updateBlock] + strings.Replace(defaultBlock, "default: true", "default: false", 1) + base[updateBlock+len(defaultBlock):]
	released := Policy{Existing: true, Released: []string{"Thing.enabled"}}
	withDefault := Policy{Existing: true, Released: []string{"Thing.enabled"}, Defaults: []string{"Thing.enabled"}}
	tests := map[string]struct {
		spec   string
		policy Policy
		want   string // "" means no default issue
	}{
		"other line, different Update default":   {different, released, "FIELD_DEFAULT_CONTRACT_INCONSISTENT"},
		"default line, different Update default": {different, withDefault, ""},
		"other line, no declared default":        {strings.ReplaceAll(base, defaultBlock, noDefaultBlock), released, ""},
	}
	for name, test := range tests {
		t.Run(name, func(t *testing.T) {
			doc, err := Load([]byte(test.spec))
			if err != nil {
				t.Fatal(err)
			}
			codes := reportCodes(ValidateWithPolicy(doc, "Thing", OperationIDs{}, test.policy))
			hasDefaultIssue := slices.ContainsFunc(codes, func(c string) bool { return strings.Contains(c, "DEFAULT") })
			if test.want == "" && hasDefaultIssue || test.want != "" && !slices.Contains(codes, test.want) {
				t.Fatalf("codes = %v, want %q", codes, test.want)
			}
		})
	}
}

func TestWriteOnlyAndLookaroundPatternAreIneligible(t *testing.T) {
	base := string(validSpec(t))
	tests := map[string]struct {
		spec string
		code string
	}{
		"write only": {
			spec: strings.Replace(base, "        enabled:\n          type: boolean\n", "        enabled:\n          type: boolean\n          writeOnly: true\n", 1),
			code: "FIELD_WRITE_ONLY_UNSUPPORTED",
		},
		"pattern on a request enum": {
			spec: strings.Replace(base, "    ThingKind:\n      type: string\n", "    ThingKind:\n      type: string\n      pattern: '^[a-z]+$'\n", 1),
			code: "STRING_PATTERN_UNSUPPORTED",
		},
		"request pattern that Go cannot compile": {
			spec: strings.Replace(base, "                name:\n                  type: string\n", "                name:\n                  type: string\n                  pattern: '^(?!x)[a-z]+$'\n", 1),
			code: "STRING_PATTERN_UNSUPPORTED",
		},
	}
	for name, test := range tests {
		t.Run(name, func(t *testing.T) {
			doc, err := Load([]byte(test.spec))
			if err != nil {
				t.Fatal(err)
			}
			if codes := reportCodes(Validate(doc, "Thing", OperationIDs{})); !slices.Contains(codes, test.code) {
				t.Fatalf("codes %v do not contain %s", codes, test.code)
			}
		})
	}
}

// A pattern becomes a validator of the configuration. The configuration never
// sets a value that only the response has, so a pattern there is no issue.
func TestResponseOnlyPatternIsEligible(t *testing.T) {
	spec := strings.Replace(string(validSpec(t)),
		"        id:\n          type: string\n          description: The server-assigned identifier.\n",
		"        id:\n          type: string\n          pattern: '^[0-9a-f-]+$'\n          description: The server-assigned identifier.\n", 1)
	if !strings.Contains(spec, "pattern: '^[0-9a-f-]+$'") {
		t.Fatal("fixture text not found")
	}
	doc, err := Load([]byte(spec))
	if err != nil {
		t.Fatal(err)
	}
	if report := Validate(doc, "Thing", OperationIDs{}); len(report) != 0 {
		t.Fatalf("a pattern on the response-only id is ineligible: %v", report)
	}
}

// withNamePattern sets pattern on name in the Create body, the Update body, and
// Thing. Only Thing when requests is false.
func withNamePattern(t *testing.T, pattern string, requests bool) string {
	t.Helper()
	spec := string(validSpec(t))
	if requests {
		spec = strings.Replace(spec, "                name:\n                  type: string\n", "                name:\n                  type: string\n                  pattern: '"+pattern+"'\n", 2)
	}
	return strings.Replace(spec, "        name:\n          type: string\n", "        name:\n          type: string\n          pattern: '"+pattern+"'\n", 1)
}

func namePattern(t *testing.T, spec string, policy Policy) string {
	t.Helper()
	doc, err := Load([]byte(spec))
	if err != nil {
		t.Fatal(err)
	}
	if report := ValidateWithPolicy(doc, "Thing", OperationIDs{}, policy); len(report) != 0 {
		t.Fatalf("ineligible: %v", report)
	}
	r, err := BuildWithPolicy(doc, "Thing", OperationIDs{}, policy)
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range r.Fields {
		if f.Name == "name" {
			return f.Type.Pattern
		}
	}
	t.Fatal("no name field")
	return ""
}

func TestRequestPatternIsTheFieldPattern(t *testing.T) {
	const pattern = "^[a-z][a-z0-9-]*$"
	if got := namePattern(t, withNamePattern(t, pattern, true), Policy{}); got != pattern {
		t.Errorf("pattern = %q, want %q", got, pattern)
	}
	if got := namePattern(t, withNamePattern(t, `^[\s\S]*$`, true), Policy{}); got != "" {
		t.Errorf("free-text pattern = %q, want none", got)
	}
	// An existing resource keeps the released behavior: no pattern validator.
	if got := namePattern(t, withNamePattern(t, pattern, true), Policy{Existing: true}); got != "" {
		t.Errorf("existing-mode pattern = %q, want none", got)
	}
}

func TestRequestPatternMustMatchTheResponse(t *testing.T) {
	doc, err := Load([]byte(withNamePattern(t, "^[a-z]+$", false)))
	if err != nil {
		t.Fatal(err)
	}
	if codes := reportCodes(Validate(doc, "Thing", OperationIDs{})); !slices.Contains(codes, "FIELD_TYPE_INCONSISTENT") {
		t.Fatalf("codes %v do not contain FIELD_TYPE_INCONSISTENT", codes)
	}
}

func TestObjectPropertyCountsAreIneligible(t *testing.T) {
	base := string(validSpec(t))
	for _, keyword := range []string{"minProperties: 1", "maxProperties: 2"} {
		t.Run(keyword, func(t *testing.T) {
			spec := strings.Replace(base, "    Thing:\n      type: object\n", "    Thing:\n      type: object\n      "+keyword+"\n", 1)
			doc, err := Load([]byte(spec))
			if err != nil {
				t.Fatal(err)
			}
			if codes := reportCodes(Validate(doc, "Thing", OperationIDs{})); !slices.Contains(codes, "OBJECT_PROPERTY_COUNT_UNSUPPORTED") {
				t.Fatalf("codes %v do not contain OBJECT_PROPERTY_COUNT_UNSUPPORTED", codes)
			}
		})
	}
}

func TestExclusiveNumericBoundsAreIneligible(t *testing.T) {
	tests := map[string]string{
		"exclusive minimum": "      minimum: 0\n      exclusiveMinimum: true\n",
		"exclusive maximum": "      maximum: 10\n      exclusiveMaximum: true\n",
	}
	for name, bound := range tests {
		t.Run(name, func(t *testing.T) {
			doc := loadComponent(t, fmt.Sprintf(`
    Counter:
      type: integer
      format: int64
%s`, bound))
			_, problems := Survey(doc, "Counter")
			var report issue.Report
			for _, problem := range problems {
				report = append(report, schemaIssue(problem))
			}
			if codes := reportCodes(report); !slices.Contains(codes, "NUMERIC_EXCLUSIVE_BOUND_UNSUPPORTED") {
				t.Fatalf("codes %v do not contain NUMERIC_EXCLUSIVE_BOUND_UNSUPPORTED", codes)
			}
		})
	}
}

func TestRootOneOfMustMatchEveryLifecycle(t *testing.T) {
	base := string(validSpec(t))
	group := "\n              oneOf:\n                - required: [description]\n                - required: [destinations]"
	responseGroup := "\n      oneOf:\n        - required: [description]\n        - required: [destinations]"
	mismatch := strings.Replace(base, "    Thing:\n      type: object", "    Thing:\n      type: object"+responseGroup, 1)
	doc, err := Load([]byte(mismatch))
	if err != nil {
		t.Fatal(err)
	}
	if codes := reportCodes(Validate(doc, "Thing", OperationIDs{})); !slices.Contains(codes, "ROOT_ONEOF_LIFECYCLE_INCONSISTENT") {
		t.Fatalf("codes %v do not contain ROOT_ONEOF_LIFECYCLE_INCONSISTENT", codes)
	}

	matching := strings.Replace(base, "              title: CreateThingRequest\n              type: object", "              title: CreateThingRequest\n              type: object"+group, 1)
	matching = strings.Replace(matching, "              title: UpdateThingRequest\n              type: object", "              title: UpdateThingRequest\n              type: object"+group, 1)
	matching = strings.Replace(matching, "    Thing:\n      type: object", "    Thing:\n      type: object"+responseGroup, 1)
	doc, err = Load([]byte(matching))
	if err != nil {
		t.Fatal(err)
	}
	if report := Validate(doc, "Thing", OperationIDs{}); len(report) != 0 {
		t.Fatal(report)
	}
	resource, err := Build(doc, "Thing")
	if err != nil {
		t.Fatal(err)
	}
	if len(resource.Groups) != 1 || !slices.Equal(resource.Groups[0].Arms, []string{"description", "destinations"}) {
		t.Fatalf("root groups = %#v", resource.Groups)
	}
}

func TestCollectionContracts(t *testing.T) {
	doc := loadComponent(t, `
    Collections:
      type: object
      properties:
        ordered:
          type: array
          items: {type: string}
        unordered:
          type: array
          uniqueItems: true
          x-coralogix-collection: set
          items: {type: string}
        labels:
          type: object
          additionalProperties: {type: string}
`)
	typeValue, problems := Survey(doc, "Collections")
	if len(problems) != 0 {
		t.Fatalf("unexpected problems: %v", problems)
	}
	want := []Kind{List, Set, Map}
	for index, field := range typeValue.Fields {
		if field.Type.Kind != want[index] {
			t.Errorf("%s kind = %s, want %s", field.Name, field.Type.Kind, want[index])
		}
	}

	for name, schema := range map[string]string{
		"uniqueItems alone": `
    Bad:
      type: array
      uniqueItems: true
      items: {type: string}
`,
		"untyped map": `
    Bad:
      type: object
      additionalProperties: true
`,
	} {
		t.Run(name, func(t *testing.T) {
			_, problems := Survey(loadComponent(t, schema), "Bad")
			if len(problems) == 0 {
				t.Fatal("expected rejection")
			}
		})
	}
}

func TestCollectionSetPreservesMapGetAndListRequests(t *testing.T) {
	object := func(fieldKind Kind) *Type {
		return &Type{Kind: Object, WireKind: Object, Schema: "Item", Fields: []*Field{
			{Name: "enabled", Attrs: Attrs{Required: true}, Type: &Type{Kind: fieldKind, WireKind: fieldKind}},
			{Name: "scopes", Type: &Type{Kind: List, WireKind: List, Elem: &Type{Kind: String, WireKind: String}}},
		}}
	}
	policy := Policy{Sets: []string{"Thing.items"}}
	get := &Type{Kind: Map, WireKind: Map, Elem: object(Bool)}
	create := &Type{Kind: List, WireKind: List, Elem: object(Bool)}
	update := &Type{Kind: List, WireKind: List, Elem: object(Bool)}
	policy.asSet("Thing", "items", get)
	policy.asSet("Thing", "items", create)
	policy.asSet("Thing", "items", update)
	if err := mergeRequests("Thing.items", get, create, update); err != nil {
		t.Fatalf("explicit set override should accept a matching map/list pair: %v", err)
	}
	if got := get.CreateType(); got.Kind != Set || got.WireKind != List {
		t.Fatalf("Create type = (%s, wire %s), want (set, wire list)", got.Kind, got.WireKind)
	}
	if got := get.UpdateType(); got.Kind != Set || got.WireKind != List {
		t.Fatalf("Update type = (%s, wire %s), want (set, wire list)", got.Kind, got.WireKind)
	}

	t.Run("without override", func(t *testing.T) {
		response := &Type{Kind: Map, WireKind: Map, Elem: object(Object)}
		request := &Type{Kind: List, WireKind: List, Elem: object(Object)}
		if err := mergeRequests("Thing.items", response, request, request); err == nil {
			t.Fatal("expected map/list mismatch to fail without collection normalization")
		}
	})
	t.Run("mismatched values", func(t *testing.T) {
		response := &Type{Kind: Map, WireKind: Map, Elem: object(Bool)}
		request := &Type{Kind: List, WireKind: List, Elem: object(String)}
		policy.asSet("Thing", "items", response)
		policy.asSet("Thing", "items", request)
		if err := mergeRequests("Thing.items", response, request, request); err == nil {
			t.Fatal("expected a mismatched map value and list item to fail")
		}
	})
	t.Run("unsupported direction", func(t *testing.T) {
		response := &Type{Kind: List, WireKind: List, Elem: object(Bool)}
		request := &Type{Kind: Map, WireKind: Map, Elem: object(Bool)}
		policy.asSet("Thing", "items", response)
		policy.asSet("Thing", "items", request)
		if err := mergeRequests("Thing.items", response, request, request); err == nil {
			t.Fatal("expected list response/map request to fail")
		}
	})
}

func TestCollectionSetThenKeyedByProducesKeyedMap(t *testing.T) {
	object := &Type{Kind: Object, WireKind: Object, Schema: "Item", Fields: []*Field{
		{Name: "name", Type: &Type{Kind: String, WireKind: String}},
		{Name: "enabled", Type: &Type{Kind: Bool, WireKind: Bool}},
	}}
	policy := Policy{
		Sets: []string{"Thing.items"},
		KeyedBy: map[string]KeyedLine{
			"Thing.items": {Key: "name"},
		},
	}
	get := &Type{Kind: Map, WireKind: Map, Elem: object}
	create := &Type{Kind: List, WireKind: List, Elem: object}
	update := &Type{Kind: List, WireKind: List, Elem: object}
	for _, typ := range []*Type{get, create, update} {
		policy.asSet("Thing", "items", typ)
	}
	if err := mergeRequests("Thing.items", get, create, update); err != nil {
		t.Fatalf("collection: set followed by keyedBy should accept matching item types: %v", err)
	}
	if get.Kind != Map || get.Keyed == nil {
		t.Fatalf("resource response kind = %s, keyed = %#v; want a keyed map", get.Kind, get.Keyed)
	}
	if got := get.CreateType(); got.Kind != Map || got.WireKind != List || got.Keyed == nil {
		t.Fatalf("resource Create type = (%s, wire %s), keyed = %#v; want keyed map backed by API list", got.Kind, got.WireKind, got.Keyed)
	}
}

func TestPatchUpdateContract(t *testing.T) {
	data := validSpec(t)
	doc, err := Load(data)
	if err != nil {
		t.Fatal(err)
	}
	resource, err := Build(doc, "Thing")
	if err != nil {
		t.Fatal(err)
	}
	if resource.Replace || resource.UpdateMask != "updateMask" {
		t.Fatalf("PATCH resource = replace %t, mask %q", resource.Replace, resource.UpdateMask)
	}

	withoutPattern := strings.Replace(string(data), "            pattern: '^[a-z][A-Za-z0-9]*(\\.[a-z][A-Za-z0-9]*)*(,[a-z][A-Za-z0-9]*(\\.[a-z][A-Za-z0-9]*)*)*$'\n", "", 1)
	doc, err = Load([]byte(withoutPattern))
	if err != nil {
		t.Fatal(err)
	}
	if codes := reportCodes(Validate(doc, "Thing", OperationIDs{})); !slices.Contains(codes, "UPDATE_MASK_CONTRACT_MISSING") {
		t.Fatalf("codes %v do not contain UPDATE_MASK_CONTRACT_MISSING", codes)
	}

	legacyBody := removeMaskQuery(t, string(data))
	withoutMask := legacyBody
	legacyBody = strings.Replace(legacyBody,
		"                labels:\n                  type: object\n                  additionalProperties: {type: string}\n",
		"                labels:\n                  type: object\n                  additionalProperties: {type: string}\n                updateMask:\n                  type: string\n                  pattern: '^[a-z][A-Za-z0-9]*(\\.[a-z][A-Za-z0-9]*)*(,[a-z][A-Za-z0-9]*(\\.[a-z][A-Za-z0-9]*)*)*$'\n", 1)
	if legacyBody == withoutMask {
		t.Fatal("the legacy body-mask fixture did not change the spec")
	}
	doc, err = Load([]byte(legacyBody))
	if err != nil {
		t.Fatal(err)
	}
	if codes := reportCodes(Validate(doc, "Thing", OperationIDs{})); !slices.Contains(codes, "CLEAR_BEHAVIOR_UNKNOWN") {
		t.Fatalf("legacy body-mask codes %v do not contain CLEAR_BEHAVIOR_UNKNOWN", codes)
	}

	optionalQuery := strings.Replace(string(data), "          required: true\n", "", 1)
	doc, err = Load([]byte(optionalQuery))
	if err != nil {
		t.Fatal(err)
	}
	if codes := reportCodes(Validate(doc, "Thing", OperationIDs{})); !slices.Contains(codes, "CLEAR_BEHAVIOR_UNKNOWN") {
		t.Fatalf("optional query-mask codes %v do not contain CLEAR_BEHAVIOR_UNKNOWN", codes)
	}
}

func TestBodyUpdateMaskIsOmitted(t *testing.T) {
	withMask := updateBodyMask(t, string(validSpec(t)), true)
	doc, err := Load([]byte(withMask))
	if err != nil {
		t.Fatal(err)
	}
	resource, err := BuildWithPolicy(doc, "Thing", OperationIDs{}, Policy{Existing: true, UpdateMaskInBody: true})
	if err != nil {
		t.Fatal(err)
	}
	if !resource.MaskInBody || resource.UpdateMask != "updateMask" || resource.UpdateMaskPattern == "" {
		t.Fatalf("body %t, mask %q, pattern %q", resource.MaskInBody, resource.UpdateMask, resource.UpdateMaskPattern)
	}

	both := updateBodyMask(t, string(validSpec(t)), false)
	doc, err = Load([]byte(both))
	if err != nil {
		t.Fatal(err)
	}
	_, err = BuildWithPolicy(doc, "Thing", OperationIDs{}, Policy{Existing: true, UpdateMaskInBody: true})
	if err == nil || !strings.Contains(err.Error(), "both") {
		t.Fatalf("err = %v, want the mask to be rejected as both a body property and a parameter", err)
	}
}

func TestBodyUpdateMaskRejectsNestedOneOf(t *testing.T) {
	dotted := updateBodyMask(t, string(validSpec(t)), true)
	top := strings.Replace(dotted,
		"pattern: '^[a-z][A-Za-z0-9]*(\\.[a-z][A-Za-z0-9]*)*(,[a-z][A-Za-z0-9]*(\\.[a-z][A-Za-z0-9]*)*)*$'",
		"pattern: '^[a-zA-Z_][a-zA-Z0-9_]*(,[a-zA-Z_][a-zA-Z0-9_]*)*$'", 1)
	if top == dotted {
		t.Fatal("cannot locate the body mask pattern")
	}
	body := Policy{Existing: true, UpdateMaskInBody: true}
	if codes := maskCodes(t, top, body); !slices.Contains(codes, "UPDATE_MASK_NESTED_ONEOF_UNSUPPORTED") {
		t.Fatalf("codes %v do not contain UPDATE_MASK_NESTED_ONEOF_UNSUPPORTED", codes)
	}
	if codes := maskCodes(t, dotted, body); slices.Contains(codes, "UPDATE_MASK_NESTED_ONEOF_UNSUPPORTED") {
		t.Fatalf("codes %v, a pattern that accepts an arm path must not reject the nested oneOf", codes)
	}
}

func maskCodes(t *testing.T, spec string, p Policy) []string {
	t.Helper()
	doc, err := Load([]byte(spec))
	if err != nil {
		t.Fatal(err)
	}
	return reportCodes(ValidateWithPolicy(doc, "Thing", OperationIDs{}, p))
}

// updateBodyMask adds an optional updateMask string to the Update body. dropQuery
// removes the updateMask query parameter.
func updateBodyMask(t *testing.T, spec string, dropQuery bool) string {
	t.Helper()
	start := strings.Index(spec, "operationId: ThingsService_UpdateThing")
	if start < 0 {
		t.Fatal("cannot locate the update operation")
	}
	tail := spec[start:]
	if dropQuery {
		params := strings.Index(tail, "      parameters:\n")
		body := strings.Index(tail, "      requestBody:\n")
		if params < 0 || body < 0 || params > body {
			t.Fatal("cannot locate the update mask parameter")
		}
		tail = tail[:params] + tail[body:]
	}
	labels := "                labels:\n                  type: object\n                  additionalProperties: {type: string}\n"
	if !strings.Contains(tail, labels) {
		t.Fatal("cannot locate the update body")
	}
	tail = strings.Replace(tail, labels, labels+"                updateMask:\n                  type: string\n                  pattern: '^[a-z][A-Za-z0-9]*(\\.[a-z][A-Za-z0-9]*)*(,[a-z][A-Za-z0-9]*(\\.[a-z][A-Za-z0-9]*)*)*$'\n", 1)
	return spec[:start] + tail
}

func TestUpdateMaskProtoName(t *testing.T) {
	data := string(validSpec(t))
	protoName := strings.Replace(data, "        - name: updateMask\n", "        - name: update_mask\n", 1)
	if protoName == data {
		t.Fatal("cannot rename the updateMask query parameter")
	}
	doc, err := Load([]byte(protoName))
	if err != nil {
		t.Fatal(err)
	}
	resource, err := Build(doc, "Thing")
	if err != nil {
		t.Fatal(err)
	}
	if resource.UpdateMask != "update_mask" || resource.UpdateMaskPattern == "" {
		t.Fatalf("mask %q, pattern %q", resource.UpdateMask, resource.UpdateMaskPattern)
	}

	bothNames := strings.Replace(data, "        - name: updateMask\n", "        - name: update_mask\n          in: query\n          schema: {type: string}\n        - name: updateMask\n", 1)
	doc, err = Load([]byte(bothNames))
	if err != nil {
		t.Fatal(err)
	}
	if codes := reportCodes(Validate(doc, "Thing", OperationIDs{})); !slices.Contains(codes, "CLEAR_BEHAVIOR_UNKNOWN") {
		t.Fatalf("codes %v do not contain CLEAR_BEHAVIOR_UNKNOWN", codes)
	}
}

func TestSingleAllOfResponseIsDirect(t *testing.T) {
	direct := "              schema:\n                $ref: '#/components/schemas/Thing'\n"
	allOf := "              schema:\n                description: The thing.\n                allOf:\n                  - $ref: '#/components/schemas/%s'\n"
	spec := strings.ReplaceAll(string(validSpec(t)), direct, fmt.Sprintf(allOf, "Thing"))
	doc, err := Load([]byte(spec))
	if err != nil {
		t.Fatal(err)
	}
	if report := Validate(doc, "Thing", OperationIDs{}); len(report) != 0 {
		t.Fatalf("allOf responses are ineligible: %v", report)
	}
	resource, err := Build(doc, "Thing")
	if err != nil {
		t.Fatal(err)
	}
	for _, op := range []Operation{resource.Create, resource.Get, resource.Update} {
		if !op.Response.Direct || op.Response.Schema != "Thing" {
			t.Errorf("%s response = %+v, want the direct Thing", op.OperationID, op.Response)
		}
	}

	wrapped := strings.Replace(string(validSpec(t)), direct, fmt.Sprintf(allOf, "CreateThingResponse"), 1)
	wrapped = strings.Replace(wrapped, "    DeleteThingResponse:\n", "    CreateThingResponse:\n      type: object\n      required: [thing]\n      properties:\n        thing:\n          $ref: '#/components/schemas/Thing'\n    DeleteThingResponse:\n", 1)
	doc, err = Load([]byte(wrapped))
	if err != nil {
		t.Fatal(err)
	}
	if codes := reportCodes(Validate(doc, "Thing", OperationIDs{})); !slices.Contains(codes, "RESPONSE_WRAPPER_UNSUPPORTED") {
		t.Fatalf("codes %v do not contain RESPONSE_WRAPPER_UNSUPPORTED", codes)
	}
}

func TestDeleteResponseCanBeInlineEmptyObject(t *testing.T) {
	ref := "                $ref: '#/components/schemas/DeleteThingResponse'\n"
	for name, c := range map[string]struct {
		schema   string
		eligible bool
	}{
		"empty object, as for google.protobuf.Empty": {"                type: object\n", true},
		"object with fields":                         {"                type: object\n                properties:\n                  ok:\n                    type: boolean\n", false},
	} {
		spec := strings.Replace(string(validSpec(t)), ref, c.schema, 1)
		doc, err := Load([]byte(spec))
		if err != nil {
			t.Fatal(err)
		}
		codes := reportCodes(Validate(doc, "Thing", OperationIDs{}))
		if c.eligible != (len(codes) == 0) {
			t.Fatalf("%s: codes %v, want eligible=%v", name, codes, c.eligible)
		}
		if !c.eligible {
			continue
		}
		resource, err := Build(doc, "Thing")
		if err != nil {
			t.Fatal(err)
		}
		if got := resource.Delete.Response; !got.Empty || got.Schema != "" {
			t.Errorf("%s: Delete response = %+v, want an empty response with no component", name, got)
		}
	}
}

func TestPutUpdateContract(t *testing.T) {
	data := validSpec(t)
	put := strings.Replace(string(data), "    patch:\n", "    put:\n", 1)
	put = strings.Replace(put, "ThingsService_UpdateThing", "ThingsService_ReplaceThing", 1)
	put = removeMaskQuery(t, put)
	doc, err := Load([]byte(put))
	if err != nil {
		t.Fatal(err)
	}
	if report := Validate(doc, "Thing", OperationIDs{}); len(report) != 0 {
		t.Fatal(report)
	}
	resource, err := Build(doc, "Thing")
	if err != nil {
		t.Fatal(err)
	}
	if !resource.Replace || resource.UpdateMask != "" {
		t.Fatalf("PUT resource = replace %t, mask %q", resource.Replace, resource.UpdateMask)
	}

	_, err = BuildWithPolicy(doc, "Thing", OperationIDs{}, Policy{Existing: true, UpdateMaskInBody: true})
	if err == nil || !strings.Contains(err.Error(), "full replace") {
		t.Fatalf("err = %v, want api.updateMaskInBody rejected on a PUT", err)
	}
}

func TestUpdateIDInBodyIsIneligible(t *testing.T) {
	for _, method := range []string{"patch", "put"} {
		t.Run(method, func(t *testing.T) {
			spec := collectionUpdateSpec(t, string(validSpec(t)), method)
			doc, err := Load([]byte(spec))
			if err != nil {
				t.Fatal(err)
			}
			codes := reportCodes(Validate(doc, "Thing", OperationIDs{}))
			if !slices.Contains(codes, "UPDATE_ID_IN_BODY_UNSUPPORTED") {
				t.Fatalf("codes %v do not contain UPDATE_ID_IN_BODY_UNSUPPORTED", codes)
			}
		})
	}
}

func TestGetResponseIDMustBeRequired(t *testing.T) {
	spec := strings.Replace(string(validSpec(t)), "      required: [id, name, enabled, kind, config, status, createTime, updateTime]\n", "      required: [name, enabled, kind, config, status, createTime, updateTime]\n", 1)
	doc, err := Load([]byte(spec))
	if err != nil {
		t.Fatal(err)
	}
	if codes := reportCodes(Validate(doc, "Thing", OperationIDs{})); !slices.Contains(codes, "RESOURCE_ID_OPTIONAL") {
		t.Fatalf("codes %v do not contain RESOURCE_ID_OPTIONAL", codes)
	}
}

func TestRequestRequirednessContract(t *testing.T) {
	doc, err := Load(validSpec(t))
	if err != nil {
		t.Fatal(err)
	}
	if report := Validate(doc, "Thing", OperationIDs{}); len(report) != 0 {
		t.Fatalf("Create-required and Update-optional must be eligible: %v", report)
	}

	spec := optionalCreateRequiredUpdateSpec(t, string(validSpec(t)))
	doc, err = Load([]byte(spec))
	if err != nil {
		t.Fatal(err)
	}
	if codes := reportCodes(Validate(doc, "Thing", OperationIDs{})); !slices.Contains(codes, "FIELD_REQUIREDNESS_UNSUPPORTED") {
		t.Fatalf("codes %v do not contain FIELD_REQUIREDNESS_UNSUPPORTED", codes)
	}
}

func optionalCreateRequiredUpdateSpec(t *testing.T, spec string) string {
	t.Helper()
	spec = strings.Replace(spec,
		"              required: [name, kind, config]\n",
		"              required: [kind, config]\n", 1)
	spec = strings.Replace(spec,
		"              title: UpdateThingRequest\n              type: object\n              required: []\n              properties:\n",
		"              title: UpdateThingRequest\n              type: object\n              required: [name]\n              properties:\n", 1)
	spec = strings.Replace(spec, "      required: [id, name, enabled, kind, config, status, createTime, updateTime]\n", "      required: [id, enabled, kind, config, status, createTime, updateTime]\n", 1)
	if !strings.Contains(spec, "title: UpdateThingRequest\n              type: object\n              required: [name]") {
		t.Fatal("cannot build requiredness fixture")
	}
	return spec
}

func replaceOperationBodySchema(t *testing.T, spec, operationID, replacement string) string {
	t.Helper()
	operation := strings.Index(spec, "operationId: "+operationID)
	if operation < 0 {
		t.Fatalf("operation %s not found", operationID)
	}
	const schemaMarker = "            schema:\n"
	schema := strings.Index(spec[operation:], schemaMarker)
	if schema < 0 {
		t.Fatalf("request schema for %s not found", operationID)
	}
	schema += operation + len(schemaMarker)
	responses := strings.Index(spec[schema:], "      responses:\n")
	if responses < 0 {
		t.Fatalf("responses for %s not found", operationID)
	}
	responses += schema
	return spec[:schema] + replacement + spec[responses:]
}

func TestResourceIDTypes(t *testing.T) {
	for _, format := range []string{"int32", "int64"} {
		t.Run(format, func(t *testing.T) {
			doc, err := Load(integerIDSpec(t, validSpec(t), format))
			if err != nil {
				t.Fatal(err)
			}
			if report := Validate(doc, "Thing", OperationIDs{}); len(report) != 0 {
				t.Fatal(report)
			}
			resource, err := Build(doc, "Thing")
			if err != nil {
				t.Fatal(err)
			}
			if resource.IDType == nil || resource.IDType.Kind != Integer || resource.IDType.Format != format {
				t.Fatalf("ID type = %#v, want integer/%s", resource.IDType, format)
			}
		})
	}

	t.Run("unsupported", func(t *testing.T) {
		spec := string(validSpec(t))
		spec = strings.Replace(spec, "        schema:\n          type: string\n    get:\n", "        schema:\n          type: boolean\n    get:\n", 1)
		spec = strings.Replace(spec, "        id:\n          type: string\n          description: The server-assigned identifier.\n", "        id:\n          type: boolean\n          description: The server-assigned identifier.\n", 1)
		doc, err := Load([]byte(spec))
		if err != nil {
			t.Fatal(err)
		}
		if codes := reportCodes(Validate(doc, "Thing", OperationIDs{})); !slices.Contains(codes, "RESOURCE_ID_TYPE_UNSUPPORTED") {
			t.Fatalf("codes %v do not contain RESOURCE_ID_TYPE_UNSUPPORTED", codes)
		}
	})

	t.Run("inconsistent", func(t *testing.T) {
		spec := integerIDSpec(t, validSpec(t), "int32")
		spec = []byte(strings.Replace(string(spec), "        id:\n          type: integer\n          format: int32\n", "        id:\n          type: integer\n          format: int64\n", 1))
		doc, err := Load(spec)
		if err != nil {
			t.Fatal(err)
		}
		if codes := reportCodes(Validate(doc, "Thing", OperationIDs{})); !slices.Contains(codes, "RESOURCE_ID_TYPE_INCONSISTENT") {
			t.Fatalf("codes %v do not contain RESOURCE_ID_TYPE_INCONSISTENT", codes)
		}
	})
}

func TestWrappedResourceResponsesAreIneligible(t *testing.T) {
	spec := strings.Replace(string(validSpec(t)), "$ref: '#/components/schemas/Thing'", "$ref: '#/components/schemas/CreateThingResponse'", 1)
	spec = strings.Replace(spec, "    DeleteThingResponse:\n", "    CreateThingResponse:\n      type: object\n      required: [thing]\n      properties:\n        thing:\n          $ref: '#/components/schemas/Thing'\n    DeleteThingResponse:\n", 1)
	doc, err := Load([]byte(spec))
	if err != nil {
		t.Fatal(err)
	}
	if codes := reportCodes(Validate(doc, "Thing", OperationIDs{})); !slices.Contains(codes, "RESPONSE_WRAPPER_UNSUPPORTED") {
		t.Fatalf("codes %v do not contain RESPONSE_WRAPPER_UNSUPPORTED", codes)
	}
}

func integerIDSpec(t *testing.T, spec []byte, format string) []byte {
	t.Helper()
	value := string(spec)
	pathID := "        schema:\n          type: string\n    get:\n"
	pathIntegerID := fmt.Sprintf("        schema:\n          type: integer\n          format: %s\n    get:\n", format)
	value = strings.Replace(value, pathID, pathIntegerID, 1)
	responseID := "        id:\n          type: string\n          description: The server-assigned identifier.\n"
	responseIntegerID := fmt.Sprintf("        id:\n          type: integer\n          format: %s\n          description: The server-assigned identifier.\n", format)
	value = strings.Replace(value, responseID, responseIntegerID, 1)
	if !strings.Contains(value, pathIntegerID) || !strings.Contains(value, responseIntegerID) {
		t.Fatalf("cannot convert synthetic ID to %s", format)
	}
	return []byte(value)
}

func collectionUpdateSpec(t *testing.T, spec, method string) string {
	t.Helper()
	if method == "put" {
		spec = strings.Replace(spec, "    patch:\n", "    put:\n", 1)
		spec = strings.Replace(spec, "ThingsService_UpdateThing", "ThingsService_ReplaceThing", 1)
		spec = removeMaskQuery(t, spec)
	}
	start := strings.Index(spec, "    "+method+":\n")
	end := strings.Index(spec[start:], "    delete:\n")
	item := strings.Index(spec, "  /things/{id}:\n")
	if start < 0 || end < 0 || item < 0 {
		t.Fatal("cannot locate Update operation")
	}
	end += start
	update := spec[start:end]
	spec = spec[:start] + spec[end:]
	spec = spec[:item] + update + spec[item:]
	marker := "              type: object\n              required: []\n              properties:\n"
	replacement := "              type: object\n              required: [id]\n              properties:\n                id:\n                  type: string\n"
	operation := "operationId: ThingsService_" + map[string]string{"patch": "Update", "put": "Replace"}[method] + "Thing"
	position := strings.Index(spec, operation)
	if position < 0 {
		t.Fatalf("cannot locate %s", operation)
	}
	tail := strings.Replace(spec[position:], marker, replacement, 1)
	if tail == spec[position:] {
		t.Fatal("cannot add Update body id")
	}
	return spec[:position] + tail
}

func removeMaskQuery(t *testing.T, spec string) string {
	t.Helper()
	start := strings.Index(spec, "      parameters:\n")
	if start < 0 {
		t.Fatal("cannot locate updateMask query parameter")
	}
	end := strings.Index(spec[start:], "      requestBody:\n")
	if end < 0 {
		t.Fatal("cannot locate updateMask query parameter")
	}
	return spec[:start] + spec[start+end:]
}

func TestSchemaIssuesAreAggregatedAndSorted(t *testing.T) {
	doc := loadComponent(t, `
    Broken:
      type: object
      properties:
        fooBar: {type: string}
        foo_bar: {type: string}
        children:
          type: array
          items: {$ref: '#/components/schemas/Broken'}
        free:
          type: object
          additionalProperties: true
        variant:
          anyOf:
            - {type: string}
            - {type: integer, format: int64}
`)
	report := Validate(doc, "Broken", OperationIDs{})
	codes := reportCodes(report)
	for _, want := range []string{"GO_NAME_COLLISION", "MAP_VALUE_TYPE_UNSUPPORTED", "SCHEMA_RECURSIVE", "UNION_SHAPE_UNSUPPORTED"} {
		if !slices.Contains(codes, want) {
			t.Errorf("codes %v do not contain %s", codes, want)
		}
	}
	if got := report.Normalize(); !slices.Equal(report, got) {
		t.Fatalf("report is not normalized:\n%v\nwant:\n%v", report, got)
	}
}

func TestOperationDiscoveryAndExplicitSelection(t *testing.T) {
	data := string(validSpec(t))
	extra := `  /other-things:
    post:
      tags: [Things Service]
      operationId: Other_CreateThing
      requestBody:
        required: true
        content:
          application/json:
            schema:
              title: OtherCreateThingRequest
              type: object
              required: [name]
              properties:
                name: {type: string}
                enabled: {type: boolean, x-coralogix-presence: true}
                count: {type: integer, format: int64, x-coralogix-presence: true}
      responses:
        '200':
          description: Created
          content:
            application/json:
              schema: {$ref: '#/components/schemas/Thing'}
`
	data = strings.Replace(data, "components:\n", extra+"components:\n", 1)
	doc, err := Load([]byte(data))
	if err != nil {
		t.Fatal(err)
	}
	if codes := reportCodes(Validate(doc, "Thing", OperationIDs{})); !slices.Contains(codes, "OPERATION_AMBIGUOUS") {
		t.Fatalf("codes %v do not contain OPERATION_AMBIGUOUS", codes)
	}
	ids := OperationIDs{Create: "ThingsService_CreateThing"}
	if report := Validate(doc, "Thing", ids); len(report) != 0 {
		t.Fatal(report)
	}
	resource, err := BuildWithOperationIDs(doc, "Thing", ids)
	if err != nil {
		t.Fatal(err)
	}
	if resource.Create.OperationID != ids.Create {
		t.Fatalf("selected %q, want %q", resource.Create.OperationID, ids.Create)
	}
}

func TestOperationDocumentOrderDoesNotChangeSelection(t *testing.T) {
	original := string(validSpec(t))
	collectionStart := strings.Index(original, "  /things:\n")
	itemStart := strings.Index(original, "  /things/{id}:\n")
	componentsStart := strings.Index(original, "components:\n")
	if collectionStart < 0 || itemStart < 0 || componentsStart < 0 {
		t.Fatal("cannot locate path blocks")
	}
	reordered := original[:collectionStart] + original[itemStart:componentsStart] + original[collectionStart:itemStart] + original[componentsStart:]
	var resources []*Resource
	for _, data := range []string{original, reordered} {
		doc, err := Load([]byte(data))
		if err != nil {
			t.Fatal(err)
		}
		resource, err := Build(doc, "Thing")
		if err != nil {
			t.Fatal(err)
		}
		resources = append(resources, resource)
	}
	if !reflect.DeepEqual(resources[0], resources[1]) {
		t.Fatalf("operation order changed selection:\n%#v\n%#v", resources[0], resources[1])
	}
}

func validSpec(t *testing.T) []byte {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("testdata", "openapi.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	return data
}

func loadComponent(t *testing.T, schemas string) *DocumentAlias {
	t.Helper()
	doc, err := Load([]byte("openapi: 3.0.3\ninfo: {title: test, version: 1.0.0}\npaths: {}\ncomponents:\n  schemas:\n" + schemas))
	if err != nil {
		t.Fatal(err)
	}
	return (*DocumentAlias)(doc)
}

// DocumentAlias keeps the helper signature short without changing model APIs.
type DocumentAlias = v3.Document

func reportCodes(report issue.Report) []string {
	normalized := report.Normalize()
	codes := make([]string, 0, len(normalized))
	for _, item := range normalized {
		codes = append(codes, item.Code)
	}
	return codes
}

// specType returns the type of the spec field of the fixture, with the
// request components that Build merged into it.
func specType(t *testing.T) *Type {
	t.Helper()
	doc, err := Load(validSpec(t))
	if err != nil {
		t.Fatal(err)
	}
	r, err := Build(doc, "Thing")
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range r.Fields {
		if f.Name == "spec" {
			return f.Type
		}
	}
	t.Fatal("no spec field")
	return nil
}

func TestNestedFieldLifecycle(t *testing.T) {
	spec := specType(t)
	if spec.CreateSchema != "ThingSpecCreate" || spec.UpdateSchema != "ThingSpecUpdate" {
		t.Fatalf("request components = %s, %s", spec.CreateSchema, spec.UpdateSchema)
	}
	item := fieldNamed(spec.Fields, "items").Type.Elem
	source := fieldNamed(spec.Fields, "source").Type
	target := fieldNamed(spec.Fields, "targets").Type.Elem
	for _, test := range []struct {
		object *Type
		field  string
		want   Behavior
	}{
		{spec, "mode", Normal},
		{spec, "region", Immutable},
		{spec, "revision", Computed},
		{spec, "source", Computed},
		{spec, "items", Normal},
		{spec, "targets", Immutable},
		{target, "id", Computed}, // inside an immutable value, Create does not send it
		{target, "name", Normal},
		{item, "id", Computed},
		{item, "key", Immutable},
		{item, "name", Normal},
		{source, "origin", ""}, // inside a computed value
	} {
		if got := fieldNamed(test.object.Fields, test.field).Behavior; got != test.want {
			t.Errorf("%s.%s = %q, want %q", test.object.Schema, test.field, got, test.want)
		}
	}
}

func TestNestedRequestTypes(t *testing.T) {
	spec := specType(t)
	create, update := spec.CreateType(), spec.UpdateType()
	if create.Schema != "ThingSpecCreate" || create.Model != "ThingSpec" || !slices.Equal(fieldNames(create), []string{"mode", "region", "weight", "items", "targets"}) {
		t.Errorf("Create type = %s for %s with %v", create.Schema, create.Model, fieldNames(create))
	}
	if update.Schema != "ThingSpecUpdate" || !slices.Equal(fieldNames(update), []string{"mode", "weight", "items"}) {
		t.Errorf("Update type = %s with %v", update.Schema, fieldNames(update))
	}
	updateItem := fieldNamed(update.Fields, "items").Type.Elem
	if updateItem.Schema != "ThingItemUpdate" || updateItem.Model != "ThingItem" || !slices.Equal(fieldNames(updateItem), []string{"name", "startTime"}) {
		t.Errorf("Update item type = %s for %s with %v", updateItem.Schema, updateItem.Model, fieldNames(updateItem))
	}
}

func TestNestedFieldContract(t *testing.T) {
	const updateItem = "    ThingItemUpdate:\n      type: object\n      required: [name]\n      properties:\n        name:\n          type: string\n          minLength: 1\n"
	tests := map[string]struct {
		old, new, code, location string
	}{
		"different kind": {
			updateItem, strings.Replace(updateItem, "type: string\n          minLength: 1", "type: boolean\n          x-coralogix-presence: true", 1),
			"FIELD_TYPE_INCONSISTENT", "components.schemas.Thing.spec.items[].name",
		},
		"different limits": {
			updateItem, strings.Replace(updateItem, "minLength: 1", "minLength: 2", 1),
			"FIELD_TYPE_INCONSISTENT", "components.schemas.Thing.spec.items[].name",
		},
		"request field missing from the response": {
			updateItem, updateItem + "        extra:\n          type: string\n          x-coralogix-presence: true\n",
			"FIELD_LIFECYCLE_UNSUPPORTED", "components.schemas.Thing.spec.items[].extra",
		},
		"Update field missing from Create, required in Update": {
			updateItem, strings.Replace(updateItem, "required: [name]", "required: [name, id]", 1) + "        id:\n          type: string\n          x-coralogix-presence: true\n",
			"FIELD_ECHO_ON_UPDATE_UNSUPPORTED", "components.schemas.Thing.spec.items[].id",
		},
		"optional in Create, required in Update": {
			"    ThingSpecUpdate:\n      type: object\n      required: []\n", "    ThingSpecUpdate:\n      type: object\n      required: [mode]\n",
			"FIELD_REQUIREDNESS_UNSUPPORTED", "components.schemas.Thing.spec.mode",
		},
		"different oneOf arms": {
			"                config:\n                  allOf:\n                    - $ref: '#/components/schemas/ThingConfig'\n",
			"                config:\n                  $ref: '#/components/schemas/ThingConfigUpdate'\n",
			"FIELD_TYPE_INCONSISTENT", "components.schemas.Thing.config",
		},
	}
	for name, test := range tests {
		t.Run(name, func(t *testing.T) {
			spec := string(validSpec(t))
			if !strings.Contains(spec, test.old) {
				t.Fatal("fixture text not found")
			}
			spec = strings.Replace(spec, test.old, test.new, 1)
			spec = strings.Replace(spec, "    DeleteThingResponse:\n",
				"    ThingConfigUpdate:\n      type: object\n      required: []\n      properties:\n        http:\n          $ref: '#/components/schemas/HttpThingConfig'\n      oneOf:\n        - required: [http]\n    DeleteThingResponse:\n", 1)
			doc, err := Load([]byte(spec))
			if err != nil {
				t.Fatal(err)
			}
			var found []issue.Issue
			for _, item := range Validate(doc, "Thing", OperationIDs{}) {
				if item.Location == test.location {
					found = append(found, item)
				}
			}
			// Validate and Build report the same issue once.
			if len(found) != 1 || found[0].Code != test.code {
				t.Fatalf("issues at %s = %v, want one %s", test.location, found, test.code)
			}
		})
	}
}

// looseConfigSpec returns the fixture with the config oneOf of the given
// request and response schemas replaced by ThingConfigLoose, a copy that
// allows no arm. Create, Update, and the response are "create", "update", and
// "get".
func looseConfigSpec(t *testing.T, loose ...string) string {
	t.Helper()
	spec := string(validSpec(t))
	refs := map[string][2]string{
		"create": {"                config:\n                  $ref: '#/components/schemas/ThingConfig'\n                spec:\n", "                config:\n                  $ref: '#/components/schemas/ThingConfigLoose'\n                spec:\n"},
		"update": {"                config:\n                  allOf:\n                    - $ref: '#/components/schemas/ThingConfig'\n", "                config:\n                  $ref: '#/components/schemas/ThingConfigLoose'\n"},
		"get":    {"        config:\n          $ref: '#/components/schemas/ThingConfig'\n        status:\n", "        config:\n          $ref: '#/components/schemas/ThingConfigLoose'\n        status:\n"},
	}
	for _, op := range loose {
		if !strings.Contains(spec, refs[op][0]) {
			t.Fatalf("fixture text for %s not found", op)
		}
		spec = strings.Replace(spec, refs[op][0], refs[op][1], 1)
	}
	return strings.Replace(spec, "    DeleteThingResponse:\n", `    ThingConfigLoose:
      type: object
      required: []
      properties:
        http:
          $ref: '#/components/schemas/HttpThingConfig'
        queue:
          $ref: '#/components/schemas/QueueThingConfig'
      oneOf:
        - required: [http]
        - required: [queue]
        - not:
            anyOf:
              - required: [http]
              - required: [queue]
    DeleteThingResponse:
`, 1)
}

func TestOneOfNoArmRule(t *testing.T) {
	tests := map[string]struct {
		loose []string
		issue string // "" when eligible
	}{
		"Update and response allow no arm":      {loose: []string{"update", "get"}},
		"only Update allows no arm":             {loose: []string{"update"}},
		"Create allows no arm, response not":    {loose: []string{"create"}, issue: "the resource response requires one"},
		"Create and response allow, Update not": {loose: []string{"create", "get"}, issue: "the Update request requires one"},
	}
	for name, test := range tests {
		t.Run(name, func(t *testing.T) {
			doc, err := Load([]byte(looseConfigSpec(t, test.loose...)))
			if err != nil {
				t.Fatal(err)
			}
			var found []issue.Issue
			for _, item := range Validate(doc, "Thing", OperationIDs{}) {
				if item.Location == "components.schemas.Thing.config" {
					found = append(found, item)
				}
			}
			if test.issue == "" {
				if len(found) != 0 {
					t.Fatalf("issues = %v, want none", found)
				}
				r, err := Build(doc, "Thing")
				if err != nil {
					t.Fatal(err)
				}
				for _, f := range r.Fields {
					// The configuration follows Create, which requires an arm.
					if f.Name == "config" && f.Type.AllowNone {
						t.Fatal("config allows no arm, want the Create rule")
					}
				}
				return
			}
			if len(found) != 1 || found[0].Code != "FIELD_TYPE_INCONSISTENT" || !strings.Contains(found[0].Message, test.issue) {
				t.Fatalf("issues = %v, want one FIELD_TYPE_INCONSISTENT with %q", found, test.issue)
			}
		})
	}
}

// A request can require more items than the response declares: another write can leave fewer
// items than a request allows. The resource takes the minimum of the requests. A request that
// allows fewer items than the response, or a Create and an Update that disagree, is still refused.
func TestRequestCanRequireMoreItemsThanTheResponse(t *testing.T) {
	const create = "                destinations:\n                  type: array\n                  items: {type: string, pattern: '^https://[a-z.]+$'}\n                tags:\n"
	const response = "        destinations:\n          type: array\n          items: {type: string, pattern: '^https://[a-z.]+$'}\n"
	withMin := func(text string, min int) string {
		return strings.Replace(text, "type: array\n", fmt.Sprintf("type: array\n%sminItems: %d\n", strings.Repeat(" ", strings.Index(text, "type: array")-strings.LastIndex(text[:strings.Index(text, "type: array")], "\n")-1), min), 1)
	}
	tests := map[string]struct {
		createMin, updateMin, responseMin int // 0: none
		wantMin                           int64
		wantIssue                         bool
	}{
		"requests require one item":                 {createMin: 1, updateMin: 1, wantMin: 1},
		"response requires one item":                {responseMin: 1, wantIssue: true},
		"Create and Update disagree":                {createMin: 1, updateMin: 2, wantIssue: true},
		"requests require more than the response":   {createMin: 2, updateMin: 2, responseMin: 1, wantMin: 2},
		"Update raises a minimum that Create keeps": {createMin: 1, updateMin: 2, responseMin: 1, wantIssue: true},
		"only Update requires items":                {updateMin: 1, wantIssue: true},
	}
	for name, test := range tests {
		t.Run(name, func(t *testing.T) {
			spec := string(validSpec(t))
			if strings.Count(spec, create) != 2 || strings.Count(spec, response) != 1 {
				t.Fatal("fixture text not found")
			}
			first := strings.Index(spec, create)
			second := first + len(create) + strings.Index(spec[first+len(create):], create)
			parts := []string{spec[:first], create, spec[first+len(create) : second], create, spec[second+len(create):]}
			if test.createMin > 0 {
				parts[1] = withMin(create, test.createMin)
			}
			if test.updateMin > 0 {
				parts[3] = withMin(create, test.updateMin)
			}
			spec = strings.Join(parts, "")
			if test.responseMin > 0 {
				spec = strings.Replace(spec, response, withMin(response, test.responseMin), 1)
			}
			doc, err := Load([]byte(spec))
			if err != nil {
				t.Fatal(err)
			}
			var found []issue.Issue
			for _, item := range Validate(doc, "Thing", OperationIDs{}) {
				if item.Location == "components.schemas.Thing.destinations" {
					found = append(found, item)
				}
			}
			resource, buildErr := Build(doc, "Thing")
			if test.wantIssue {
				if len(found) != 1 || found[0].Code != "FIELD_TYPE_INCONSISTENT" || buildErr == nil {
					t.Fatalf("issues = %v, Build error = %v, want one FIELD_TYPE_INCONSISTENT and a Build error", found, buildErr)
				}
				return
			}
			if len(found) != 0 || buildErr != nil {
				t.Fatalf("issues = %v, Build error = %v, want none", found, buildErr)
			}
			index := slices.IndexFunc(resource.Fields, func(field *ResourceField) bool { return field.Name == "destinations" })
			if got := resource.Fields[index].Type.MinItems; got == nil || *got != test.wantMin {
				t.Fatalf("destinations minItems = %v, want %d", got, test.wantMin)
			}
		})
	}
}
