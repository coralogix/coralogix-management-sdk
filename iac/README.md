# iac

`iac` is the shared part of the code generators for infrastructure-as-code tools, such as a
provider or a Kubernetes operator. It reads the OpenAPI of the SDK, builds a model of one
resource, and rejects a resource whose API breaks the contract.

It is a separate Go module, so SDK users do not get its dependencies.

## Rule

`iac` holds only facts and checks about the API. They are true for every tool.
A fact or check that only one tool needs belongs in that tool's generator.

| Belongs in `iac` | Belongs in a tool's generator |
|---|---|
| "An enum zero value is `<PREFIX>_UNSPECIFIED`." | "A field name must not collide with another one after the tool renames it." |
| "The API sends the id in the Update body." | "A uint64 must fit the integer type of the tool." |
| "The SDK has the method `GetThing`." | "The tool's own client set has an accessor for the API client." |

The CI step "Keep tool code out of the iac module" checks this for the first tool, by its name.

## Packages

| Package | Job |
|---|---|
| `source` | Finds the `openapi.yaml` of the SDK version that a tool's `go.mod` pins. |
| `model` | Loads the OpenAPI, builds the model of one resource, and runs the contract checks. |
| `overrides` | The keys of a `behavior-overrides.yaml` file that describe the API, and the `Policy` they make. `Exceptions.APIPolicy` has the `api` keys, which are facts about the API and apply to a new resource too. `Exceptions.Policy` adds the rules of a released resource: field lines, unwrap, and `Existing`. |
| `sdkcheck` | Lists the SDK names that the generated code uses, and checks that the pinned SDK has them. |
| `issue` | One problem with a code, and a sorted report of problems. |

## Why the manifest format is in `iac`

A manifest is not a fact about the API. It is a fact about a target. But a generator writes it and another tool reads it, so the two sides must agree on one shape. These are the reasons that the format lives here:

- Every generator writes the same format. A reader does not need one parser for each tool.
- The reader checks a manifest against the same model that the generator used (`manifest.Validate`). A field of the API that the manifest does not cover is an error, not a silent gap.
- The format knows no tool. It says `target`, never the name of a tool. The facts in a file (a path, a spelling, a shape) belong to the generator that writes it.

```go
m := &manifest.Manifest{
	FormatVersion: manifest.FormatVersion,
	Component:     "Thing",
	Target:        manifest.Target{Type: manifest.TargetResource, Name: "thing"},
	Fields:        []manifest.Field{{Path: "id", Omit: manifest.OmitIdentity}, ...},
}
if report := manifest.Validate(m, resource); len(report) > 0 { ... } // resource comes from model.Build
data, _ := manifest.Write(m)                                         // sorted, stable bytes
m, err := manifest.Read(data)                                        // strict: unknown keys and a higher version fail
```

The package comment of `manifest` (`go doc ./manifest`) has the path syntax and every key.

### Format version 2

Version 2 adds facts that a collection resource with nested policies needs. A manifest that uses none of them stays version 1, with the same bytes. `manifest.Write` stamps the lowest version that holds the manifest, so a generator keeps setting `manifest.FormatVersion`. `manifest.Read` accepts `FormatVersion` to `MaxFormatVersion`.

| Addition | Shape | Meaning |
|---|---|---|
| `inline` (a fourth form of entry) | `{"path": "things[].rules", "inline": true}` | An object that the target does not show as a place of its own. Its fields have their own entries, with full target paths. It does not cover them. |
| `joinedBy` | `{"path": "things[].match.names", "target": "things[].names", "collection": "set", "joinedBy": ","}` | One API string that the target shows as the list or set of its pieces. `""` is an empty list. |
| `negate` | `{"path": "things[].enabled", "target": "things[].disabled", "negate": true}` | The target shows the opposite of the API bool. A default is in the shape of the target. |
| `keyedBy`, omit `key` | `{"path": "things[].tags", "target": "things[].tags", "keyedBy": "key"}` and `{"path": "things[].tags[].key", "omit": "key"}` | A list of objects that the target shows as a map keyed by a string property. The other properties have `{}` target paths. |
| `absentWhenSet` | `{"path": "things[].routes", "target": "things[].routes", "absentWhenSet": ["things[].priority", "things[].override"]}` | When the API holds a value for any listed sibling in the same object, the field reads as missing: the server filled it, and the user never wrote it. A value is what the renderer's own rule says is not absent: the zero value of an enum is absent, and an object that is present is a value. Each path is a field of the same object with a shown entry. The path of an unwrapped value ends in its wrapper. |
| `api` | see below | The facts that rebuild the model. |

An empty list is already absent (`absent` is `"omit"` by default), so a target that reads an empty list as null needs no fact.

The `api` block holds the keys of `model.Policy` that shape the model and that the contract does not state: `operations`, `overwrite` (with `getQuery`, `writeReturnsResource`, `deleteMakesNoCall`), `requestWrappers`, `requestNames`, `requestNegated`, and `unwrap`. The block is the same for every target of a resource except for `unwrap`, which is a choice of the target: each target lists the components it shows as the value of their one property. A generator sets `m.API = manifest.APIOf(resource.Policy)`, and a renderer builds the same model with `m.API.Apply(model.Policy{Existing: true})`. `Validate` reports `MANIFEST_API_MISMATCH` when the block is not what the policy of the model says. A manifest with no block is not checked, as before.

A reader that supports only version 1 fails a version 2 file with `MANIFEST_VERSION_UNSUPPORTED`, before it reads a key. A file that says version 1 and uses a fact of version 2 is `MANIFEST_VERSION_TOO_LOW`. A tool pins a producer and `iac` together, so the `iac` that reads a file is at least as new as the one that wrote it.

### Format version 3

Version 3 adds one top-level block, `requestShapes`, for a reader that has the manifest and no OpenAPI document of the resource. The facts that say how a Create request holds a field are in the model, and the model needs the document. A manifest that has no block stays at its version, with the same bytes.

