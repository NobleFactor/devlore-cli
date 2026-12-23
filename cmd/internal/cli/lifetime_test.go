// SPDX-License-Identifier: Apache-2.0
// Copyright Noble Factor. All rights reserved.

package cli

import (
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/NobleFactor/devlore-cli/pkg/op"
)

// TestLifetime_NoCurrentIsNotFound pins the never-deployed answer: a store with no lifetimes has no current one,
// and the error is os.ErrNotExist so callers can tell it from a broken store.
func TestLifetime_NoCurrentIsNotFound(t *testing.T) {

	t.Setenv("XDG_STATE_HOME", t.TempDir())

	if _, err := CurrentLifetime(); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("CurrentLifetime on an empty store: err = %v, want os.ErrNotExist", err)
	}
}

// TestLifetime_RoundTrip pins the document: runs append in order, the document reloads intact by id, and
// `current` names it from its first run.
func TestLifetime_RoundTrip(t *testing.T) {

	t.Setenv("XDG_STATE_HOME", t.TempDir())

	lifetime := NextLifetime(nil)
	if lifetime.State != LifetimeCurrent || lifetime.ID == "" || len(lifetime.Runs) != 0 {
		t.Fatalf("NextLifetime = %+v, want current, an id, no runs", lifetime)
	}
	if _, err := CurrentLifetime(); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("a minted lifetime reached the store before its first run: err = %v", err)
	}

	first := LifetimeRun{Operation: RunOperationDeploy, GraphChecksum: "sha256:aa11", TraceFile: "a.yaml"}
	second := LifetimeRun{Operation: RunOperationDeploy, GraphChecksum: "sha256:bb22", TraceFile: "b.yaml"}
	for _, run := range []LifetimeRun{first, second} {
		if err := lifetime.AppendRun(run); err != nil {
			t.Fatalf("AppendRun(%s): %v", run.GraphChecksum, err)
		}
	}

	current, err := CurrentLifetime()
	if err != nil {
		t.Fatalf("CurrentLifetime: %v", err)
	}
	if current.ID != lifetime.ID || current.State != LifetimeCurrent || !current.Closed.IsZero() {
		t.Errorf("current = %+v, want %s, current, not closed", current, lifetime.ID)
	}
	if len(current.Runs) != 2 || current.Runs[0].GraphChecksum != "sha256:aa11" || current.Runs[1].TraceFile != "b.yaml" {
		t.Errorf("runs = %+v, want the two appended, in order", current.Runs)
	}
	if current.Runs[0].At.IsZero() {
		t.Error("a run's At was not stamped")
	}

	loaded, err := LoadLifetime(lifetime.ID)
	if err != nil {
		t.Fatalf("LoadLifetime: %v", err)
	}
	if loaded.ID != current.ID || len(loaded.Runs) != len(current.Runs) {
		t.Errorf("LoadLifetime = %+v, want what CurrentLifetime returned", loaded)
	}
}

// TestLifetime_DeployReplacesTheCurrent pins the replacement: a later lifetime's first run makes it current and
// marks the previous one replaced, closed now, its runs kept; the previous one then refuses runs.
func TestLifetime_DeployReplacesTheCurrent(t *testing.T) {

	t.Setenv("XDG_STATE_HOME", t.TempDir())

	older := NextLifetime(nil)
	deploy := LifetimeRun{Operation: RunOperationDeploy, GraphChecksum: "sha256:aa11", TraceFile: "a.yaml"}
	upgrade := LifetimeRun{Operation: RunOperationUpgrade, GraphChecksum: "sha256:aa11", TraceFile: "b.yaml"}
	for _, run := range []LifetimeRun{deploy, upgrade} {
		if err := older.AppendRun(run); err != nil {
			t.Fatalf("older.AppendRun(%s): %v", run.Operation, err)
		}
	}

	newer := NextLifetime(nil)
	before := time.Now().UTC()
	third := LifetimeRun{Operation: RunOperationDeploy, GraphChecksum: "sha256:cc33", TraceFile: "c.yaml"}
	if err := newer.AppendRun(third); err != nil {
		t.Fatalf("newer.AppendRun: %v", err)
	}

	current, err := CurrentLifetime()
	if err != nil {
		t.Fatalf("CurrentLifetime: %v", err)
	}
	if current.ID != newer.ID {
		t.Fatalf("current = %s, want the newer %s", current.ID, newer.ID)
	}

	replaced, err := LoadLifetime(older.ID)
	if err != nil {
		t.Fatalf("LoadLifetime(older): %v", err)
	}
	if replaced.State != LifetimeReplaced || replaced.Closed.Before(before) {
		t.Errorf("older = {state %s, closed %v}, want replaced, closed at or after %v",
			replaced.State, replaced.Closed, before)
	}
	if len(replaced.Runs) != 2 {
		t.Errorf("older kept %d runs, want its 2 (history is kept; pruning deletes)", len(replaced.Runs))
	}

	if err := replaced.AppendRun(upgrade); err == nil {
		t.Error("a replaced lifetime accepted a run; want a refusal")
	}
}

