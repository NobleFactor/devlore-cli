// SPDX-License-Identifier: Apache-2.0
// Copyright Noble Factor. All rights reserved.

package inventory

import (
	"context"
	"reflect"
	"testing"

	"github.com/NobleFactor/devlore-cli/pkg/op"
	_ "github.com/NobleFactor/devlore-cli/pkg/op/inventory"
)

// region HELPER FUNCTIONS

// takesContext reports whether a parameter of this type needs a context.Context from its caller.
//
// Parameters:
//   - `goType`: the parameter's type.
//
// Returns:
//   - `bool`: true for a context, and for a pointer, a list, a map or a channel of them.
func takesContext(goType reflect.Type) bool {

	contextType := reflect.TypeFor[context.Context]()
	switch goType.Kind() {
	case reflect.Array, reflect.Chan, reflect.Map, reflect.Pointer, reflect.Slice:
		return goType.Implements(contextType) || goType.Elem().Implements(contextType)
	default:
		return goType.Implements(contextType)
	}
}

// endregion

// --- Announced methods ---

// TestAnnouncedMethods_TakeNoContext asserts that no provider's method asks a script for a context.Context.
//
// star's generator refuses such a method too. It reads the names in a provider's own package, so an alias from another
// package gets past it. A Go type is the same under every name.
func TestAnnouncedMethods_TakeNoContext(t *testing.T) {

	checked := 0
	for _, receiver := range op.SnapshotReceiverTypes() {
		for method := range receiver.Methods() {
			for _, parameter := range method.Parameters() {
				checked++
				if takesContext(parameter.Type) {
					t.Errorf("%s.%s asks a script for %s, a %s: take *op.ActivationRecord first, which has the context",
						receiver.Name(), method.Name(), parameter.Name, parameter.Type)
				}
			}
		}
	}

	if checked == 0 {
		t.Fatal("no announced method has a parameter: the inventories are empty")
	}
}
