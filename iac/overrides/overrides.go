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

// Package overrides has the keys of a behavior-overrides file that describe the API of a
// resource that users already have: where its API differs from the contract of a new
// resource. Every tool reads them the same way. A tool owns the file: it adds its own keys
// next to these, decodes the whole file, and adds the exceptions that its own keys cover to
// the Policy.
package overrides

import (
	"errors"
	"fmt"
	"maps"
	"slices"
	"sort"
	"strings"

	"github.com/pb33f/libopenapi/datamodel/high/base"

	"github.com/coralogix/coralogix-management-sdk/iac/model"
)

// API is the HTTP contract of a released resource.
type API struct {
	// GetByIDs names the Get query parameter that accepts a list of string ids.
	GetByIDs string `yaml:"getByIDs"`
	// ReleasedLimits: true is the kind-level form of the releasedLimits field line. Every top-level
	// field of the resource whose Create, Update, and response schemas carry different limits keeps
	// its released behavior, as if its line said releasedLimits. Use it when the request and the
	// response are different messages, so a new field with different limits needs no new line. A
	// field whose schemas agree is untouched, and a field line still reports itself unused when
	// the limits agree. Released resources only.
	ReleasedLimits bool `yaml:"releasedLimits"`
	// GetFromList says that no operation reads one resource by its id: Get is the List, and a tool
	// selects the item whose idProperty is the id.
	GetFromList *GetFromList `yaml:"getFromList"`
	// RequestWrapper is the property of the Create and Update bodies that holds the resource.
	RequestWrapper string `yaml:"requestWrapper"`
	// UpdateIDInBody: Update has no id in its path. The id is a field of the resource.
	UpdateIDInBody bool `yaml:"updateIDInBody"`
	// UpdateIDOutsideWrapper: with requestWrapper and updateIDInBody, the Update body carries the
	// id property beside the wrapper property, not inside it.
	UpdateIDOutsideWrapper bool `yaml:"updateIDOutsideWrapper"`
	// ClientSetID: the client can send the id on Create.
	ClientSetID bool `yaml:"clientSetID"`
	// ServerSetID: the server sets the id and returns it in every response, but the Get
	// response cannot require it, because the request shares the resource schema.
	ServerSetID bool `yaml:"serverSetID"`
	// IDProperty is the property of the resource that holds the id when it does not have the name
	// of the path parameter, for example uniqueIdentifier for /rules/{rule_id}. "" means the
	// property named like the path parameter.
	IDProperty string `yaml:"idProperty"`
	// CreateResponseOnlyIDProperty is the property of the Create response that holds only the id of
	// the new resource, when the response does not return the resource. A tool then reads the
	// resource with Get.
	CreateResponseOnlyIDProperty string `yaml:"createResponseOnlyIDProperty"`
	// CustomMethods: Get, Update, and Delete are not the Create path with an id.
	// Get and Delete each have the same {id} path parameter on their own paths.
	// Update has no path parameter, and the id stays in the body. New resources
	// keep the stricter path rules.
	CustomMethods bool `yaml:"customMethods"`
	// Methods names the HTTP method of a lifecycle step that a released API did not give the
	// standard one: Create is a PUT, and Update is a POST. The model expects a POST Create and a
	// PATCH or PUT Update.
	Methods *Methods `yaml:"methods"`
	// Operations names the lifecycle operationIds when they do not end in
	// _Create, _Get, _Update, or _Delete plus the resource name. A generator then
	// needs no operation flags. It can also name the List.
	Operations *Operations `yaml:"operations"`
	// Delete names the operation that removes the resource when the API has no DELETE.
	Delete *Delete `yaml:"delete"`
	// Overwrite says that the resource is the whole list that one write replaces: operations
	// names that write as create, update, and delete, and Delete sends every list empty.
	Overwrite *Overwrite `yaml:"overwrite"`
	// UpdateMaskInBody: PATCH updateMask is an optional JSON body property.
	// The generated update sets it to the same changed-field mask a query
	// parameter would send.
	UpdateMaskInBody bool `yaml:"updateMaskInBody"`
	// BatchWrite says that the Create and Update bodies are arrays of one request component. A tool
	// sends one item.
	BatchWrite *BatchWrite `yaml:"batchWrite"`
	// CreateValues are the properties beside requestWrapper that Create always sends, with their
	// values, for example {onboardingMode: ONBOARDING_MODE_NO_INVITE}. They are not resource fields.
	CreateValues map[string]string `yaml:"createValues"`
}

