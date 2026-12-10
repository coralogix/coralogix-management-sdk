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
	"errors"
	"io"
	"strings"

	"github.com/coralogix/coralogix-management-sdk/iac/issue"
)

// Read decodes a manifest. It is strict: an unknown key, a trailing value, a missing or a
// higher formatVersion, and any problem that Check finds are errors. The error is an
// issue.Report.
func Read(data []byte) (*Manifest, error) {
	var head struct {
		FormatVersion int `json:"formatVersion"`
	}
	if err := json.Unmarshal(data, &head); err != nil {
		return nil, issue.Report{problem(CodeInvalid, "manifest", "The manifest is not valid JSON: "+err.Error(), "Write the manifest with Write.")}
	}
	if head.FormatVersion < FormatVersion || head.FormatVersion > MaxFormatVersion {
		return nil, issue.Report{problem(CodeVersionUnsupported, "formatVersion", unsupportedVersion(head.FormatVersion),
			"Write the manifest with the format version that the reader supports, or update the reader.")}
	}
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	var m Manifest
	if err := dec.Decode(&m); err != nil {
		code := CodeInvalid
		if strings.Contains(err.Error(), "unknown field") {
			code = CodeUnknownKey
		}
		return nil, issue.Report{problem(code, "manifest", "The manifest cannot be read: "+err.Error(),
			"Remove the key, or use a reader that supports the format that wrote it.")}
	}
	if _, err := dec.Token(); !errors.Is(err, io.EOF) {
		return nil, issue.Report{problem(CodeInvalid, "manifest", "The manifest has data after the first JSON value.", "Write one JSON object in the file.")}
	}
	if report := Check(&m); len(report) > 0 {
		return nil, report.Normalize()
	}
	if need, what := requiredVersion(&m); m.FormatVersion < need {
		return nil, issue.Report{problem(CodeVersionTooLow, "formatVersion",
			"The format version is "+itoa(m.FormatVersion)+", and "+what+" needs version "+itoa(need)+".",
			"Set formatVersion to "+itoa(need)+". Write does it.")}
	}
	return &m, nil
}
