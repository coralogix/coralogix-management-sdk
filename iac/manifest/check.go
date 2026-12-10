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
	"fmt"
	"math/big"
	"regexp"
	"slices"
	"strings"

	"github.com/coralogix/coralogix-management-sdk/iac/issue"
)

// Codes of the problems that Read, Check, and Validate report.
const (
	CodeInvalid              = "MANIFEST_INVALID"
	CodeUnknownKey           = "MANIFEST_UNKNOWN_KEY"
	CodeVersionUnsupported   = "MANIFEST_VERSION_UNSUPPORTED"
	CodeComponentMissing     = "MANIFEST_COMPONENT_MISSING"
	CodeTargetInvalid        = "MANIFEST_TARGET_INVALID"
	CodePathInvalid          = "MANIFEST_PATH_INVALID"
	CodePathDuplicate        = "MANIFEST_PATH_DUPLICATE"
	CodeTargetPathInvalid    = "MANIFEST_TARGET_PATH_INVALID"
	CodeTargetPathDuplicate  = "MANIFEST_TARGET_PATH_DUPLICATE"
	CodeEntryForm            = "MANIFEST_ENTRY_FORM"
	CodeOmitUnknown          = "MANIFEST_OMIT_UNKNOWN"
	CodeFilterInvalid        = "MANIFEST_FILTER_INVALID"
	CodeRefuseInvalid        = "MANIFEST_REFUSE_INVALID"
	CodeFactOnUnshown        = "MANIFEST_FACT_ON_UNSHOWN"
	CodeFactInvalid          = "MANIFEST_FACT_INVALID"
	CodeDefaultAndAbsent     = "MANIFEST_DEFAULT_AND_ABSENT"
	CodeSecretInvalid        = "MANIFEST_SECRET_INVALID"
	CodeComponentMismatch    = "MANIFEST_COMPONENT_MISMATCH"
	CodeFieldMissing         = "MANIFEST_FIELD_MISSING"
	CodePathUnknown          = "MANIFEST_PATH_UNKNOWN"
	CodeEntryCovered         = "MANIFEST_ENTRY_COVERED"
	CodeFactKind             = "MANIFEST_FACT_KIND"
	CodeFactMissing          = "MANIFEST_FACT_MISSING"
	CodeEnumIncomplete       = "MANIFEST_ENUM_INCOMPLETE"
	CodeEnumValueUnknown     = "MANIFEST_ENUM_VALUE_UNKNOWN"
	CodeEnumValueAmbiguous   = "MANIFEST_ENUM_VALUE_AMBIGUOUS"
	CodeFilterFieldInvalid   = "MANIFEST_FILTER_FIELD_INVALID"
	CodeAbsentZeroOnArm      = "MANIFEST_ABSENT_ZERO_ON_ARM"
	CodeDefaultKindIncorrect = "MANIFEST_DEFAULT_KIND"
	CodeDefaultUnsupported   = "MANIFEST_DEFAULT_UNSUPPORTED"
	CodeDefaultOnArm         = "MANIFEST_DEFAULT_ON_ARM"
	CodeDefaultEnumUnknown   = "MANIFEST_DEFAULT_ENUM_UNKNOWN"
	CodeEnumZeroUnmapped     = "MANIFEST_ENUM_ZERO_UNMAPPED"
	CodeTargetPathConflict   = "MANIFEST_TARGET_PATH_CONFLICT"
	CodeVersionTooLow        = "MANIFEST_VERSION_TOO_LOW"
	CodeAPIInvalid           = "MANIFEST_API_INVALID"
	CodeAPIMismatch          = "MANIFEST_API_MISMATCH"
	CodeInlineInvalid        = "MANIFEST_INLINE_INVALID"
	CodeKeyedByInvalid       = "MANIFEST_KEYED_BY_INVALID"
	CodeAbsentWhenInvalid    = "MANIFEST_ABSENT_WHEN_SET_INVALID"
	CodeRequestShapeInvalid  = "MANIFEST_REQUEST_SHAPE_INVALID"
)

var refuseCode = regexp.MustCompile(`^[A-Z][A-Z0-9_]*$`)

func problem(code, location, message, remediation string) issue.Issue {
	return issue.Issue{Code: code, Location: location, Message: message, Remediation: remediation}
}