// GetFromList describes a Get that reads the List.
type GetFromList struct {
	// Filters maps a query parameter of the List to the resource field that it narrows the List by,
	// for example {username: username}. A filter can match more items; the id selects the item.
	Filters map[string]string `yaml:"filters"`
	// Query are the query parameters that Get always sends to the List, with their values, for a List
	// that also has the resources that a remove deactivated, for example {status: USER_STATUS_ACTIVE}.
	Query map[string]string `yaml:"query"`
}

// BatchWrite describes writes that take an array of request items.
type BatchWrite struct {
	// CreateResult describes a Create that answers with one result per request item, in request
	// order, instead of the resource. A status per item says whether it was created.
	CreateResult *CreateResult `yaml:"createResult"`
}

// CreateResult names the properties of one result of a batch Create.
type CreateResult struct {
	// Resource is the property that holds the created resource.
	Resource string `yaml:"resource"`
	// Status is the enum property with the status of the item, and Created are its values that mean
	// that the item was created.
	Status  string   `yaml:"status"`
	Created []string `yaml:"created"`
	// Message is the string property that says why an item was not created, "" for none.
	Message string `yaml:"message"`
	// MatchUsername is the string property of the result that echoes the username of the request
	// item, "" for none: the create joins the results to the request on it.
	MatchUsername string `yaml:"matchUsername"`
}

// Methods are the HTTP methods of the Create and Update operations when the API uses PUT for
// Create or POST for Update. An Update by POST has no update mask. It is not a replace: a tool
// decides which fields to send.
type Methods struct {
	// Create is PUT, for a Create that is a PUT of the collection path.
	Create string `yaml:"create"`
	// Update is POST, for an Update that is a POST of the resource path.
	Update string `yaml:"update"`
}

// Operations names the four lifecycle operationIds, and the List. The four lifecycle ids are
// set together, or not at all.
type Operations struct {
	Create string `yaml:"create"`
	Get    string `yaml:"get"`
	Update string `yaml:"update"`
	Delete string `yaml:"delete"`
	// List is the operationId of the GET that lists the resources, when it is not the GET on
	// the Create path. A List that it names must be one that the model can describe.
	List string `yaml:"list"`
}

// Delete is how a released resource is removed when the API has no DELETE, for example a
// POST /things/{id}/archive, or a PATCH that sets the status of a batch of ids.
type Delete struct {
	// Operation is the operationId of a POST whose path is the Get path plus one segment. It
	// takes the id path parameter of Get and no request body. Its response is ignored. With ids,
	// it is the operation that takes the body, and api.operations.delete can name it instead.
	Operation string `yaml:"operation"`
	// IDs is the string-array property of the request body that carries the id, for a remove with
	// no path parameter, for example userIds. The array accepts one id. Only with api.getFromList.
	IDs string `yaml:"ids"`
	// Values are the other properties of that body that a remove always sends, with their values,
	// for example {status: USER_STATUS_INACTIVE}.
	Values map[string]string `yaml:"values"`
}

// Overwrite describes a collection resource: the list that one write operation replaces.
type Overwrite struct {
	// GetQuery are the query parameters that Get always sends, with their values, for a Get that
	// lists the items of more than one resource, for example {source_type: SOURCE_TYPE_LOGS}.
	GetQuery map[string]string `yaml:"getQuery"`
	// WriteReturnsResource says that the write returns the resource: its response has every field
	// of the Get response, with the same shape. Create and Update then take the state from the
	// write response, with no Get.
	WriteReturnsResource bool `yaml:"writeReturnsResource"`
	// DeleteMakesNoCall says that a tool makes no API call on Delete: the API cannot remove the
	// items, so they keep their last values. The write then sends each field of its body as the
	// resource holds it, and Delete sends none, so a field of the write need not be a list or a map.
	DeleteMakesNoCall bool `yaml:"deleteMakesNoCall"`
}

