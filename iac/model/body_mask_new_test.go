package model

import (
	"slices"
	"strings"
	"testing"
)

// A new resource whose PATCH Update has the mask as a JSON body property needs no
// api.updateMaskInBody: the contract says it.
func TestNewResourceReadsBodyUpdateMask(t *testing.T) {
	spec := updateBodyMask(t, string(validSpec(t)), true)
	doc, err := Load([]byte(spec))
	if err != nil {
		t.Fatal(err)
	}
	r, err := Build(doc, "Thing")
	if err != nil {
		t.Fatal(err)
	}
	if !r.MaskInBody || r.UpdateMask != "updateMask" || r.UpdateMaskPattern == "" || !r.Policy.UpdateMaskInBody {
		t.Fatalf("body %t, mask %q, pattern %q, policy %t", r.MaskInBody, r.UpdateMask, r.UpdateMaskPattern, r.Policy.UpdateMaskInBody)
	}
	if r.Policy.Existing {
		t.Fatal("reading the body mask must not turn the policy into one of a released resource")
	}
	for _, f := range r.Fields {
		if isUpdateMaskName(f.Name) {
			t.Fatalf("the mask is a field of the resource: %+v", f)
		}
	}
	if report := Validate(doc, "Thing", OperationIDs{}); len(report) != 0 {
		t.Fatalf("a new resource with a body mask has issues: %v", report)
	}
	fields, err := RequestOnlyFields(doc, "Thing", OperationIDs{}, Policy{})
	if err != nil {
		t.Fatal(err)
	}
	if slices.Contains(fields, "updateMask") {
		t.Fatalf("request-only fields %v hold the body mask", fields)
	}
}

// A query parameter of the same name means the contract states the mask there: the body property
// is not read as the mask.
func TestNewResourceRejectsBodyAndQueryUpdateMask(t *testing.T) {
	spec := updateBodyMask(t, string(validSpec(t)), false)
	doc, err := Load([]byte(spec))
	if err != nil {
		t.Fatal(err)
	}
	_, err = Build(doc, "Thing")
	if err == nil || !strings.Contains(err.Error(), "must be a query parameter, not a body property") {
		t.Fatalf("err = %v, want the body property to be rejected next to a query mask", err)
	}
}