| Addition | Shape | Meaning |
|---|---|---|
| `requestShapes` | `{"things[].enabled": {"path": ["thing", "disabled"], "negated": true}, "things[].rules": {"required": true}, "things[].id": {"readOnly": true}}` | By the path of the field, how the Create request holds it when that is not how the API returns it. |

The members of a shape:

| Member | Meaning | In the model |
|---|---|---|
| `path` | The property path that holds the field in the request object of its parent, as names, when it is not the field name: `["thing", "name"]` for an item that the request holds in a wrapper object beside others. | `Field.RequestPath`, `ResourceField.RequestPath` split at the dots |
| `negated` | The request holds the opposite of the boolean (`disabled` for `enabled`). | `Field.Negated` (`Policy.RequestNegated`), `ResourceField.CreateNegated` (`createNegate`) |
| `required` | The Create request requires this object, so it holds `{}` when the resource has nothing in it. | `Create.Required` on a field of kind object |
| `readOnly` | The contract marks the response field read-only and the Create request does not have it: the server sets it, and an export drops it. | `Create == nil` and `Get.ReadOnly` |

The paths are the paths of the model, so a wrapper object that a target shows as a value (`unwrap`) is not part of them. The block says nothing about a target: two manifests of one resource hold the same shapes. A generator sets `m.RequestShapes, err = manifest.RequestShapes(doc, component, operationIDs, policy)`, which is nil when no field has a shape. It builds the model without the `skip` lines of the policy, because a target skips fields that the server sets (a creation time, an owner), and the Create request still lacks them. `manifest.RequestShapesOf(resource)` reads the shapes of a model that is already built. `Validate` checks that each path is a field of the model, and that `negated` is on a boolean. It does not compare the block with the model, because the model of a renderer is built from the `api` block, which does not hold every key.

A reader that supports versions 1 and 2 fails a version 3 file with `MANIFEST_VERSION_UNSUPPORTED`. A file that says version 2 and holds the block is `MANIFEST_VERSION_TOO_LOW`. A producer that adds the block makes its readers move to this `iac`: a tool pins a producer and `iac` together, as for version 2.

## How a tool uses it

The tool's generator calls `iac`. `iac` never calls the tool.

```go
input, _ := source.Resolve(".")                              // the pinned openapi.yaml
doc, _ := model.Load(input.OpenAPI)
policy := file.Exceptions().Policy()                         // the API keys of the tool's overrides file
// The tool adds the exceptions that its own keys cover to policy.
report := model.ValidateWithPolicy(doc, "Thing", model.OperationIDs{}, policy)
// The tool appends its own checks to report, then stops if report is not empty.
resource, _ := model.BuildWithPolicy(doc, "Thing", model.OperationIDs{}, policy)
tag, _ := sdkcheck.ResourceTag(doc, resource)
refs, _ := sdkcheck.Names(resource, tag, input.SDKModule, nil)
// The tool appends the names of its own code that the generated code calls.
loaded, _ := sdkcheck.Load(refs, input.ModuleRoot)
report = sdkcheck.Issues(refs, loaded, func(sdkcheck.Ref) sdkcheck.Source {
	return sdkcheck.Source{Module: input.SDKModule, Version: input.SDKVersion, Dir: input.SDKDir}
})
```

## How the model finds the operations

For each step (Create, Get, Update or Replace, Delete), the model looks for an operationId that ends in `_<Step><Component>`, for example `_GetThing`. An explicit operationId always wins.

When that search does not resolve the resource, a fallback runs for each step that has no match. It takes the operations whose operationId is `<Service>_<Step><anything>` and whose 200 response is the component. A Create or Delete on the path of the Get also matches, because a Delete often returns an empty body. The service is the operationId prefix before the first `_`. The model accepts the step only when exactly one operation matches. Zero matches stay `OPERATION_NOT_FOUND`, and the remediation says the fallback found none. Several matches are `OPERATION_AMBIGUOUS`.

```text
SettingsService_GetSettings     GET   /v1/settings   returns SettingsThing   -> Get
SettingsService_UpdateSettings  PATCH /v1/settings   returns SettingsThing   -> Update
```

The fallback never runs for a resource that the suffix search already resolves.

In both searches, and for the List on the Create path, a deprecated operation gives way. When several operations match one step and exactly one of them is not `deprecated: true`, the model takes that one. An API that moves its Update from a `PUT` to a `PATCH` keeps the old `PUT`, deprecated, next to the new `PATCH`:

```text
ThingsService_ReplaceThing  PUT    /v1/things        deprecated: true
ThingsService_UpdateThing   PATCH  /v1/things/{id}                      -> Update
```

Two matches that are not deprecated stay `OPERATION_AMBIGUOUS`. Two deprecated matches with no current one stay `OPERATION_AMBIGUOUS` too. One deprecated operation alone still matches, because it is the only call of the step. An explicit operationId can name a deprecated operation. The golden contract is `model/testdata/movedthing.yaml`.

## Update mask

An `Update` that is a `PATCH` has a required `updateMask` (or `update_mask`) query parameter, or an optional `updateMask` string property in the JSON body. The model sets `Resource.UpdateMask` to its name, and `Resource.MaskInBody` when it is a body property. The generated update sends the same changed-field mask either way, and the mask is no resource field.

For a new resource, the contract states where the mask is: a `PATCH` Update with no mask query parameter and an optional `updateMask` string property in a request body reads as a body mask, with no overrides file. This sets `Policy.UpdateMaskInBody`, which `Resource.Policy` records. A mask that is also a query parameter stays the query mask's contract, so the body property is still an error (`update body: ... must be a query parameter`). A `PUT` replaces the resource and has no mask, so the inference never applies to it.

A released resource (`Policy.Existing`) does not infer it: it states a body mask with `api.updateMaskInBody`, as before. `Policy{Existing: true, UpdateMaskInBody: true}` builds and validates. A tool that builds a released resource without knowing where the mask is gets an `*model.UpdateMaskInBodyError` (match it with `errors.As`, not the message) when the Update body has a mask property and the operation has no mask parameter, and can build again with `UpdateMaskInBody` set. `model.UpdateMaskRule(pattern)` is the one decision on which mask paths the pattern accepts, and whether it accepts dotted paths.