// Check reports the problems that the manifest has without the model of the resource: the
// version, the target, the form of each entry, and the closed sets of values. Read calls it.
//
// Check does not compare the version with the facts that the manifest uses: a generator builds the
// manifest with FormatVersion, validates it, and Write stamps the version that it needs. Read
// compares them (MANIFEST_VERSION_TOO_LOW), because a file must say the version that it needs.
func Check(m *Manifest) issue.Report {
	var report issue.Report
	if m.FormatVersion < FormatVersion || m.FormatVersion > MaxFormatVersion {
		report = append(report, problem(CodeVersionUnsupported, "formatVersion", unsupportedVersion(m.FormatVersion),
			"Write the manifest with the format version that the reader supports, or update the reader."))
	}
	if m.Component == "" {
		report = append(report, problem(CodeComponentMissing, "component",
			"The manifest does not name the component of the resource.",
			"Set component to the name of the OpenAPI component of the resource."))
	}
	report = append(report, checkTarget(m.Target)...)
	seen := map[string]bool{}
	targets := map[string]string{}
	for _, f := range m.Fields {
		report = append(report, checkEntry(f, seen, targets)...)
	}
	report = append(report, checkKeys(m)...)
	report = append(report, checkAbsentWhenSet(m)...)
	report = append(report, checkRequestShapes(m.RequestShapes)...)
	return append(report, checkAPI(m.API)...)
}

// unsupportedVersion is the message of a format version that the reader does not have.
func unsupportedVersion(version int) string {
	return fmt.Sprintf("The format version is %d. This reader supports %d to %d.", version, FormatVersion, MaxFormatVersion)
}

// checkAbsentWhenSet checks that each path of an absentWhenSet is another field with a shown entry.
// Validate checks that it is a sibling in the model.
func checkAbsentWhenSet(m *Manifest) issue.Report {
	var report issue.Report
	entries := make(map[string]Field, len(m.Fields))
	for _, f := range m.Fields {
		entries[f.Path] = f
	}
	for _, f := range m.Fields {
		if len(f.AbsentWhenSet) == 0 {
			continue
		}
		bad := func(msg string) {
			report = append(report, problem(CodeAbsentWhenInvalid, f.Path, msg,
				"List the paths of other fields of the same object that the manifest shows, each once."))
		}
		for i, p := range f.AbsentWhenSet {
			other, ok := entries[p]
			switch {
			case p == f.Path:
				bad("absentWhenSet names the field itself.")
			case slices.Contains(f.AbsentWhenSet[:i], p):
				bad(fmt.Sprintf("absentWhenSet names %q twice.", p))
			case !ok || !other.shown():
				bad(fmt.Sprintf("absentWhenSet names %q, which has no shown entry.", p))
			}
		}
	}
	return report
}

// checkKeys checks that a key entry (omit "key") is the key property of the keyedBy of the entry
// that holds the list, and that a keyedBy has its key entry.
func checkKeys(m *Manifest) issue.Report {
	var report issue.Report
	entries := make(map[string]Field, len(m.Fields))
	for _, f := range m.Fields {
		entries[f.Path] = f
	}
	for _, f := range m.Fields {
		if f.KeyedBy != "" {
			if key, ok := entries[f.Path+string(ElemItem)+"."+f.KeyedBy]; !ok || key.Omit != OmitKey {
				report = append(report, problem(CodeKeyedByInvalid, f.Path,
					fmt.Sprintf("keyedBy names %q, and the entry %q does not have omit %q.", f.KeyedBy, f.Path+"[]."+f.KeyedBy, OmitKey),
					fmt.Sprintf("Add the entry with omit %q for the key property.", OmitKey)))
			}
		}
		if f.Omit != OmitKey {
			continue
		}
		segments, err := ParsePath(f.Path)
		if err != nil || len(segments) < 2 || segments[len(segments)-2].Elem != ElemItem {
			report = append(report, problem(CodeKeyedByInvalid, f.Path,
				fmt.Sprintf("omit %q is for the key property of a list item.", OmitKey), "Use it on the property that keyedBy names."))
			continue
		}
		parent := FormatPath(segments[:len(segments)-1])
		parent = strings.TrimSuffix(parent, string(ElemItem))
		if p, ok := entries[parent]; !ok || p.KeyedBy != segments[len(segments)-1].Name {
			report = append(report, problem(CodeKeyedByInvalid, f.Path,
				fmt.Sprintf("The entry %q does not have keyedBy %q.", parent, segments[len(segments)-1].Name),
				"Set keyedBy on the list, or drop omit key."))
		}
	}
	return report
}

func checkTarget(t Target) issue.Report {
	var report issue.Report
	bad := func(msg, fix string) {
		report = append(report, problem(CodeTargetInvalid, "target", msg, fix))
	}
	switch t.Type {
	case TargetResource:
		if t.Name == "" {
			bad("A resource target has no name.", `Set target.name to the type name of the resource.`)
		}
		if t.APIVersion != "" || t.Kind != "" {
			bad("A resource target has apiVersion or kind.", `Use name for a resource, or set type to "object".`)
		}
	case TargetObject:
		if t.APIVersion == "" || t.Kind == "" {
			bad("An object target needs apiVersion and kind.", "Set target.apiVersion and target.kind.")
		}
		if t.Name != "" {
			bad("An object target has a name.", `Use apiVersion and kind for an object, or set type to "resource".`)
		}
	default:
		bad(fmt.Sprintf("The target type %q is unknown.", t.Type),
			fmt.Sprintf("Use %q or %q.", TargetResource, TargetObject))
	}
	return report
}

