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
// none. The key is an optional string property named requestId (or request_id) that only the
// Create body has: neither Update, nor the resource response, nor a property inside the request
// wrapper. It is not a field of the resource. A caller sends a new value with each Create call.
//
// The property sits at the top level of the Create body: beside the request wrapper, or among the
// fields of a body that has no wrapper.
func (p Policy) createRequestID(create, update foundOp, get *base.Schema) string {
	body := bodySchemaOrNil(p.bodyOf(create.op))
	if body == nil {
		return ""
	}
	for _, name := range requestIDNames {
		property := propertyOf(body, name)
		if property == nil || slices.Contains(body.Required, name) || !isPlainString(property) {
			continue
		}
		if propertyOf(get, name) != nil || p.hasProperty(create, name, true) || p.hasProperty(update, name, false) {
			continue
		}
		return name
	}
	return ""
}

// hasProperty reports whether the schema that the request wrapper of op holds has a property name.
// With top set it ignores a body that has no wrapper, because the whole body is then the top level.
// Without top, it also looks at the top level of the body.
func (p Policy) hasProperty(op foundOp, name string, top bool) bool {
	if op.op == nil {
		return false
	}
	raw := bodySchemaOrNil(p.bodyOf(op.op))
	// A policy can name a wrapper that this body does not have. The body is then the top level.
	if p.RequestWrapper != "" && propertyOf(raw, p.RequestWrapper) != nil {
		if propertyOf(bodySchemaOrNil(p.requestBody(op.op)), name) != nil {
			return true
		}
	}
	return !top && propertyOf(raw, name) != nil
}

// isPlainString reports whether the schema is a string with no enum.
func isPlainString(proxy *base.SchemaProxy) bool {
	s, err := schemaOf(proxy)
	return err == nil && slices.Equal(s.Type, []string{"string"}) && len(s.Enum) == 0
}