The facade puts the mask in the body when a named body would break the gRPC clients. A full replace (`PUT`) and an Update by `POST` have no mask.

## Validate only

A `Create` or an `Update` can have the AIP-163 validate-only flag: an optional `boolean` named `validate_only` (or `validateOnly`). With `validate_only=true`, the API runs every check of the real call and stores nothing. The flag can be in one of two places:

- `query`: a query parameter, as with `body: "widget"` in the gRPC binding. The SDK setter is `ValidateOnly(bool)` on the request builder (`create.validateOnly` and `update.validateOnly` in `sdkcheck.Names`).

  ```
  POST /examples/widgets/v1?validate_only=true
  {"name": "w1"}
  ```

- `body`: a property at the top level of the JSON body, as with `body: "*"`: among the fields, or beside the request wrapper. The SDK field is `ValidateOnly` (`*bool`) of the body type (`create.body.validateOnly` and `update.body.validateOnly`). A property inside the wrapper is a field of the resource.

  ```
  POST /examples/widgets/v1
  {"widget": {"name": "w1"}, "validateOnly": true}
  ```

The model sets `Resource.CreateValidateOnly` and `Resource.UpdateValidateOnly` when the call has the flag in either place, and `CreateValidateOnlyIn` and `UpdateValidateOnlyIn` to `query` or `body`. A resource that always exists has no own Create call, so its Create values are those of its Update. The flag is no resource field.

Any other shape of the flag is `VALIDATE_ONLY_INVALID`: it is in the query and in the body, it is not in the query or the body, it is not a boolean, it is required, it is readOnly (body), or it appears under both names. Generation and the check reject the same contracts. A `Get` or a `Delete` ignores the flag.

## Request id

A `Create` can have an AIP-155 idempotency key: an optional plain `string` named `request_id` (or `requestId`). The model sets `Resource.CreateRequestID` to its name and `Resource.CreateRequestIDIn` to where it is:

- `body`: a top-level property of the Create body that Update and the resource do not have. The SDK holds it in a field of the body type (`create.body.requestId` in `sdkcheck.Names`).
- `query`: a query parameter of Create, as with `body: "widget"` in the gRPC binding. The SDK setter is `RequestId(string)` on the request builder (`create.request_id`). Update may have the same parameter; only Create uses it.

A key in the body wins over a key in the query. A resource that always exists has no own Create call, so it has no key. The key is no resource field.

## List

`Resource.List` describes the operation that lists the resources. The model records facts. The tool decides what to generate from them.

| Field | Fact | Example |
|---|---|---|
| `ItemsField` | The response property that holds the items. | `connectors` |
| `ItemComponent` | The component of an item. | `Connector`, `PresetSummary` |
| `Full` | The item component is the resource component. | `true` for `Connector` |
| `IDField` | The item property that holds the resource id. It is the `IDField` of the resource. | `id` |
| `NameField` | `name` when the item has a string `name`, `""` otherwise. | `name` |
| `Paged` | A query parameter pages the List, or the response has a next page token. | `pageSize`, `pagination.page_token` |

Build finds the List in one of two ways:

- With no name, the List is the GET on the Create path. When the model cannot describe it, `List` is nil and `ListProblem` says why. This is not an issue, so the resource stays eligible.
- `OperationIDs.List`, or `api.operations.list` in the overrides file, names the List. Use it when the List is not on the Create path:

  ```yaml
  api:
    operations:
      list: PresetsService_ListPresetSummaries   # GET /v1/presets:summariesList
  ```

  A named List that the model cannot describe is an issue, because the user asked for it. `list` can be the only key of `api.operations`. The four lifecycle keys are set together, or not at all.

A List needs:

- GET, no path parameters, and no required parameter that does not page.
- The one tag of Get, so the SDK has it in the same package.
- A 200 response component with exactly one array of component objects. Other properties, such as `nextPageToken` or `totalCount`, are allowed.
- An item with the id property of the resource, of the same type.

| Code | Problem |
|---|---|
| `LIST_OPERATION_NOT_FOUND` | No operation has the named operationId. |
| `LIST_OPERATION_AMBIGUOUS` | More than one operation matches. |
| `LIST_OPERATION_METHOD_INCOMPATIBLE` | The operation is not a GET. |
| `LIST_PATH_PARAMETER_UNSUPPORTED` | The operation has a path parameter. |
| `LIST_REQUIRED_PARAMETER_UNSUPPORTED` | The operation requires a parameter that does not page. |
| `LIST_TAG_INCOMPATIBLE` | The operation does not have the one tag of Get. |
| `LIST_SINGLETON_UNSUPPORTED` | The resource is a singleton. |
| `LIST_RESPONSE_UNSUPPORTED` | The 200 response is missing or is not a component. |
| `LIST_ITEMS_NOT_FOUND` | The response has no array of component objects. |
| `LIST_ITEMS_AMBIGUOUS` | The response has more than one array of component objects. |
| `LIST_ITEM_ID_MISSING` | The item has no id property. |
| `LIST_ITEM_ID_TYPE_INCOMPATIBLE` | The item id does not have the type of the resource id. |

`sdkcheck.Names` adds the List call, the items field, and the id and name fields of a summary item only when `List` is set. A resource without a List needs no new SDK name.

## A request shape that differs from the read shape

A released API can take a value in a Create or Update request under another name than the resource component (Get) has, or deeper in an object. A `requestAs` key on the field line and an `api` key of the overrides file describe it. Without them, the model matches top-level fields by identical property names, so such a resource gets `FIELD_LIFECYCLE_UNSUPPORTED`.

