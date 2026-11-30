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
	"errors"
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/coralogix/coralogix-management-sdk/iac/issue"
	"github.com/coralogix/coralogix-management-sdk/iac/model"
)

var goldens = []string{"testdata/ruleset.resource.json", "testdata/ruleset.object.json"}

// loadResource builds the model of the fixture. skip is the policy's skip list.
func loadResource(t *testing.T, skip ...string) *model.Resource {
	t.Helper()
	raw, err := os.ReadFile("testdata/ruleset.yaml")
	if err != nil {
		t.Fatal(err)
	}
	doc, err := model.Load(raw)
	if err != nil {
		t.Fatal(err)
	}
	policy := model.Policy{Skip: skip}
	if report := model.ValidateWithPolicy(doc, "RuleSet", model.OperationIDs{}, policy); len(report) != 0 {
		t.Fatalf("model: %v", report)
	}
	r, err := model.BuildWithPolicy(doc, "RuleSet", model.OperationIDs{}, policy)
	if err != nil {
		t.Fatal(err)
	}
	return r
}

func readGolden(t *testing.T, name string) *Manifest {
	t.Helper()
	raw, err := os.ReadFile(name)
	if err != nil {
		t.Fatal(err)
	}
	m, err := Read(raw)
	if err != nil {
		t.Fatalf("Read(%s): %v", name, err)
	}
	return m
}

// codes returns the codes of a report, sorted.
func codes(report issue.Report) []string {
	out := make([]string, 0, len(report))
	for _, i := range report {
		out = append(out, i.Code)
	}
	slices.Sort(out)
	return out
}

func wantCode(t *testing.T, report issue.Report, code string) {
	t.Helper()
	for _, i := range report {
		if i.Code == code {
			if i.Message == "" || i.Remediation == "" || i.Location == "" {
				t.Errorf("%s has an empty field: %+v", code, i)
			}
			return
		}
	}
	t.Fatalf("report has no %s; codes = %v\n%s", code, codes(report), report.Error())
}

// A file that Write made reads back, and writes back to the same bytes.
func TestGoldenFilesRoundTrip(t *testing.T) {
	for _, name := range goldens {
		want, err := os.ReadFile(name)
		if err != nil {
			t.Fatal(err)
		}
		got, err := Write(readGolden(t, name))
		if err != nil {
			t.Fatal(err)
		}
		if string(got) != string(want) {
			t.Errorf("%s: Write(Read(file)) differs:\n%s\nwant:\n%s", name, got, want)
		}
	}
}

// Write sorts the entries by path, so the order that a generator builds them in does not matter.
func TestWriteSortsEntries(t *testing.T) {
	m := readGolden(t, goldens[0])
	want, err := Write(m)
	if err != nil {
		t.Fatal(err)
	}
	slices.Reverse(m.Fields)
	got, err := Write(m)
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != string(want) {
		t.Errorf("reversed input gives other output:\n%s", got)
	}
}

func TestWriteRefusesAMalformedManifest(t *testing.T) {
	m := readGolden(t, goldens[0])
	m.Fields[0].Omit = ""
	if _, err := Write(m); err == nil {
		t.Fatal("Write accepted an entry with no form")
	}
}

func TestReadIsStrict(t *testing.T) {
	good, err := os.ReadFile(goldens[0])
	if err != nil {
		t.Fatal(err)
	}
	cases := []struct {
		name string
		edit func(string) string
		code string
	}{
		{"unknown top key", func(s string) string { return strings.Replace(s, `"component"`, `"extra": 1, "component"`, 1) }, CodeUnknownKey},
		{"unknown entry key", func(s string) string {
			return strings.Replace(s, `"omit":"identity"`, `"omit":"identity","skip":true`, 1)
		}, CodeUnknownKey},
		{"higher version", func(s string) string {
			return strings.Replace(s, `"formatVersion": 1`, `"formatVersion": 2, "newKey": true`, 1)
		}, CodeVersionUnsupported},
		{"missing version", func(s string) string { return strings.Replace(s, `"formatVersion": 1,`, ``, 1) }, CodeVersionUnsupported},
		{"trailing value", func(s string) string { return s + `{}` }, CodeInvalid},
		{"not json", func(string) string { return `formatVersion: 1` }, CodeInvalid},
		{"wrong type", func(s string) string { return strings.Replace(s, `"collection":"set"`, `"collection":["set"]`, 1) }, CodeInvalid},
	}
	for _, c := range cases {
		_, err := Read([]byte(c.edit(string(good))))
		var report issue.Report
		if !errors.As(err, &report) {
			t.Errorf("%s: err = %v, want an issue.Report", c.name, err)
			continue
		}
		wantCode(t, report, c.code)
	}
}

func TestValidateAcceptsTheGoldenFiles(t *testing.T) {
	r := loadResource(t)
	for _, name := range goldens {
		if report := Validate(readGolden(t, name), r); len(report) != 0 {
			t.Errorf("%s: %s", name, report.Error())
		}
	}
}

// A skip line removes a field from the model, but the API still sends it. The manifest must
// still have an entry for it.
func TestValidateKnowsSkippedFields(t *testing.T) {
	r := loadResource(t, "Rule.cxManaged")
	for _, name := range goldens {
		m := readGolden(t, name)
		if report := Validate(m, r); len(report) != 0 {
			t.Errorf("%s: %s", name, report.Error())
		}
		m.Fields = slices.DeleteFunc(m.Fields, func(f Field) bool { return f.Path == "rules[].cxManaged" })
		wantCode(t, Validate(m, r), CodeFieldMissing)
	}
}

// A top-level field that the policy skips has an entry too.
func TestValidateKnowsASkippedTopLevelField(t *testing.T) {
	r := loadResource(t, "RuleSet.id")
	m := readGolden(t, goldens[0])
	if report := Validate(m, r); len(report) != 0 {
		t.Fatal(report.Error())
	}
	m.Fields = slices.DeleteFunc(m.Fields, func(f Field) bool { return f.Path == "id" })
	wantCode(t, Validate(m, r), CodeFieldMissing)
}

// Every shape fact that the format has passes on a field of the right kind, and survives
// Write and Read.
func TestValidateAcceptsTheOtherFacts(t *testing.T) {
	m := readGolden(t, goldens[1])
	e := entry(m, "rules[].entityType")
	e.Equality = EqualityJSON
	e.Secret = &Secret{StandIn: StandInSecretRef, Target: "rules[].entityTypeSecretKeyRef"}
	at := entry(m, "rules[].allocationType")
	at.EnumRefused = map[string]string{"ALLOCATION_TYPE_LOCKED_UNITS": "The target has no spelling for it."}
	delete(at.Enum, "ALLOCATION_TYPE_LOCKED_UNITS")
	at.Enum["ALLOCATION_TYPE_UNSPECIFIED"] = nil
	entry(m, "rules[].enabled").Default = []byte(`false`)
	entry(m, "rules[].enabled").Absent = ""
	if report := Validate(m, loadResource(t)); len(report) != 0 {
		t.Fatal(report.Error())
	}
	data, err := Write(m)
	if err != nil {
		t.Fatal(err)
	}
	back, err := Read(data)
	if err != nil {
		t.Fatal(err)
	}
	if again, _ := Write(back); string(again) != string(data) {
		t.Errorf("Write(Read(Write(m))) differs:\n%s\n%s", again, data)
	}
}