// Field is the part of a field line that describes the API. A tool embeds it in its own
// field line with the yaml inline flag, so both parts are one line of the file.
type Field struct {
	// Skip: the resource does not manage the field. It is not sent and not stored.
	Skip bool `yaml:"skip"`
	// ReadOnly: true says that the server sets the field, although the contract does not mark
	// it readOnly yet. The field is read and stored, and never sent. Delete this key when the
	// contract marks the field readOnly.
	ReadOnly bool `yaml:"readOnly"`
	// Optional: true makes the field optional, although a request of the contract requires it.
	// The released resource lets the user leave it out, and the API accepts that, but the
	// contract cannot say so: the request shares the component with a response that always has
	// the field.
	Optional bool `yaml:"optional"`
	// ReleasedLimits: true says that the Create, Update, and response schemas of the field carry
	// different limits, and that the released resource holds them all. The released resource
	// sends what the configuration holds and stores what the response echoes: it enforces no
	// limit itself. A released API whose owner removed the request limits the backend never
	// enforced (the response caps the list at two) needs the line; without it, the model
	// refuses the field (FIELD_TYPE_INCONSISTENT).
	ReleasedLimits bool `yaml:"releasedLimits"`
	// CreateAs folds top-level Create fields into this object field: Create sends each
	// property of the object as the top-level Create field it names, for example
	// {limit: permutationsLimit}. Update and Get have the object itself.
	CreateAs map[string]string `yaml:"createAs"`
	// RequestAs is the path of the property that holds the field in the Create and Update bodies,
	// after the request wrapper, when the request names it differently from the Get response:
	// dot-separated through object properties, for example integrationKey or
	// integrationParameters.parameters. A request property that the field covers is not a
	// separate field. Only a field of the resource component can have it.
	RequestAs string `yaml:"requestAs"`
	// UpdateAs is the path of the property that holds the field in the Update body only, for an
	// API that names a value in Update differently from Create and Get ("name" in Create and Get,
	// "newName" in Update). The Create body keeps the path of requestAs, or the field name.
	UpdateAs string `yaml:"updateAs"`
	// UpdateDefault is the value that a new resource has in a field that only Update can set: Create
	// cannot send the field, so the API stores this value. The contract does not declare it as a
	// default of the Update field, because there an omitted value keeps the stored value instead of
	// setting this one. The field is then managed: the generated Create follows with an Update when
	// the configuration sets another value. Only a field of the resource component that Update and
	// Get have and Create does not.
	UpdateDefault string `yaml:"updateDefault"`
	// ItemName shows a list or set of objects as the strings of one property of the items, for a
	// resource whose API reads each item as an object and takes the property as the item in the
	// requests (a preset with a name and its permissions in Get, and the preset name in Create).
	ItemName string `yaml:"itemName"`
	// Negate: the request sends the opposite of this boolean field, under the name that requestAs
	// gives, for example enabled sent as disabled.
	Negate bool `yaml:"negate"`
	// CreateNegate: the Create body sends the opposite of this boolean field, under the name that
	// requestAs gives, and the Update body sends the field as it is, under the name that updateAs
	// gives (enabled in Get and Update, disabled in Create). Only a field of the resource
	// component of a resource that users already have, and it needs requestAs. negate says the same
	// for both bodies.
	CreateNegate bool `yaml:"createNegate"`
	// Collection: set says that the order of a list of the contract has no meaning. The API
	// keeps the order.
	Collection string `yaml:"collection"`
	// KeyedBy says that a list of objects is a map keyed by a string property of the object.
	// With Value, the map value is that one property, and the object must have only the two.
	KeyedBy *KeyedBy `yaml:"keyedBy"`
	// Unwrap: true shows the value inside the wrapper of the field, or of its items, in this
	// place. false keeps the object of a component that the unwrap list names.
	Unwrap *bool `yaml:"unwrap"`
}

// KeyedBy names the key property, and the value property, of a list of objects that is a map.
type KeyedBy struct {
	Key   string `yaml:"key"`
	Value string `yaml:"value"`
	// Object shows the list as an object with one attribute per accepted value of the key, an
	// enum with an enums line. The attribute has the name that the tool gives the enum value.
	Object bool `yaml:"object"`
	// Arms gives an enum value of the key the oneOf arm of the item that it holds. The other
	// arms are not in its attribute, and the arm is required in it.
	Arms map[string]string `yaml:"arms"`
	// KeyAs is a string property of the item that expand sets to the attribute name.
	KeyAs string `yaml:"keyAs"`
}

// Exceptions are the API keys of one behavior-overrides file.
type Exceptions struct {
	API API
	// Unwrap lists the components with one property that the released resource shows as the
	// value of that property, for example LuceneQuery in {"luceneQuery": {"value": "error"}}. It
	// applies in every place that has no unwrap key on its field line.
	Unwrap []string
	// Fields has the API part of each field line: component, then field.
	Fields map[string]map[string]Field
	// RequestWrappers maps a nested component to the property of its request component that holds
	// its fields, for example {Policy: policy}. A tool reads it from the line of the component.
	RequestWrappers map[string]string
}