// TestLifetime_NoTornDocument pins the atomic write: no `.tmp` sibling survives a save, and the directory holds
// exactly the document and `current`.
func TestLifetime_NoTornDocument(t *testing.T) {

	t.Setenv("XDG_STATE_HOME", t.TempDir())

	lifetime := NextLifetime(nil)
	run := LifetimeRun{Operation: RunOperationDeploy, GraphChecksum: "sha256:aa11", TraceFile: "a.yaml"}
	if err := lifetime.AppendRun(run); err != nil {
		t.Fatalf("AppendRun: %v", err)
	}

	entries, err := os.ReadDir(LifetimesDir())
	if err != nil {
		t.Fatalf("ReadDir: %v", err)
	}
	for _, entry := range entries {
		if strings.HasSuffix(entry.Name(), ".tmp") {
			t.Errorf("temporary file survived: %s", entry.Name())
		}
	}
	if len(entries) != 2 {
		t.Errorf("lifetimes dir holds %d entries, want 2 (the document and current)", len(entries))
	}
}

// TestRequireCurrentLifetime_NotFoundIs66 pins the coded refusal: an operation that writes into the current
// deployment, with none, exits ExitNoInput -- the same code reconcile gives on a machine never deployed.
func TestRequireCurrentLifetime_NotFoundIs66(t *testing.T) {

	t.Setenv("XDG_STATE_HOME", t.TempDir())

	_, err := RequireCurrentLifetime(RunOperationUpgrade)
	if err == nil {
		t.Fatal("RequireCurrentLifetime with no lifetime = nil error, want not-found")
	}
	if code := ExitCode(err); code != ExitNoInput {
		t.Errorf("ExitCode = %d, want %d (EX_NOINPUT)", code, ExitNoInput)
	}
	if !strings.Contains(err.Error(), RunOperationUpgrade) {
		t.Errorf("error %q does not name the operation", err)
	}

	lifetime := NextLifetime(nil)
	deployed := LifetimeRun{Operation: RunOperationDeploy, GraphChecksum: "sha256:aa11", TraceFile: "a.yaml"}
	if err := lifetime.AppendRun(deployed); err != nil {
		t.Fatalf("AppendRun: %v", err)
	}
	found, err := RequireCurrentLifetime(RunOperationUpgrade)
	if err != nil || found.ID != lifetime.ID {
		t.Errorf("RequireCurrentLifetime after a deploy = (%v, %v), want the current lifetime", found, err)
	}
}

// TestWriteLifetimeTrace_RecordsTheRun pins the seam every writer uses: the trace lands in the store and the
// lifetime names it by graph checksum and trace file, so the fold can find it.
func TestWriteLifetimeTrace_RecordsTheRun(t *testing.T) {

	t.Setenv("XDG_STATE_HOME", t.TempDir())

	const checksum = "sha256:5eaf00d5eaf00d5eaf00d5eaf00d5eaf00d5eaf00d5eaf00d5eaf00d5eaf00d5"
	lifetime := NextLifetime(nil)

	path, err := WriteLifetimeTrace(lifetime, RunOperationDeploy, "Home", &op.Trace{GraphChecksum: checksum})
	if err != nil {
		t.Fatalf("WriteLifetimeTrace: %v", err)
	}
	if _, err := os.Stat(path); err != nil {
		t.Fatalf("the trace is not at %s: %v", path, err)
	}

	current, err := CurrentLifetime()
	if err != nil {
		t.Fatalf("CurrentLifetime: %v", err)
	}
	if len(current.Runs) != 1 {
		t.Fatalf("runs = %+v, want the one written", current.Runs)
	}
	run := current.Runs[0]
	if run.Operation != RunOperationDeploy || run.GraphChecksum != checksum || run.TraceFile != filepath.Base(path) {
		t.Errorf("run = %+v, want deploy, %s, %s", run, checksum, filepath.Base(path))
	}
	if run.Scope != "Home" {
		t.Errorf("the run records the scope %q, want Home", run.Scope)
	}
	if filepath.Join(TracesDir(), safeChecksum(checksum), run.TraceFile) != path {
		t.Errorf("the lifetime's run does not locate the trace: %s", path)
	}
}