| Key | Meaning | Model |
|---|---|---|
| `requestAs` (field line) | The path of the property that holds the field in the Create and Update bodies, after the `requestWrapper` is removed, dot-separated through object properties, for example `integrationParameters.parameters`. Only a field of the resource component can have it. | `Policy.RequestNames`, `ResourceField.RequestPath` |
| `updateDefault` (field line) | The value that a new resource has in a field that only Update can set (Create cannot send it). The contract does not declare it as a default, because an omitted value in Update keeps the stored value. The field is managed: the generated Create follows with an Update when the configuration sets another value. Only a field of the resource component that Update and Get have and Create does not; the contract must not declare the default itself. The value must fit the Update field (its type, enum, and limits), as the default of a contract must: `FIELD_DEFAULT_INVALID` otherwise. | `Policy.UpdateDefaults`, `ResourceField.Update.Default` |
| `updateAs` (field line) | The path of the property that holds the field in the Update body only, for an API that names a value differently in Update than in Create and Get (`name` in Create and Get, `newName` in Update). The Create body keeps the path of `requestAs`, or the field name. On a server-set id that Update sends in its body (`updateIDInBody`), it names the body property that holds the id, such as `customEnrichmentId` next to a Get `id`. That property must be at the top level of the body. | `Policy.UpdateNames`, `ResourceField.UpdateRequestPath`, `ResourceField.RequestPathOf(update)` |
| `api.updateIDOutsideWrapper` | With `requestWrapper` and `updateIDInBody`, the Update body carries the id property beside the wrapper property, not inside it. | `Policy.UpdateIDOutsideWrapper`, `Resource.UpdateIDOutsideWrapper` |

The model matches the field by its request path, so the request property is not a separate request-only field, and the type checks run on the leaf. A path that only one body has makes the field absent from the other request. A container object that loses all its properties to the keys is not a field either. `api.idProperty` names the id field when the path parameter has another name (`integration_id` and `id`).

| Code | Problem |
|---|---|
| `REQUEST_NAME_UNKNOWN_FIELD` | The field line is not on a property of the resource component. |
| `REQUEST_NAME_NOT_FOUND` | Neither the Create nor the Update body has the path. |
| `REQUEST_NAME_NOT_OBJECT` | A segment before the last is not an object. |
| `REQUEST_NAME_DUPLICATE` | Two fields map to one path, or to a path that holds the other. |
| `REQUEST_NAME_CONFLICT` | A request body has a property with the name of the field, which `requestAs` also maps. |
| `OVERRIDE_UNUSED` | The path is the name of the field. |
| `UPDATE_ID_OUTSIDE_WRAPPER_UNSUPPORTED` | `updateIDOutsideWrapper` is set without `requestWrapper` and `updateIDInBody`. |
| `UPDATE_ID_NOT_IN_BODY` | The Update body has no id property beside the wrapper. |
| `UPDATE_ID_INSIDE_WRAPPER` | The wrapper also has the id property, so the key is wrong or ambiguous. |

```yaml
api:
  requestWrapper: metadata
  updateIDInBody: true
  updateIDOutsideWrapper: true   # Update is {id, metadata}
  idProperty: id                 # the path parameter is integration_id
types:
  DeployedIntegrationInformation:
    fields:
      definitionKey: {requestAs: integrationKey}
      definitionVersion: {requestAs: version}
      parameters: {requestAs: integrationParameters.parameters}
```

A tool renders the expand code from `ResourceField.RequestPath` and `Resource.UpdateIDOutsideWrapper`. The model also records the component that the request wrapper holds (`Operation.RequestComponent`, for example `IntegrationMetadata`) and the components of the objects that a dotted path goes through (`ResourceField.RequestObjects`), also for a resource without a request wrapper, whose Create body nests a field that the response holds at the top level (`keyPermissions.presets`). `sdkcheck.Names` reads all of them: the wrapper field has the request component as its type, a renamed field is a field of that component or of an object inside it, and the Update id beside the wrapper is a field of the Update body.

`requestWrapper` can hold the resource in only one of the two bodies. The contract says which, so no key states it. A Create body without the wrapper property, next to an Update body that has it, is the resource itself (`Policy.CreateUnwrapped`). An Update body without the wrapper property, next to a Create body that has it, is the resource itself too (`Policy.UpdateUnwrapped`): an API that moves its Update from a wrapped `PUT` (`{"connector": {...}}`) to a `PATCH` that takes the fields (`body: "connector"` in the proto) keeps the wrapper in Create, and the same file reads both contracts. `Policy.WrapperOf(create)` is the wrapper of each body, and `sdkcheck.Names` reads each body by it.

A `skip` line on a top-level field also ends the shape errors that the model finds inside the field, such as an enum without its zero value: the resource does not manage the field.

### A wrapper that only a request holds

When Create and Get hold a list and Update holds the same list in a one-property object (`{"presets": {"presets": ["a"]}}`), an `unwrap` entry for the Update component collapses the wrapper before the Update type is compared with the type in the response. The model records it as `Type.RequestWrapper`, a `Wrapper` that has an `UpdateSchema` (or a `CreateSchema`) and no `Schema`: `UpdateType()` has it as its outermost wrapper, and `CreateType()` and the response type have none. A wrapper that the response holds too is left to `unwrap`, which collapses it in every request.

### A list of objects shown as strings

`itemName: <property>` on the field line of a list or set shows the items of the response as the strings of one property of each item. The response holds each preset as `{"name": "APM", "permissions": [...]}`, and Create and Update send `"APM"`. `Type.Projected` names the item component and the property in the response view, `Elem` is the type of the property, and the request types have no projection. `ITEM_NAME_UNSUPPORTED` says that the field is no list or set of components, that the item has no such property, or that the property is no plain string. `sdkcheck.Names` adds the item component and its property.

A `oneOf` arm is a field that is set or not set, so it is allowed to carry `x-coralogix-presence`: the OpenAPI fork writes the mark on a scalar arm (a wrapped bool, string, or number), and it states what the arm already is. Any other attribute on an arm (a default, `required`, `readOnly`) is still an error. An enum of an existing resource may have its zero value only, for example `LOGS_ANOMALY_CONDITION_TYPE_MORE_THAN_USUAL_OR_UNSPECIFIED`: the value is the zero value, as the first value of every other enum of an existing resource is, and the resource names how a tool shows it. A new resource still needs a business value next to the zero value.

## Hints for generated tests

The API owner can put facts about a field in the proto: `openapiv3_field.iac`. The OpenAPI fork writes them as `x-coralogix-iac` on the property schema, next to a `$ref` when the property is one. The model reads them into `Attrs.IaC`. A hint never changes the type, the lifecycle, or any other fact of the resource. It only tells a tool what to put in the tests that it generates.