func checkEntry(f Field, seen map[string]bool, targets map[string]string) issue.Report {
	var report issue.Report
	location := f.Path
	if location == "" {
		location = "fields"
	}
	add := func(code, msg, fix string) { report = append(report, problem(code, location, msg, fix)) }

	if _, err := ParsePath(f.Path); err != nil {
		add(CodePathInvalid, err.Error(), "Write the path of the field in the API: names joined by dots, with [] for a list item and {} for a map value.")
	} else if seen[f.Path] {
		add(CodePathDuplicate, "The manifest has two entries for this path.", "Keep one entry for each field.")
	}
	seen[f.Path] = true

	forms := 0
	for _, set := range []bool{f.Target != "", f.Omit != "", f.Refuse != nil, f.Inline} {
		if set {
			forms++
		}
	}
	if forms != 1 {
		add(CodeEntryForm, fmt.Sprintf("The entry has %d of target, omit, refuse, and inline.", forms),
			"Set exactly one: target for a shown field, omit for an omitted one, refuse for a refused one, inline for an object that the target does not show.")
	}

	if f.Omit != "" && !slices.Contains([]string{OmitComputed, OmitIdentity, OmitSkipped, OmitFixed, OmitFilter, OmitKey}, f.Omit) {
		add(CodeOmitUnknown, fmt.Sprintf("The omit reason %q is unknown.", f.Omit),
			"Use computed, identity, skipped, fixed, filter, or key.")
	}
	report = append(report, checkFilter(f)...)
	report = append(report, checkRefusal(f)...)
	if !f.shown() {
		if f.hasFacts() {
			add(CodeFactOnUnshown, "A shape fact is set on a field that is not shown.", "Remove the shape facts, or show the field with target.")
		}
		return report
	}
	if p, err := ParsePath(f.Target); err != nil {
		add(CodeTargetPathInvalid, err.Error(), "Write the target path with the same syntax as the field path.")
	} else if other, dup := targets[FormatPath(p)]; dup {
		add(CodeTargetPathDuplicate, fmt.Sprintf("The target path %q is also the target of %q.", f.Target, other), "Show each target path from one field.")
	} else {
		targets[FormatPath(p)] = f.Path
	}
	return append(report, checkFacts(f, targets)...)
}

func checkFilter(f Field) issue.Report {
	var report issue.Report
	add := func(msg, fix string) { report = append(report, problem(CodeFilterInvalid, f.Path, msg, fix)) }
	if f.Omit != OmitFilter {
		if f.DropItemWhen != nil {
			add("dropItemWhen is set on an entry that is not a filter.", `Remove it, or set omit to "filter".`)
		}
		return report
	}
	if !inItem(f.Path) {
		add("A filter drops the item that holds the field, but the path has no list item or map value.", "Filter on a field inside an item, such as rules[].cxManaged.")
	}
	if f.DropItemWhen == nil {
		add("A filter needs dropItemWhen.", `Set dropItemWhen to the API value that drops the item, for example true.`)
		return report
	}
	if _, ok := decodeScalar(f.DropItemWhen); !ok {
		add("dropItemWhen is not a bool, a string, or a number.", "Compare the field with a scalar value.")
	}
	return report
}

func checkRefusal(f Field) issue.Report {
	r := f.Refuse
	if r == nil {
		return nil
	}
	var report issue.Report
	add := func(msg, fix string) { report = append(report, problem(CodeRefuseInvalid, f.Path, msg, fix)) }
	if !refuseCode.MatchString(r.Code) {
		add("The refusal code is not upper case words joined by _.", "Use a code such as UNSUPPORTED_ARM.")
	}
	if r.When != "" && r.When != WhenSet && r.When != WhenUnset {
		add(fmt.Sprintf("The refusal condition %q is unknown.", r.When), `Use "set" or "unset", or leave it out.`)
	}
	if r.Message == "" || r.Remedy == "" {
		add("A refusal needs a message and a remedy.", "Say what the target cannot show, and what the user can do.")
	}
	return report
}