// TestNextLifetime_RefersToTheRunsItKeeps proves that a deploy's lifetime starts from the runs it keeps, and no others.
func TestNextLifetime_RefersToTheRunsItKeeps(t *testing.T) {

	deployed := LifetimeRun{
		Operation: RunOperationDeploy, Scope: "Home", GraphChecksum: "sha256:aa11", TraceFile: "a.yaml",
	}
	adopted := LifetimeRun{
		Operation: RunOperationAdopt, Scope: "Home", GraphChecksum: "sha256:bb22", TraceFile: "b.yaml",
	}
	current := &Lifetime{ID: "current", State: LifetimeCurrent, Runs: []LifetimeRun{deployed, adopted}}

	if next := NextLifetime(current); len(next.Runs) != 0 {
		t.Errorf("a deploy that keeps nothing refers to %+v, want no previous run", next.Runs)
	}

	adopted.Targets = []string{"/home/.vimrc"}
	next := NextLifetime(current, adopted)
	if want := []LifetimeRun{adopted}; !reflect.DeepEqual(next.Runs, want) {
		t.Errorf("runs = %+v, want %+v", next.Runs, want)
	}
	if next.ID == current.ID || next.State != LifetimeCurrent {
		t.Errorf("next = {id %s, state %s}, want a new current lifetime", next.ID, next.State)
	}
}

// TestWriteLifetimeTrace_AFailedScopeKeepsItsPreviousRuns proves what a lifetime holds when one scope fails.
//
// The failed scope keeps its previous runs whole, in write order, ahead of the failed one, though the deploy meant to
// take one file alone from its adoption. A scope that succeeds holds its new run alone. The lifetime still replaces the
// current one.
func TestWriteLifetimeTrace_AFailedScopeKeepsItsPreviousRuns(t *testing.T) {

	t.Setenv("XDG_STATE_HOME", t.TempDir())

	current := NextLifetime(nil)
	for _, run := range []LifetimeRun{
		{Operation: RunOperationDeploy, Scope: "System", GraphChecksum: "sha256:aa11", TraceFile: "a.yaml"},
		{Operation: RunOperationDeploy, Scope: "Home", GraphChecksum: "sha256:bb22", TraceFile: "b.yaml"},
		{Operation: RunOperationAdopt, Scope: "Home", GraphChecksum: "sha256:cc33", TraceFile: "c.yaml"},
	} {
		if err := current.AppendRun(run); err != nil {
			t.Fatalf("AppendRun(%s): %v", run.GraphChecksum, err)
		}
	}

	const succeeded = "sha256:5eaf00d5eaf00d5eaf00d5eaf00d5eaf00d5eaf00d5eaf00d5eaf00d5eaf00d5"
	const failed = "sha256:fa11edfa11edfa11edfa11edfa11edfa11edfa11edfa11edfa11edfa11edfa11"
	failure := &op.Trace{GraphChecksum: failed, RunStatus: op.RunStatus{Condition: op.ConditionExecutionFailed}}

	kept := current.Runs[2]
	kept.Targets = []string{"/home/.vimrc"}
	next := NextLifetime(current, kept)
	if _, err := WriteLifetimeTrace(next, RunOperationDeploy, "System", &op.Trace{GraphChecksum: succeeded}); err != nil {
		t.Fatalf("WriteLifetimeTrace(System): %v", err)
	}
	if _, err := WriteLifetimeTrace(next, RunOperationDeploy, "Home", failure); err != nil {
		t.Fatalf("WriteLifetimeTrace(Home): %v", err)
	}

	loaded, err := CurrentLifetime()
	if err != nil {
		t.Fatalf("CurrentLifetime: %v", err)
	}
	if loaded.ID != next.ID {
		t.Errorf("current = %s, want the deploy's lifetime %s", loaded.ID, next.ID)
	}
	var checksums []string
	for _, run := range loaded.Runs {
		checksums = append(checksums, run.GraphChecksum)
		if len(run.Targets) > 0 {
			t.Errorf("the lifetime takes %v alone from run %s, want the whole run", run.Targets, run.GraphChecksum)
		}
	}
	if want := []string{"sha256:bb22", "sha256:cc33", succeeded, failed}; !slices.Equal(checksums, want) {
		t.Errorf("runs = %v, want Home's previous runs in write order, System's new run, then the failed one: %v",
			checksums, want)
	}
}
