// SPDX-License-Identifier: Apache-2.0
// Copyright Noble Factor. All rights reserved.

package inventory

import (
	"context"
	"reflect"
	"slices"
	"testing"

	"github.com/NobleFactor/devlore-cli/pkg/op"
	_ "github.com/NobleFactor/devlore-cli/pkg/op/inventory"
)

// contextFixture is a provider with a method that asks a script for a context, and one that has it from the engine.
type contextFixture struct{ op.ProviderBase }

// Ask takes a context and a name from a script.
//
// Parameters:
//   - `ctx`: the context.
//   - `name`: the name.
func (*contextFixture) Ask(ctx context.Context, name string) {}

// Greet takes a name from a script.
//
// Parameters:
//   - `activation`: the activation record, which has the run's context. The engine fills it in.
//   - `name`: the name.
func (*contextFixture) Greet(activation *op.ActivationRecord, name string) {}

// contextAlias is another name for a context.
type contextAlias = context.Context

// contextPair embeds two contexts. Go doesn't take it for a context itself, because the methods of the two clash.
type contextPair struct {
	context.Context
	ContextSession
}

// ContextSession is an interface that embeds a context.
type ContextSession interface{ context.Context }

// nestedNames is a type that holds itself.
type nestedNames map[string]nestedNames

// region HELPER FUNCTIONS

// contextParameters lists the methods of a receiver that ask a script for a context.Context.
//
// Parameters:
//   - `receiver`: the receiver, as the engine announces it.
//
// Returns:
//   - `[]string`: each method's name, once for each such parameter.
//   - `int`: how many parameters the methods have, without the activation record.
func contextParameters(receiver op.ReceiverType) (asking []string, checked int) {

	for method := range receiver.Methods() {
		for _, parameter := range method.Parameters() {
			checked++
			if takesContext(parameter.Type) {
				asking = append(asking, method.Name())
			}
		}
	}
	return asking, checked
}

// takesContext reports whether a parameter of this type needs a context.Context from its caller.
//
// Parameters:
//   - `goType`: the parameter's type.
//
// Returns:
//   - `bool`: true for a context, for what holds one, such as a pointer or a map, and for a struct that embeds one.
func takesContext(goType reflect.Type) bool {

	contextType := reflect.TypeFor[context.Context]()
	open, seen := []reflect.Type{goType}, map[reflect.Type]bool{}
	for len(open) > 0 {
		next := open[0]
		open = open[1:]
		if seen[next] {
			continue // The type holds itself.
		}
		seen[next] = true

		if next.Implements(contextType) {
			return true
		}
		switch next.Kind() {
		case reflect.Map:
			open = append(open, next.Key(), next.Elem())
		case reflect.Array, reflect.Chan, reflect.Pointer, reflect.Slice:
			open = append(open, next.Elem())
		case reflect.Struct:
			for field := range next.Fields() {
				if field.Anonymous {
					open = append(open, field.Type)
				}
			}
		}
	}
	return false
}

// endregion

// --- Announced methods ---

// TestAnnouncedMethods_TakeNoContext asserts that no provider's method asks a script for a context.Context.
//
// star's generator refuses such a method too. It reads the names in a provider's own folder, so an alias from another
// package gets past it. A Go type is the same under every name.
func TestAnnouncedMethods_TakeNoContext(t *testing.T) {

	total := 0
	for _, receiver := range op.SnapshotReceiverTypes() {
		asking, checked := contextParameters(receiver)
		total += checked
		for _, method := range asking {
			t.Errorf("%s.%s asks a script for a context.Context: take *op.ActivationRecord first, which has one",
				receiver.Name(), method)
		}
	}

	if total == 0 {
		t.Fatal("no announced method has a parameter: the inventories are empty")
	}
}

// --- contextParameters ---

// TestContextParameters_ListsAskingMethods asserts that the check looks at each parameter that a script gives.
func TestContextParameters_ListsAskingMethods(t *testing.T) {

	receiver, err := op.NewReceiverType(reflect.TypeFor[*contextFixture](), nil)
	if err != nil {
		t.Fatal(err)
	}

	if asking, checked := contextParameters(receiver); !slices.Equal(asking, []string{"Ask"}) || checked != 3 {
		t.Errorf("%v of the methods with %d parameters ask a script for a context, want Ask, and 3", asking, checked)
	}
}

// --- takesContext ---

// TestTakesContext_FindsEachContext asserts that the check knows each kind of type that needs a context, and no other.
func TestTakesContext_FindsEachContext(t *testing.T) {

	for name, c := range map[string]struct {
		goType reflect.Type
		want   bool
	}{
		"alias":                    {reflect.TypeFor[contextAlias](), true},
		"channel":                  {reflect.TypeFor[<-chan context.Context](), true},
		"containers in containers": {reflect.TypeFor[map[string][2]map[int][]*context.Context](), true},
		"context":                  {reflect.TypeFor[context.Context](), true},
		"interface that embeds it": {reflect.TypeFor[ContextSession](), true},
		"map key":                  {reflect.TypeFor[map[context.Context]string](), true},
		"map value":                {reflect.TypeFor[map[string]context.Context](), true},
		"struct that embeds it":    {reflect.TypeFor[struct{ context.Context }](), true},
		"struct that embeds two":   {reflect.TypeFor[contextPair](), true},

		"field of a struct":       {reflect.TypeFor[struct{ Parent context.Context }](), false},
		"parameter of a function": {reflect.TypeFor[func(ctx context.Context) error](), false},
		"text":                    {reflect.TypeFor[string](), false},
		"type that holds itself":  {reflect.TypeFor[nestedNames](), false},
	} {
		if got := takesContext(c.goType); got != c.want {
			t.Errorf("%s: takesContext(%s) is %t, want %t", name, c.goType, got, c.want)
		}
	}
}
