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
	"slices"
	"strings"

	v3 "github.com/pb33f/libopenapi/datamodel/high/v3"
)

// discoverOperations finds the operations of each lifecycle step. It searches for the operationId
// suffix _<Role><Name> first. When that search does not resolve the resource, it adds a service
// fallback for each step that has no match and no explicit operationId (see serviceOperations).
//
// The suffix search resolves the resource when every step has exactly one match, or when the
// matches make an always-exists singleton. The fallback never runs for such a resource, so it
// cannot change a result that the suffix search already gives.
//
// In both searches, a deprecated operation gives way to the one operation of the step that is not
// deprecated (see preferCurrent).
//
// hints holds, for a step that has no match, a sentence that tells the fallback found none.
func discoverOperations(doc *v3.Document, name string, explicit map[verb]string, p Policy) (candidates map[verb][]foundOp, hints map[verb]string) {
	candidates = map[verb][]foundOp{}
	for _, role := range verbs {
		candidates[role] = preferCurrent(matchingOperations(doc, name, role, explicit[role]))
	}
	if suffixResolved(candidates, explicit, p) {
		return candidates, nil
	}
	hints = map[verb]string{}
	// Get comes first: Create and Delete also match on the path of Get.
	for _, role := range []verb{opGet, opUpdate, opCreate, opDelete} {
		if len(candidates[role]) != 0 || explicit[role] != "" {
			continue
		}
		var getPath string
		if len(candidates[opGet]) == 1 && (role == opCreate || role == opDelete) {
			getPath = candidates[opGet][0].path
		}
		matches := serviceOperations(doc, name, role, getPath, p)
		if len(matches) == 0 {
			hints[role] = fallbackHint(name, role)
			continue
		}
		// Several matches stay as candidates, so the step is ambiguous. An empty step could
		// make an always-exists singleton (see impliedCandidates) and hide the ambiguity.
		candidates[role] = preferCurrent(matches)
	}
	return candidates, hints
}

// preferCurrent returns the one operation that is not deprecated when several operations match
// one step and exactly one of them is not deprecated. An API that moves its Update from a PUT to a
// PATCH keeps the PUT, deprecated, next to the new PATCH:
//
//	ThingsService_ReplaceThing  PUT    /v1/things        deprecated: true
//	ThingsService_UpdateThing   PATCH  /v1/things/{id}                     -> Update
//
// Otherwise it returns candidates unchanged. Two operations that are not deprecated stay ambiguous,
// and so do two deprecated ones. One deprecated operation alone still matches: it is the only call
// that the API has for the step.
func preferCurrent(candidates []foundOp) []foundOp {
	if len(candidates) < 2 {
		return candidates
	}
	var current []foundOp
	for _, candidate := range candidates {
		if candidate.op.Deprecated == nil || !*candidate.op.Deprecated {
			current = append(current, candidate)
		}
	}
	if len(current) == 1 {
		return current
	}
	return candidates
}

func suffixResolved(candidates map[verb][]foundOp, explicit map[verb]string, p Policy) bool {
	if impliedCandidates(candidates, explicit, p) {
		return true
	}
	for _, role := range verbs {
		if len(candidates[role]) != 1 {
			return false
		}
	}
	return true
}

// serviceOperations returns the operations of a service whose operationId is
// <Service>_<Role><anything> and whose success response is the component name. The service is the
// operationId prefix before the first "_". Update also takes the prefix Replace, as the suffix
// search does.
//
// A Create or Delete does not always return the component: a Delete often returns an empty body.
// So when getPath is not empty, an operation on that path matches without the response check.
// Without it, a singleton with a Delete would look like one that has no Delete (see
// impliedCandidates).
func serviceOperations(doc *v3.Document, name string, role verb, getPath string, p Policy) []foundOp {
	prefixes := []string{string(role)}
	if role == opUpdate {
		prefixes = append(prefixes, string(opReplace))
	}
	var matches []foundOp
	for path, item := range doc.Paths.PathItems.FromOldest() {
		for method, operation := range item.GetOperations().FromOldest() {
			_, action, ok := strings.Cut(operation.OperationId, "_")
			if !ok || !slices.ContainsFunc(prefixes, func(prefix string) bool { return strings.HasPrefix(action, prefix) }) {
				continue
			}
			if p.responseResourceProxy(operation, name) == nil && (getPath == "" || path != getPath) {
				continue
			}
			matches = append(matches, foundOp{path: path, method: strings.ToUpper(method), item: item, op: operation})
		}
	}
	return matches
}

func fallbackHint(name string, role verb) string {
	return fmt.Sprintf("Discovery also looked for <Service>_%s<anything> operations that return %s, and found none.", role, name)
}

// hintSentence is the hint as a sentence to add after an error message, or "".
func hintSentence(hint string) string {
	if hint == "" {
		return ""
	}
	return ". " + hint
}