// Check checks that a Delete override names its operation, and that only one line names it.
func (a API) Check() error {
	if a.ClientSetID && a.ServerSetID {
		return errors.New("api.clientSetID and api.serverSetID both describe the id: keep the one that states who sets it")
	}
	if a.UpdateIDOutsideWrapper && (a.RequestWrapper == "" || !a.UpdateIDInBody) {
		return errors.New("api.updateIDOutsideWrapper needs api.requestWrapper and api.updateIDInBody")
	}
	if err := checkValues("api.createValues", a.CreateValues); err != nil {
		return err
	}
	if a.GetFromList != nil && a.GetByIDs != "" {
		return errors.New("api.getFromList and api.getByIDs both say how Get reads the resource: keep one")
	}
	if a.GetFromList != nil {
		if err := checkValues("api.getFromList.filters", a.GetFromList.Filters); err != nil {
			return err
		}
		if err := checkValues("api.getFromList.query", a.GetFromList.Query); err != nil {
			return err
		}
	}
	if r := a.batchCreateResult(); r != nil && (r.Resource == "" || r.Status == "" || len(r.Created) == 0) {
		return errors.New("api.batchWrite.createResult needs resource, status, and created")
	}
	if a.batchCreateResult() != nil && a.CreateResponseOnlyIDProperty != "" {
		return errors.New("api.batchWrite.createResult and api.createResponseOnlyIDProperty both say what the Create response holds: keep one")
	}
	if d := a.Delete; d != nil && d.Operation == "" && (d.IDs == "" || a.Operations == nil || a.Operations.Delete == "") {
		return errors.New("api.delete.operation is required, unless api.delete.ids removes through api.operations.delete")
	}
	if d := a.Delete; d != nil && len(d.Values) != 0 && d.IDs == "" {
		return errors.New("api.delete.values needs api.delete.ids")
	}
	if a.Delete != nil {
		if err := checkValues("api.delete.values", a.Delete.Values); err != nil {
			return err
		}
	}
	if m := a.Methods; m != nil {
		if m.Create == "" && m.Update == "" {
			return errors.New("api.methods names no method: set create, update, or both")
		}
		if m.Create != "" && m.Create != "PUT" {
			return fmt.Errorf("api.methods.create is %q: only PUT differs from the POST that a Create has by default", m.Create)
		}
		if m.Update != "" && m.Update != "POST" {
			return fmt.Errorf("api.methods.update is %q: only POST differs from the PATCH or PUT that an Update has by default", m.Update)
		}
	}
	if a.Overwrite != nil {
		if o := a.Operations; o == nil || o.Create == "" || o.Create != o.Update || o.Create != o.Delete {
			return errors.New("api.overwrite needs api.operations to name the write as create, update, and delete")
		}
		if a.Delete != nil || a.RequestWrapper != "" || a.UpdateIDInBody || a.ClientSetID || a.ServerSetID || a.IDProperty != "" || a.CustomMethods || a.Methods != nil || a.UpdateMaskInBody || a.CreateResponseOnlyIDProperty != "" || a.BatchWrite != nil || len(a.CreateValues) != 0 || a.GetFromList != nil {
			return errors.New("api.overwrite describes a resource without an id or a wrapper; it cannot go with the other api keys")
		}
		for name, value := range a.Overwrite.GetQuery {
			if name == "" || value == "" {
				return errors.New("api.overwrite.getQuery maps a query parameter to a value; neither can be empty")
			}
		}
	}
	if a.Operations == nil {
		return nil
	}
	o := a.Operations
	if o.List != "" && o.Create == "" && o.Get == "" && o.Update == "" && o.Delete == "" {
		return nil // only the List
	}
	if o.Create == "" || o.Get == "" || o.Update == "" || o.Delete == "" {
		return errors.New("api.operations needs create, get, update, and delete")
	}
	if a.Delete != nil && a.Delete.Operation != "" {
		return errors.New("api.delete and api.operations both name the Delete operation: keep only api.operations.delete")
	}
	return nil
}

// checkValues checks a map of property names to the values that a call always sends: neither can be
// empty.
func checkValues(key string, values map[string]string) error {
	for name, value := range values {
		if name == "" || value == "" {
			return fmt.Errorf("%s maps a property to a value; neither can be empty", key)
		}
	}
	return nil
}

// batchCreateResult returns the createResult line of api.batchWrite, or nil.
func (a API) batchCreateResult() *CreateResult {
	if a.BatchWrite == nil {
		return nil
	}
	return a.BatchWrite.CreateResult
}

