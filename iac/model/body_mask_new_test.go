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

// A resource whose mask is a query parameter is no body mask: nothing is inferred.
func TestQueryMaskResourceIsNotABodyMask(t *testing.T) {
	plain, err := Load(validSpec(t))
	if err != nil {
		t.Fatal(err)
	}
	resource, err := Build(plain, "Thing")
	if err != nil {
		t.Fatal(err)
	}
	if resource.MaskInBody || resource.UpdateMask != "updateMask" || resource.Policy.UpdateMaskInBody {
		t.Fatalf("query mask resource: body %t, mask %q, policy %t", resource.MaskInBody, resource.UpdateMask, resource.Policy.UpdateMaskInBody)
	}
}

// Without an updateMask body property there is nothing to infer, so an Update with no mask at all
// stays ineligible. A PUT has no update mask, so a body property on it stays an error.
func TestBodyUpdateMaskIsNotInferredWithoutAProperty(t *testing.T) {
	noMask := removeMaskQuery(t, string(validSpec(t)))
	doc, err := Load([]byte(noMask))
	if err != nil {
		t.Fatal(err)
	}
	if codes := reportCodes(Validate(doc, "Thing", OperationIDs{})); !slices.Contains(codes, "CLEAR_BEHAVIOR_UNKNOWN") {
		t.Fatalf("codes %v do not contain CLEAR_BEHAVIOR_UNKNOWN", codes)
	}
	if _, err := Build(doc, "Thing"); err == nil || !strings.Contains(err.Error(), "no updateMask") {
		t.Fatalf("err = %v, want a missing update mask", err)
	}

	put := strings.Replace(updateBodyMask(t, string(validSpec(t)), true), "    patch:\n", "    put:\n", 1)
	put = strings.Replace(put, "ThingsService_UpdateThing", "ThingsService_ReplaceThing", 1)
	doc, err = Load([]byte(put))
	if err != nil {
		t.Fatal(err)
	}
	resource, err := Build(doc, "Thing")
	if err == nil {
		t.Fatalf("a PUT with an updateMask body property built: mask in body %t", resource.MaskInBody)
	}
	if strings.Contains(err.Error(), "UpdateMaskInBody") || !strings.Contains(err.Error(), "full replace") {
		t.Fatalf("err = %v, want the PUT to keep its full-replace error", err)
	}
}

// A released resource states a body mask with api.updateMaskInBody, so the contract alone does not
// change it.
func TestReleasedResourceKeepsItsBodyMaskOverride(t *testing.T) {
	doc, err := Load([]byte(updateBodyMask(t, string(validSpec(t)), true)))
	if err != nil {
		t.Fatal(err)
	}
	_, err = BuildWithPolicy(doc, "Thing", OperationIDs{}, Policy{Existing: true})
	if err == nil || !strings.Contains(err.Error(), "must be a query parameter") {
		t.Fatalf("err = %v, want a released resource without the override to keep the query-mask rule", err)
	}
	resource, err := BuildWithPolicy(doc, "Thing", OperationIDs{}, Policy{Existing: true, UpdateMaskInBody: true})
	if err != nil {
		t.Fatal(err)
	}
	if !resource.MaskInBody || resource.UpdateMask != "updateMask" {
		t.Fatalf("body %t, mask %q", resource.MaskInBody, resource.UpdateMask)
	}
}
