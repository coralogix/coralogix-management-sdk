package model

import (
	"slices"
	"strings"
	"testing"
)

// A new resource has no overrides file, so the contract itself states a body mask: a PATCH Update
// with no mask query parameter and an optional updateMask property in the request body.
func TestNewResourceAcceptsBodyUpdateMask(t *testing.T) {
	doc, err := Load([]byte(updateBodyMask(t, string(validSpec(t)), true)))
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
	if !resource.MaskInBody || resource.UpdateMask != "updateMask" || resource.UpdateMaskPattern == "" || resource.Replace {
		t.Fatalf("body %t, mask %q, pattern %q, replace %t", resource.MaskInBody, resource.UpdateMask, resource.UpdateMaskPattern, resource.Replace)
	}
	if !resource.Policy.UpdateMaskInBody {
		t.Fatal("the resource policy does not record the inferred body mask")
	}
	for _, field := range resource.Fields {
		if field.Name == "updateMask" {
			t.Fatalf("the mask is a resource field: %+v", field)
		}
	}
	fields, err := RequestOnlyFields(doc, "Thing", OperationIDs{}, Policy{})
	if err != nil {
		t.Fatal(err)
	}
	if slices.Contains(fields, "updateMask") {
		t.Fatalf("RequestOnlyFields = %v, want no updateMask with the mask in the body", fields)
	}
}

// A mask that is also a query parameter is the query mask's contract: nothing is inferred and the
// body property is still an error.
func TestQueryUpdateMaskStillWinsOverABodyProperty(t *testing.T) {
	doc, err := Load([]byte(updateBodyMask(t, string(validSpec(t)), false)))
	if err != nil {
		t.Fatal(err)
	}
	_, err = Build(doc, "Thing")
	if err == nil || !strings.Contains(err.Error(), "must be a query parameter") {
		t.Fatalf("err = %v, want the body property rejected next to the query mask", err)
	}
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