// Check checks the createAs, collection, and keyedBy keys of a field line.
func (l Field) Check() error {
	if l.KeyedBy != nil && (l.KeyedBy.Key == "" || l.KeyedBy.Key == l.KeyedBy.Value) {
		return errors.New("keyedBy needs a key, and a value other than the key")
	}
	if k := l.KeyedBy; k != nil && k.Object && k.Value != "" {
		return errors.New("keyedBy: object holds the whole item, so value cannot be set")
	}
	if k := l.KeyedBy; k != nil && !k.Object && (len(k.Arms) != 0 || k.KeyAs != "") {
		return errors.New("keyedBy: arms and keyAs need object: true")
	}
	if l.KeyedBy != nil && l.Collection != "" {
		return errors.New("keyedBy makes a map, so collection cannot be set")
	}
	if err := checkCreateAs(l.CreateAs); err != nil {
		return err
	}
	if l.RequestAs != "" && slices.Contains(strings.Split(l.RequestAs, "."), "") {
		return fmt.Errorf("requestAs is a request path of dot-separated names; %q is not one", l.RequestAs)
	}
	if l.UpdateAs != "" && slices.Contains(strings.Split(l.UpdateAs, "."), "") {
		return fmt.Errorf("updateAs is a request path of dot-separated names; %q is not one", l.UpdateAs)
	}
	if l.CreateNegate && l.RequestAs == "" {
		return errors.New("createNegate needs requestAs, the name that the Create body gives the field: without it Create sends the field under its own name with the opposite meaning")
	}
	if l.CreateNegate && l.Negate {
		return errors.New("negate negates the field in both bodies, so createNegate cannot be set with it")
	}
	if l.Collection != "" && l.Collection != "set" {
		return fmt.Errorf("collection is %q, want set", l.Collection)
	}
	return nil
}

// checkCreateAs checks a createAs map: each property names one Create field, and no two
// properties name the same one.
func checkCreateAs(into map[string]string) error {
	seen := map[string]bool{}
	for nested, flat := range into {
		if nested == "" || flat == "" {
			return errors.New("createAs maps a property to a Create field; neither can be empty")
		}
		if seen[flat] {
			return fmt.Errorf("createAs names the Create field %q twice", flat)
		}
		seen[flat] = true
	}
	return nil
}

// CheckUnwrap checks that the unwrap list names each component once.
func CheckUnwrap(unwrap []string) error {
	for i, name := range unwrap {
		if name == "" {
			return fmt.Errorf("unwrap[%d] is empty", i)
		}
		if slices.Contains(unwrap[:i], name) {
			return fmt.Errorf("unwrap names %s twice", name)
		}
	}
	return nil
}

// APIPolicy returns the rule set that the API keys state, for a resource of any kind. The keys are
// facts about the API, such as a batch Create body or a List that a Get reads, so a new resource
// uses them as a released one does. It does not turn on the rules of a released resource: the
// field lines, the unwrap list, and the released enums are not part of it.
func (e Exceptions) APIPolicy() model.Policy {
	p := model.Policy{
		ReleasedLimitsAll:            e.API.ReleasedLimits,
		RequestWrapper:               e.API.RequestWrapper,
		UpdateIDInBody:               e.API.UpdateIDInBody,
		UpdateIDOutsideWrapper:       e.API.UpdateIDOutsideWrapper,
		ClientSetID:                  e.API.ClientSetID,
		ServerSetID:                  e.API.ServerSetID,
		IDProperty:                   e.API.IDProperty,
		CreateResponseOnlyIDProperty: e.API.CreateResponseOnlyIDProperty,
		CustomMethods:                e.API.CustomMethods,
		UpdateMaskInBody:             e.API.UpdateMaskInBody,
		GetByIDs:                     e.API.GetByIDs,
		BatchWrite:                   e.API.BatchWrite != nil,
		CreateValues:                 maps.Clone(e.API.CreateValues),
		RequestWrappers:              maps.Clone(e.RequestWrappers),
	}
	if e.API.GetFromList != nil {
		p.GetFromList, p.ListFilters, p.GetQuery = true, maps.Clone(e.API.GetFromList.Filters), maps.Clone(e.API.GetFromList.Query)
	}
	if r := e.API.batchCreateResult(); r != nil {
		p.CreateResult = &model.CreateResultLine{Resource: r.Resource, Status: r.Status, Created: slices.Clone(r.Created), Message: r.Message, MatchUsername: r.MatchUsername}
	}
	if m := e.API.Methods; m != nil {
		p.CreateMethod, p.UpdateMethod = m.Create, m.Update
	}
	if e.API.Overwrite != nil {
		p.Overwrite = true
		p.GetQuery = maps.Clone(e.API.Overwrite.GetQuery)
		p.WriteReturnsResource = e.API.Overwrite.WriteReturnsResource
		p.DeleteMakesNoCall = e.API.Overwrite.DeleteMakesNoCall
	}
	if e.API.Operations != nil {
		p.Operations = model.OperationIDs{
			Create: e.API.Operations.Create,
			Get:    e.API.Operations.Get,
			Update: e.API.Operations.Update,
			Delete: e.API.Operations.Delete,
			List:   e.API.Operations.List,
		}
	}
	if d := e.API.Delete; d != nil {
		p.DeleteOperation, p.DeleteIDs, p.DeleteValues = d.Operation, d.IDs, maps.Clone(d.Values)
	}
	return p
}