```yaml
colors:
  type: object
  additionalProperties: {$ref: '#/components/schemas/Color'}
  x-coralogix-iac:
    examples: [{"cpu": {"color": "#ff0000"}}, {"cpu": {"color": "#00ff00"}}]
priority:
  type: string
  x-coralogix-iac:
    conflictsWith: [note]
    requires: [{field: mode, equals: "FAST"}]
timezone:
  type: string
  x-coralogix-iac:
    requires: [{field: standard, equalsAny: ["JAVASDF", "GOLANG"]}]
mode:
  $ref: '#/components/schemas/Mode'
  x-coralogix-iac:
    valueRequires:
      - value: FAST
        requires: [{field: note, equals: "fast note"}]
      - {value: SAFE, untestable: "needs a licence"}
```

| Key | Field of `IaCHints` | Meaning |
|---|---|---|
| `examples` | `Examples []any` | Values as the API writes them. `[0]` is for a create, `[1]` is for an update. A map or an object example holds the whole value. |
| `requiredByApi` | `RequiredByAPI` | The API refuses a create without the field. |
| `conflictsWith` | `ConflictsWith` | Sibling fields that the API refuses together with this field. |
| `requires` | `Requires` | Sibling fields that the API needs when this field is set. `Equals` is set when `HasEquals` is true. `EqualsAny` lists the values of the sibling that the API accepts next to this field: a test must not combine the field with a value that the list does not name, so a new value of the sibling is safe until someone adds it. |
| `armFixed` | `ArmFixed` | A oneOf arm: an update cannot switch to or from it. |
| `valueRequires` | `ValueRequires []IaCValueRequires` | An enum field: for single values, the sibling fields that a config must set when the field has the value (`Requires`, as in `requires`), or `Untestable`, the reason that no test can use the value. A value has one entry, with `Requires` or `Untestable`. |

A tool reads the hints of a field with `ResourceField.IaC()` or `Field.IaC()`. The hints can sit on the field in the response, in the Create request, or in the Update request. The method returns the first one in that order. Names are JSON names, as in `Field.Name`.

`Validate` reports `IAC_HINT_INVALID` when a hint cannot hold:

- an example does not fit the type of the field: a wrong JSON kind, a value that is not in the enum (or is its zero value), a number that breaks the limits, a string that breaks `minLength`, `maxLength`, or `pattern`, an object key that is not a field, a required field that is missing, or two arms of one oneOf;
- `requires.equals`, or a value of `requires.equalsAny`, does not fit the type of the required field;
- a `requires` sets both `equals` and `equalsAny`, or its `equalsAny` has fewer than two values or repeats one;
- a name in `conflictsWith` or `requires` is not a sibling field, or is the field itself. A sibling that a `skip` line of the policy removes is still a sibling: the hint states a fact of the contract, and a resource that skips the field cannot set it, so the hint does not apply there;
- `armFixed` is on a field that is not an arm;
- `valueRequires` is on a field that is not an enum, or an entry names a value that is not in the enum (or is its zero value) or names a value twice, sets both or neither of `requires` and `untestable`, or has a `requires` that breaks the rules of `requires` above;
- a key has the wrong shape (for example `requiredByApi: maybe`);
- the response and a request carry different hints for one field.

A type that the API holds in another shape than the model (a wrapper, a projected list, a keyed map) gets no example check. The reader ignores keys that it does not know, so an older SDK works with a newer fork.

## A field that only the requests have

A Create or Update body can have a top-level field that the resource component does not have, such as a `teamId` that the API reads only on write. The model reports it as `FIELD_LIFECYCLE_UNSUPPORTED`. A `skip` line of the resource component can name it: the model then skips it before the lifecycle check, the enum checks, and the other field checks, and Build does not add it, so the generated requests never send it. A request that requires the field still makes the line an error (`SKIP_REQUIRED_FIELD`).

The resource component has no property of that name, so a tool that reports a field line without its field needs another list for a `skip` line. `model.RequestOnlyFields(doc, name, ids, policy)` returns the top-level fields that the Create or Update body has and the resource component does not, read as the field checks read them: without the request wrapper, and with the `requestAs` and `createAs` keys applied. With `Policy.UpdateMaskInBody`, the mask property of the Update body is not in the list: `Build` reads it as the mask. A `skip` line on one of them matches the contract. A line on a field that neither the resource component nor this list has matches nothing, and the tool reports it as unused.

```yaml
types:
  RuleGroup:
    fields:
      teamId: {skip: true}   # Create and Update have it, Get does not
```

## An item id that only Update sends

A list or set item can have a server-assigned id that Create cannot send and that Update takes back, so that the server keeps the item instead of replacing it. The Create item has no `id`. The Update item has an optional `id`, and the response item requires it. `Field.Behavior` is `model.EchoOnUpdate` for it, and `Field.EchoesOnUpdate()` reports it. A tool keeps the value in state, sends it only in the Update request, and never takes it from the configuration: the attribute is computed.

The contract has the shape when all of these hold:

- the field is a direct field of the item of a list or set, not of a map value, of an object inside an item, or of a oneOf arm;
- its type is a string or an integer;
- the response requires it, and the Update item does not;
- Create does not have it. A Create that also has the field makes it a normal field.

Any other field that only Update and the response have is refused with `FIELD_ECHO_ON_UPDATE_UNSUPPORTED`, and the message says which condition fails. A top-level field with that location is still `FIELD_LIFECYCLE_UNSUPPORTED`. `Validate` reports the code from the same check that `Build` makes, so the eligibility check and generation agree. Existing behaviors do not change: only a contract that this section's shape describes was refused before.

## A collection resource

Some released APIs have no item lifecycle. One write replaces every item of a kind, and one Get lists the items of every kind. The resource is then the list: the response component of Get, with one list field. `api.overwrite` describes it.

