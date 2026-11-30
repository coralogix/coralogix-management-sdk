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
	"slices"

	"github.com/pb33f/libopenapi/datamodel/high/base"
)

// requestIDNames are the names of the property that makes a Create call idempotent (AIP-155).
var requestIDNames = []string{"requestId", "request_id"}

// createRequestID returns the name of the idempotency key of the Create body, or "" when it has
// none. The key is an optional plain string named requestId (or request_id) at the top level of the
// Create body: beside the request wrapper, or among the fields of a body that has no wrapper. The
// Update body and the resource response do not have it at their top level, and it is not readOnly.
// It is not a field of the resource. A caller sends a new value with each Create call.
//
// Only the top level counts. The key never lives inside the resource, so a requestId inside a wrapper
// is a field of the resource, and Build refuses it when the response does not have it. A create-only
// optional string with this name and another meaning is the key too: name it differently.
func (p Policy) createRequestID(create, update foundOp, get *base.Schema) string {
	body := bodySchemaOrNil(p.bodyOf(create.op))
	if body == nil {
		return ""
	}
	var updateBody *base.Schema
	if update.op != nil {
		updateBody = bodySchemaOrNil(p.bodyOf(update.op))
	}
	for _, name := range requestIDNames {
		property := propertyOf(body, name)
		if property == nil || slices.Contains(body.Required, name) || !isPlainString(property) {
			continue
		}
		if propertyOf(get, name) != nil || propertyOf(updateBody, name) != nil {
			continue
		}
		return name
	}
	return ""
}

// isPlainString reports whether the schema is a writable string with no enum. A property that wraps
// the string in allOf is no plain string.
func isPlainString(proxy *base.SchemaProxy) bool {
	s, err := schemaOf(proxy)
	if err != nil || (s.ReadOnly != nil && *s.ReadOnly) {
		return false
	}
	return slices.Equal(s.Type, []string{"string"}) && len(s.Enum) == 0
}