func checkFacts(f Field, targets map[string]string) issue.Report {
	var report issue.Report
	add := func(code, msg, fix string) { report = append(report, problem(code, f.Path, msg, fix)) }
	oneOf := func(code, name, value string, allowed ...string) {
		if value != "" && !slices.Contains(allowed, value) {
			add(code, fmt.Sprintf("%s %q is unknown.", name, value), fmt.Sprintf("Use one of %v.", allowed))
		}
	}
	oneOf(CodeFactInvalid, "collection", f.Collection, CollectionList, CollectionSet)
	oneOf(CodeFactInvalid, "absent", f.Absent, AbsentOmit, AbsentZero)
	oneOf(CodeFactInvalid, "number", f.Number, NumberFloat32, NumberFloat64, NumberInt)
	oneOf(CodeFactInvalid, "equality", f.Equality, EqualityJSON, EqualityYAML)
	if f.Quoted && f.Number == "" {
		add(CodeFactInvalid, "quoted is set without number.", "Set number, or remove quoted.")
	}
	if f.JoinedBy != "" && f.Collection == "" {
		add(CodeFactMissing, "joinedBy is set without collection.", `Set collection to "list" or "set": the target shows the pieces of the string as one.`)
	}
	if f.KeyedBy != "" {
		if _, err := ParsePath(f.KeyedBy); err != nil || strings.Contains(f.KeyedBy, ".") {
			add(CodeKeyedByInvalid, fmt.Sprintf("keyedBy %q is not the name of a property.", f.KeyedBy), "Name the string property of the item that is the key.")
		}
		if f.Collection != "" {
			add(CodeKeyedByInvalid, "keyedBy and collection are both set: the target shows a map.", "Remove collection.")
		}
	}
	if f.Default != nil && f.Absent != "" {
		add(CodeDefaultAndAbsent, "The entry has a default and absent.", "A default already says what to write for a missing value. Remove absent.")
	}
	for value, reason := range f.EnumRefused {
		if reason == "" {
			add(CodeFactInvalid, fmt.Sprintf("The refused enum value %q has no reason.", value), "Say why the target cannot show it.")
		}
		if _, both := f.Enum[value]; both {
			add(CodeFactInvalid, fmt.Sprintf("The enum value %q is both mapped and refused.", value), "Keep it in enum or in enumRefused.")
		}
	}
	for value, spelling := range f.Enum {
		if spelling != nil && *spelling == "" {
			add(CodeFactInvalid, fmt.Sprintf("The enum value %q has an empty spelling.", value), "Write the spelling, or null when the target shows the value as absent.")
		}
	}
	if s := f.Secret; s != nil {
		report = append(report, checkSecret(f, s, targets)...)
		if f.Default != nil && strings.TrimSpace(string(f.Default)) != "null" {
			add(CodeSecretInvalid, "A secret has a default: the renderer would write the credential in clear text.", "Remove default. The stand-in says what is written.")
		}
		if f.Absent == AbsentZero {
			add(CodeSecretInvalid, "A secret has absent: zero: the renderer would write an empty credential.", "Remove absent.")
		}
	}
	return report
}

func checkSecret(f Field, s *Secret, targets map[string]string) issue.Report {
	var report issue.Report
	add := func(msg, fix string) { report = append(report, problem(CodeSecretInvalid, f.Path, msg, fix)) }
	switch s.StandIn {
	case StandInSecretRef:
		p, err := ParsePath(s.Target)
		switch {
		case err != nil:
			add("A secretRef stand-in needs the path of the reference field: "+err.Error(), "Set secret.target to the target path of the reference field.")
		case targets[FormatPath(p)] != "":
			add(fmt.Sprintf("The reference field %q is also the target of %q.", s.Target, targets[FormatPath(p)]), "Give the reference its own target path.")
		default:
			targets[FormatPath(p)] = f.Path
		}
	case StandInVariable, StandInPlaceholder:
		if s.Target != "" {
			add("Only a secretRef stand-in has a target.", "Remove secret.target.")
		}
	default:
		add(fmt.Sprintf("The stand-in %q is unknown.", s.StandIn), "Use variable, secretRef, or placeholder.")
	}
	return report
}

// decodeScalar reads a JSON scalar: a bool, a string, or a number. A number is a json.Number, so
// a whole number keeps all its digits.
func decodeScalar(raw json.RawMessage) (any, bool) {
	var v any
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.UseNumber()
	if dec.Decode(&v) != nil {
		return nil, false
	}
	switch v.(type) {
	case bool, string, json.Number:
		return v, true
	}
	return nil, false
}

// decimal parses the text of a number: digits, an optional sign, a fraction, and an exponent. It
// is exact, so a 64-bit integer keeps all its digits.
func decimal(text string) (*big.Rat, bool) {
	if strings.TrimSpace(text) != text || strings.ContainsAny(text, "/xX_pP") {
		return nil, false
	}
	return new(big.Rat).SetString(text)
}

// wholeNumber reports whether the text of a number has no fraction.
func wholeNumber(text string) bool {
	r, ok := decimal(text)
	return ok && r.IsInt()
}