| Key | Meaning | Model |
|---|---|---|
| `api.overwrite` | The resource is the whole list that one write replaces. `api.operations` names that write as `create`, `update`, and `delete`. Delete sends every list empty. The write response is not the resource, so a tool reads the resource with Get after Create and Update, unless `writeReturnsResource` says otherwise. The write path can differ from the Get path. | `Policy.Overwrite`, `Resource.Overwrite` |
| `api.overwrite.writeReturnsResource` | The write returns the resource: its response has every property of the Get response under the same name, with the same shape and requiredness. Create and Update then take the state from the write response, with no Get. Otherwise the model reports `WRITE_RESPONSE_NOT_RESOURCE`. | `Policy.WriteReturnsResource`, `Resource.WriteReturnsResource` |
| `api.overwrite.deleteMakesNoCall` | A tool makes no API call on Delete: the API cannot remove the items, so they keep their last values. Delete sends no field empty, so a field of the write can be any type, not only a list or a map (`OVERWRITE_FIELD_NOT_COLLECTION` does not apply). | `Policy.DeleteMakesNoCall`, `Resource.DeleteMakesNoCall` |
| `api.overwrite.getQuery` | Query parameters that Get always sends, with their values, when Get lists the items of more than one resource. The value must be one that the parameter accepts. | `Policy.GetQuery`, `Resource.GetQuery` (sorted, with the type of each parameter) |
| `requestWrapper` (tool line of a nested component) | The request object of the component holds its fields in this property, for example `{"policy": {"name": ...}, "logRules": {...}}` for a Get item `{"name": ..., "logRules": ...}`. A field beside the wrapper keeps its place. A new field of the wrapper needs no line. | `Policy.RequestWrappers`, `Field.RequestPath`, `Field.RequestObjects` |
| `requestAs` (field line of a nested component) | As on the resource component, relative to the `requestWrapper` of the component. | `Policy.RequestNames`, `Field.RequestPath` |
| `negate` (field line) | The request sends the opposite of the boolean field, for example `enabled` sent as `disabled`. | `Policy.RequestNegated`, `Field.Negated` |
| `createNegate` (field line) | The Create body sends the opposite of the boolean field, and the Update body sends it as it is: `enabled` in Get and Update, `disabled` in Create. It needs `requestAs` (`requestAs: disabled`), and `updateAs: enabled` names the Update property when it differs from the field. Only a top-level field of the resource component, in a resource that users already have: a new resource fixes the contract instead. It cannot be set with `negate`, which negates the field in both bodies of a nested request object. | `Policy.CreateNegated`, `ResourceField.CreateNegated`; the manifest holds it as `requestShapes[path].negated` (format version 3) |

An overwrite resource is a singleton: no call takes an id. Each field that the write sends is a list or a map, because Delete sends it empty (unless `api.overwrite.deleteMakesNoCall` states that Delete makes no call), and the list takes the item limits of the write: Get lists the items of every resource that its query can select. A required list that accepts `[]` is the contract here, not an issue.

When the write of one kind sends one arm of a `oneOf` of the Get item as a plain field, it always selects that arm. The other arms are not in the request, so they are computed. A tool can leave them out of the resource.

A released resource can use other HTTP methods than the model expects: a Create that is a `PUT` of the collection, and an Update that is a `POST` of the resource. `Policy.CreateMethod` (`"PUT"`) and `Policy.UpdateMethod` (`"POST"`) state them, as `api.methods` does in a behavior-overrides file. Only these two values differ from the default, so any other value is an error. A POST Update has no update mask, and the model does not call it a replace: `Resource.UpdateMethod` is `POST`, `Resource.Replace` is false, and `Resource.UpdateMask` is empty. The API does not say that a field that the body omits is cleared, so a tool decides which fields to send. Without the policy, the model refuses both methods (`OPERATION_METHOD_INCOMPATIBLE`).

A `oneOf` of the Create request that Get and Update do not have (`ROOT_ONEOF_LIFECYCLE_INCONSISTENT`) is no group of the resource when the policy skips arms until fewer than two are left: a skipped arm is never sent. A released resource that shows only the name of a parent that the API also takes by id is an example.

A Create response that holds only the id (`Policy.CreateResponseOnlyIDProperty`) can hold it as a plain integer, when the id field of the resource is the same integer (`int32` or `int64`). The SDK check then expects the field of that Go type.

```yaml
api:
  overwrite:
    getQuery: {source_type: SOURCE_TYPE_LOGS}
  operations:
    create: PoliciesService_AtomicOverwriteLogPolicies
    get: PoliciesService_GetCompanyPolicies
    update: PoliciesService_AtomicOverwriteLogPolicies
    delete: PoliciesService_AtomicOverwriteLogPolicies
types:
  Policy:
    requestWrapper: policy         # the tool reads this line into Exceptions.RequestWrappers
    fields:
      enabled: {requestAs: disabled, negate: true}
```

`sdkcheck.Names` adds the builder method of each Get query parameter and the constant of an enum value, the inline body of the write for Delete, and the fields of a request item through its wrapper (`KindAThingWrite.Thing`, then `ThingCore.Name`). The response keeps its own names.

| Code | Problem |
|---|---|
| `OVERWRITE_SHAPE_UNSUPPORTED` | An operation has a path parameter, or Create, Update, and Delete are not one write. |
| `OVERWRITE_FIELD_NOT_COLLECTION` | The write sends a field that is not a list or a map. |
| `GET_QUERY_UNKNOWN` | Get has no query parameter of that name. |
| `GET_QUERY_VALUE_INVALID` | The parameter is not a scalar or an enum, or does not accept the value. |
| `REQUEST_WRAPPER_NOT_FOUND` | The request object of the component has no object property of that name. |
| `REQUEST_NAME_NOT_FOUND` | A nested `requestAs` path is not in the request object. |
| `REQUEST_NAME_CONFLICT` | A field is both beside and inside the wrapper, or two lines map one field. |
| `REQUEST_NAME_INCONSISTENT` | Create and Update hold a nested field at different paths. |
| `REQUEST_NEGATED_UNSUPPORTED` | The negated field is not a boolean. |
| `REQUEST_NAME_UNKNOWN_FIELD` | A nested line names a component that the resource does not hold, or matches no request of it. |

