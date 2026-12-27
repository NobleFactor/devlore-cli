// SPDX-License-Identifier: Apache-2.0
// Copyright Noble Factor. All rights reserved.

package status

import (
	"strings"
	"testing"

	"github.com/NobleFactor/devlore-cli/pkg/sink"
)

// terminal is a [sink.Sink] that says it is a terminal, so that a test sees the color that a terminal gets.
type terminal struct{ sink.Sink }

// IsTTY says that this is a terminal.
//
// Returns:
//   - `bool`: true.
func (terminal) IsTTY() bool { return true }

// --- NO_COLOR ---

// TestNarrator_NoColorAnyValue pins `NO_COLOR` to no-color.org's rule, as the console's test does.
//
// Any value that isn't empty turns color off, and an empty one leaves it on.
func TestNarrator_NoColorAnyValue(t *testing.T) {

	for _, testCase := range []struct {
		value string
		color bool
	}{
		{"", true},
		{"1", false},
		{"yes", false},
	} {
		t.Setenv("NO_COLOR", testCase.value)

		s, buffer := sink.Capture()
		NewNarrator("writ", terminal{s}).Note("linked")

		got := buffer.String()
		if colored := strings.Contains(got, "\033["); colored != testCase.color {
			t.Errorf("NO_COLOR=%q: colored = %v, want %v: %q", testCase.value, colored, testCase.color, got)
		}
		if !strings.Contains(got, "linked") {
			t.Errorf("NO_COLOR=%q: the message lost its text: %q", testCase.value, got)
		}
	}
}

// --- Write ---

// TestNarrator_WriteIsUnaltered pins that Write puts the bytes on the sink exactly as given: no program prefix, no
// symbol, no newline.
func TestNarrator_WriteIsUnaltered(t *testing.T) {

	s, buffer := sink.Capture()
	narrator := NewNarrator("writ", s)

	if n, err := narrator.Write([]byte("10%\r50%")); err != nil || n != 7 {
		t.Fatalf("Write = %d, %v", n, err)
	}
	if got := buffer.String(); got != "10%\r50%" {
		t.Errorf("sink received %q", got)
	}
}

// TestNarrator_WriteUnderSilent pins that a Narrator over Discard, which is what --silent installs, writes nothing.
func TestNarrator_WriteUnderSilent(t *testing.T) {

	narrator := NewNarrator("writ", sink.Discard())
	if n, err := narrator.Write([]byte("anything")); err != nil || n != 8 {
		t.Errorf("Write = %d, %v", n, err)
	}
}