// Policy returns the rule set of a released resource that the API keys state. A field that
// a line skips or marks readOnly is released: the line says how an omitted value behaves.
// The tool adds the exceptions that its own keys cover.
func (e Exceptions) Policy() model.Policy {
	p := e.APIPolicy()
	p.Existing = true
	p.Unwrap = slices.Clone(e.Unwrap)
	for _, name := range sortedKeys(e.Fields) {
		fields := e.Fields[name]
		for _, field := range sortedKeys(fields) {
			line := fields[field]
			if line.Unwrap != nil {
				if p.UnwrapFields == nil {
					p.UnwrapFields = map[string]bool{}
				}
				p.UnwrapFields[name+"."+field] = *line.Unwrap
			}
			if line.RequestAs != "" {
				if p.RequestNames == nil {
					p.RequestNames = map[string]string{}
				}
				p.RequestNames[name+"."+field] = line.RequestAs
			}
			if line.ItemName != "" {
				if p.ItemNames == nil {
					p.ItemNames = map[string]string{}
				}
				p.ItemNames[name+"."+field] = line.ItemName
			}
			if line.UpdateDefault != "" {
				if p.UpdateDefaults == nil {
					p.UpdateDefaults = map[string]string{}
				}
				p.UpdateDefaults[name+"."+field] = line.UpdateDefault
			}
			if line.UpdateAs != "" {
				if p.UpdateNames == nil {
					p.UpdateNames = map[string]string{}
				}
				p.UpdateNames[name+"."+field] = line.UpdateAs
			}
			if line.Negate {
				p.RequestNegated = append(p.RequestNegated, name+"."+field)
			}
			if line.CreateNegate {
				p.CreateNegated = append(p.CreateNegated, name+"."+field)
			}
			if line.Skip {
				p.Skip = append(p.Skip, name+"."+field)
			}
			if line.ReadOnly {
				p.ReadOnly = append(p.ReadOnly, name+"."+field)
			}
			if line.Optional {
				p.Optional = append(p.Optional, name+"."+field)
			}
			if line.ReleasedLimits {
				p.ReleasedLimits = append(p.ReleasedLimits, name+"."+field)
			}
			if line.Collection == "set" {
				p.Sets = append(p.Sets, name+"."+field)
			}
			if k := line.KeyedBy; k != nil {
				if p.KeyedBy == nil {
					p.KeyedBy = map[string]model.KeyedLine{}
				}
				p.KeyedBy[name+"."+field] = model.KeyedLine{Key: k.Key, Value: k.Value, Object: k.Object, Arms: maps.Clone(k.Arms), KeyAs: k.KeyAs}
			}
			if into := line.CreateAs; len(into) != 0 {
				if p.CreateAs == nil {
					p.CreateAs = map[string]map[string]string{}
				}
				p.CreateAs[name+"."+field] = maps.Clone(into)
			}
			if line.Skip || line.ReadOnly {
				p.Released = append(p.Released, name+"."+field)
			}
		}
	}
	return p
}

// ContractReadOnly reports whether the contract marks field of schema readOnly. A readOnly
// line on that field is then stale.
func ContractReadOnly(schema *base.Schema, field string) bool {
	built, err := schema.Properties.GetOrZero(field).BuildSchema()
	return err == nil && built.ReadOnly != nil && *built.ReadOnly
}

func sortedKeys[V any](m map[string]V) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return slices.Clip(keys)
}