The golden contract is `model/testdata/overwritething.yaml`.

A tool pins `iac` by the pseudo-version of a commit on `master`.

### Existing batch reads

`api.getByIDs` names a Get query parameter containing string ids. Get returns an array of the
resource; Delete supplies the identity path parameter. The model records the response as
`Response.Items`, and SDK checks include the array query setter and response slice. A tool sends
one id and keeps its released selection behavior. New resources still require a direct Get.

`Policy.ClientRequired` records fields that a released client always supplies, even when Create makes
them optional. Such a field can be required in Update without losing the identity or value needed
for later changes.

## A singleton that always exists

Some APIs have one resource per team that always exists. The API cannot create or remove it: a `GET` with no path parameter reads it, and a `PATCH` or `PUT` on the same path changes it. The contract has no `POST` and no `DELETE`.

The model reads this shape with no policy line. It needs all of this:

- `Get` has no path parameter.
- `Update` is on the same path as `Get`, with no path parameter.
- No operation matches `Create`, and none matches `Delete`.
- The policy does not read the resource from a List, a batch, or an overwrite write.

The model then sets `Resource.AlwaysExists`, and:

| Step | Value |
|---|---|
| `Create` | The `Update` operation. The tool sets the resource with it. |
| `Delete` | Empty. The API has no call. A tool removes the resource from its own state only. |

Two checks change for this shape. An `Update` that is a `PATCH` has an update mask, and an omitted field keeps the value that the API holds, so a field that is optional in the request and required in `Get` needs no declared default (`FIELD_SERVER_DEFAULT_UNDECLARED` is not reported). A `PUT` replaces the resource and clears an omitted field, so a `PUT` singleton keeps that rule. The `Create` and `Update` requests are one request, so `REQUEST_SCHEMA_REUSED` is not reported for that pair.

## A resource read from its List and written in batches

Some APIs read and write a resource only in batches. Create and Update take an array of
request items. Create answers with one result per item. No operation reads one resource by its id,
and the remove takes a body of ids. Six keys describe it. Each states a fact about the API, so a
new resource uses it as a released one does. The response of such a resource may wrap the resource or
hold other values beside it (a result per item, the paged List, the updated resources), which a new
resource of another shape may not.

| Key | Fact | Model |
|---|---|---|
| `api.batchWrite` | The Create and Update bodies are arrays of one request component that accept one item. A tool sends one item. The model reads the item wherever it reads a body, so `requestWrapper`, `updateIDInBody`, and `updateIDOutsideWrapper` apply to the item. The Update response can hold the written resource in an array beside other properties. | `Policy.BatchWrite`, `Operation.BodyItems` (`Body` names the item component), `Update.Response.Items` |
| `api.batchWrite.createResult` | Create answers with one result per request item, in request order, instead of the resource. A result holds the resource in `resource`. Its enum `status` says whether the item was created: only the `created` values mean yes, so a 200 can still mean that the item was not created. `message`, when set, is the string that says why. `matchUsername`, when set, names the string property of the result that echoes the username of the request item: a tool sends one item and reads the result that echoes the username it sent, instead of the first result. It cannot go with `api.createResponseOnlyIDProperty`. | `Policy.CreateResult`, `Create.Response.Result` |
| `api.createValues` | Properties of the Create body beside `requestWrapper` that Create always sends, with these values. They are not resource fields. Each is a scalar or an enum, and the value is not the zero value of the enum. | `Policy.CreateValues`, `Resource.CreateValues` (sorted `QueryValue`s) |
| `api.getFromList` | No operation reads one resource by its id: Get is the List. A tool pages it with `query`, optionally narrowed by `filters`, and selects the item whose `idProperty` is the id. No such item means that the resource is missing. `api.idProperty` is required. Update sends the id in its body (`updateIDInBody`), or takes it in the path of Delete, which is the Create path plus `/{id}`. Delete takes the id in its path or through `api.delete.ids`, which needs `updateIDInBody`. | `Policy.GetFromList`, `Resource.GetFromList`, `Resource.List` (Get itself), `Resource.PageParameters`, `Resource.NextPage`, `Get.Response.Items` |
| `api.getFromList.filters` | A query parameter of the List that narrows it by a resource field of the same scalar type. A filter is a hint: it can match more items, such as a partial match on a name, so the id match stays authoritative, and a tool can read again without it. | `Policy.ListFilters`, `Resource.ListFilters` |
| `api.getFromList.query` | Query parameters of the List that Get always sends, with these values, for a List that also has the resources that a remove deactivated, such as `{status: MEMBER_STATUS_ACTIVE}`. Only the items that the query selects exist. Each is a scalar or an enum parameter that accepts the value, and is neither a paging parameter nor a filter. | `Policy.GetQuery`, `Resource.GetQuery` (sorted `QueryValue`s) |
| `api.delete.operation` | The API has no DELETE. The remove is a POST on the Get path plus one segment, such as `/things/{id}/archive`, with the id path parameter of Get, no request body, and a response that is ignored. A singleton has no id: its Get has no path parameter, and the operation has none either, such as `POST /things/disable` next to `GET /things`. `api.operations.delete` can name it instead. | `Policy.DeleteOperation`, `Resource.Delete` |
| `api.delete.ids`, `api.delete.values` | The remove has no path parameter. Its body carries the id in a string array that accepts one id, and sends `values` beside it. The body requires nothing else, and the response is ignored. It can be a POST, PUT, or PATCH. `api.operations.delete` can name it instead of `api.delete.operation`. | `Policy.DeleteIDs`, `Policy.DeleteValues`, `Resource.DeleteValues` |

```yaml
api:
  requestWrapper: template
  updateIDInBody: true
  updateIDOutsideWrapper: true   # Update is [{memberId, template}]
  serverSetID: true
  idProperty: memberId
  batchWrite:
    createResult: {resource: member, status: status, created: [CREATE_MEMBER_STATUS_CREATED], message: message}
  createValues: {onboardingMode: ONBOARDING_MODE_NO_INVITE}
  getFromList:
    filters: {login: login}      # the List query parameter, and the field that it narrows by
    query: {status: MEMBER_STATUS_ACTIVE}   # a removed member is inactive, and still listed
  operations:
    create: MembersService_CreateMembers
    get: MembersService_SearchMembers
    update: MembersService_UpdateMembers
    delete: MembersService_UpdateMembersStatuses
  delete:
    ids: memberIds
    values: {status: MEMBER_STATUS_INACTIVE}
```

