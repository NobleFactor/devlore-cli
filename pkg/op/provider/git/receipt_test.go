// SPDX-License-Identifier: Apache-2.0
// Copyright Noble Factor. All rights reserved.

package git

import (
	"encoding/json"
	"path/filepath"
	"testing"

	"gopkg.in/yaml.v3"

	"github.com/NobleFactor/devlore-cli/pkg/op"
)

// TestReceipt_RestoreEncoded_JSONandYAML proves the recovery-stack decode path (op.reconstructReceipt ->
// Receipt.RestoreEncoded) reconstructs a git receipt's Resource from a trace stored in either document format — the
// coverage step 44 adds (git receipts were previously behind, decoding only via the stack-unused UnmarshalJSON).
func TestReceipt_RestoreEncoded_JSONandYAML(t *testing.T) {
	for _, format := range []string{"json", "yaml"} {
		t.Run(format, func(t *testing.T) {
			// The root anchors at the temp directory, never the Unix literal "/" (#392).
			tmp := t.TempDir()
			runtimeEnvironment := testEnvironment(t, tmp)
			resource, err := DiscoverResource(runtimeEnvironment, filepath.Join(tmp, "repo"))
			if err != nil {
				t.Fatalf("DiscoverResource: %v", err)
			}

			base, fields := marshalThenDecodeReceipt(t, format, NewReceipt(resource))

			reloaded := &Receipt{}
			if err := reloaded.RestoreEncoded(runtimeEnvironment, base, fields); err != nil {
				t.Fatalf("RestoreEncoded(%s): %v", format, err)
			}
			if got := reloaded.Resource(); got == nil || got.URI() != resource.URI() {
				t.Errorf("restored resource URI = %v, want %q", got, resource.URI())
			}
		})
	}
}

// marshalThenDecodeReceipt marshals a receipt, then decodes it into what the recovery stack hands RestoreEncoded.
//
// It proves that RestoreEncoded consumes values from either codec identically.
//
// Parameters:
//   - `t`: the test harness.
//   - `format`: the codec, `json` or `yaml`.
//   - `receipt`: the receipt.
//
// Returns:
//   - `base`: the part that every receipt has.
//   - `fields`: all of its fields, by name.
func marshalThenDecodeReceipt(t *testing.T, format string, receipt any) (base op.ReceiptData, fields map[string]any) {

	t.Helper()

	var data []byte
	var err error
	fields = map[string]any{}

	switch format {
	case "json":
		if data, err = json.Marshal(receipt); err != nil {
			t.Fatalf("json.Marshal: %v", err)
		}
		if err = json.Unmarshal(data, &base); err != nil {
			t.Fatalf("json.Unmarshal base: %v", err)
		}
		if err = json.Unmarshal(data, &fields); err != nil {
			t.Fatalf("json.Unmarshal fields: %v", err)
		}
	case "yaml":
		if data, err = yaml.Marshal(receipt); err != nil {
			t.Fatalf("yaml.Marshal: %v", err)
		}
		if err = yaml.Unmarshal(data, &base); err != nil {
			t.Fatalf("yaml.Unmarshal base: %v", err)
		}
		if err = yaml.Unmarshal(data, &fields); err != nil {
			t.Fatalf("yaml.Unmarshal fields: %v", err)
		}
	}

	return base, fields
}