`sdkcheck.Names` adds the builder method that takes the array body (`CreateMemberRequest([]CreateMemberRequest)`),
the results field, the result type with its resource, status, and message fields, and the constant of
each `created` value. For `createValues` and `delete.values` it adds the body field and the enum
constant. For `getFromList` it adds the paging, filter, and `query` setters of Get, the constant of
each enum `query` value, and the next page token. Get is the List call, so there is no separate List
name. For `delete.ids` it adds the inline remove body and its string-array field. No call takes the
id in its path.

| Code | Problem |
|---|---|
| `BATCH_WRITE_BODY_NOT_ARRAY` | A write body is not an array of a component. |
| `BATCH_WRITE_ONE_ITEM_REFUSED` | A write body does not accept an array of one item. |
| `OVERRIDE_UNUSED` | `api.batchWrite` is set, and neither body is an array. |
| `CREATE_RESULT_ITEMS_NOT_FOUND` | The Create response has no array of result components. |
| `CREATE_RESULT_ITEMS_AMBIGUOUS` | The Create response has more than one array of components. |
| `CREATE_RESULT_ONE_ITEM_REFUSED` | The results array of the Create response does not accept one result. |
| `CREATE_RESULT_RESOURCE_NOT_FOUND` | The result has no `resource` property that holds the resource. |
| `CREATE_RESULT_STATUS_NOT_ENUM` | The result has no enum `status` property. |
| `CREATE_RESULT_STATUS_VALUE_INVALID` | `created` is empty, or has a value that is not a business value of the enum. |
| `CREATE_RESULT_MESSAGE_NOT_STRING` | The result has no string `message` property. |
| `CREATE_RESULT_MATCH_USERNAME_NOT_STRING` | The result has no string `matchUsername` property. |
| `CREATE_VALUE_UNKNOWN` | Create has no request wrapper, or no such property beside it. |
| `CREATE_VALUE_INSIDE_WRAPPER` | The property is the wrapper, or a field inside it. |
| `CREATE_VALUE_INVALID` | The property is not a scalar or an enum, or does not accept the value, or the value is the zero value. |
| `GET_FROM_LIST_NOT_LIST` | Get is not a List that the model can describe. The message has the List problem. |
| `GET_FROM_LIST_NOT_FULL` | The List item is not the resource component. |
| `GET_FROM_LIST_ID_PROPERTY_REQUIRED` | `api.idProperty` is not set. |
| `GET_FROM_LIST_PAGING_TYPE` | The model cannot read the type of a paging parameter or the next page token. |
| `LIST_FILTER_UNKNOWN` | The List has no such query parameter, or it is a paging parameter. |
| `LIST_FILTER_FIELD_UNKNOWN` | The resource has no such field. |
| `LIST_FILTER_TYPE_INCOMPATIBLE` | The parameter does not have the scalar type of the field. |
| `GET_QUERY_UNKNOWN` | The List has no such query parameter, or it is a paging parameter. |
| `GET_QUERY_VALUE_INVALID` | The parameter is not a scalar or an enum, or does not accept the value. |
| `DELETE_IDS_NOT_FOUND` | The remove body has no such property. |
| `DELETE_IDS_NOT_STRING_ARRAY` | The property is not an array of strings. |
| `DELETE_IDS_ONE_ITEM_REFUSED` | The array does not accept one id. |
| `DELETE_VALUE_UNKNOWN` | The remove body has no such property beside the ids. |
| `DELETE_VALUE_INVALID` | The property does not accept the value, or the value is the zero value. |
| `DELETE_BODY_REQUIRED_PROPERTY` | The remove body requires a property that has no value. |

How a tool keeps a value that Update must send back, such as a login mode that the user does not set,
is not a key here. The existing `computed` and `keepState` field lines already state that fact.

The golden contract is `model/testdata/memberthing.yaml`.

### Limits that the requests and the response do not share

A released resource whose Create, Update, and response schemas carry different limits for one
field refuses (`FIELD_TYPE_INCONSISTENT`). The `releasedLimits` field line states that the
released resource holds the field with every limit: it sends what the configuration holds and
stores what the response echoes, so it enforces no limit itself. The model then compares the
types without the limits, and the response limits leave the generated schema with it. A line
whose types already agree is `OVERRIDE_UNUSED`. Only an existing resource can carry the line.

`api.releasedLimits: true` states it once for the kind: every top-level field whose limits differ
keeps the same behavior, so an API whose request and response are different messages needs no new
line when a field gains a limit on one side. A field whose schemas agree is untouched, and a field
line still reports itself `OVERRIDE_UNUSED` when its limits agree.

| Key / code | Meaning | Where |
|---|---|---|
| `releasedLimits` (field line) | The limits of the field differ between the requests and the response, and the released resource holds them all. A released API whose owner removed the request limits the backend never enforced (the response caps the list at two) needs the line. | `Policy.ReleasedLimits`, `withoutLimits` |
| `api.releasedLimits` | The same for every top-level field of the resource whose limits differ. | `Policy.ReleasedLimitsAll` |
| `OVERRIDE_UNUSED` | The request types already carry the same limits as the response: the line does nothing. | `fieldTypeIssues` |

## Create and Update with one inline body

openapi-generator makes one Go type of two inline bodies that are the same schema, and names it after the first: the Create body. When the Update body is an inline schema without a title that renders the same as the inline Create body, the model sets `Update.BodyAsCreate`, and `sdkcheck` expects the Update builder to take the Create body type. The parsing rule groups API has such a pair: `RuleGroupsServiceUpdateRuleGroup(ctx, id).RuleGroupsServiceCreateRuleGroupRequest(body)`. A title names each body, so two titled bodies keep their own types.
