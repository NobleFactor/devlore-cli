// SPDX-License-Identifier: Apache-2.0
// Copyright Noble Factor. All rights reserved.

package cli

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/google/uuid"
	"gopkg.in/yaml.v3"

	"github.com/NobleFactor/devlore-cli/pkg/fsroot"
	"github.com/NobleFactor/devlore-cli/pkg/iox"
	"github.com/NobleFactor/devlore-cli/pkg/op"
)

// A lifetime is one `writ deploy` invocation, across every scope it ran, together with the upgrades,
// reconciliations and adoptions that follow it, until a later deploy replaces it or a decommission ends it
// (ruled 2026-09-22 and 2026-09-23; devlore-cli#913, #922). The record a deployment leaves is the fold of the
// current lifetime and nothing else: the entries its deploy carried from the record it replaced, then its runs.
// Deploy replaces the record and removes what it no longer plans, upgrade updates it, decommission removes it,
// reconcile restores the system to it. An entry leaves the record when a run removes its file, or when the next deploy
// finds the file changed or gone (#960).
//
// The lifetime is a document of its own under [LifetimesDir], `<id>.yaml`, and `current` names the current one.
// The run index stays a detection hint; the lifetime document is the truth about membership, so a trace on disk
// that no lifetime names belongs to none. A store with no `lifetimes/` directory has no current lifetime, which
// is the not-found `writ reconcile` answers on a machine never deployed.

// LifetimeCurrent, LifetimeReplaced and LifetimeEnded are the states a lifetime passes through: current from the
// first run it records; replaced when a later deploy records its first run; ended when a decommission ends it.
const (
	LifetimeCurrent  = "current"
	LifetimeReplaced = "replaced"
	LifetimeEnded    = "ended"
)

// RunOperationDeploy, RunOperationUpgrade, RunOperationReconcile, RunOperationAdopt and RunOperationDecommission
// name the operation that wrote a lifetime's run. Deploy opens a lifetime; the others write into the current one.
const (
	RunOperationDeploy       = "deploy"
	RunOperationUpgrade      = "upgrade"
	RunOperationReconcile    = "reconcile"
	RunOperationAdopt        = "adopt"
	RunOperationDecommission = "decommission"
)

// lifetimesDirname is the lifetimes directory's name under the store root, and currentFilename the name of the
// file that holds the current lifetime's id -- a plain file, not a symlink, so the current pointer needs no link
// privilege on Windows.
const (
	lifetimesDirname = "lifetimes"
	currentFilename  = "current"
)

// LifetimeRun is one run a lifetime owns: the trace of one scope's graph, written by one operation.
type LifetimeRun struct {

	// At is the UTC moment the trace was written.
	At time.Time `json:"at" yaml:"at"`

	// Operation is the lifecycle operation that wrote the run: one of the RunOperation* constants.
	Operation string `json:"operation" yaml:"operation"`

	// GraphChecksum is the run's graph identity, the join key into [GraphsDir] and [TracesDir].
	GraphChecksum string `json:"graph_checksum" yaml:"graph_checksum"`

	// TraceFile is the trace's filename within its per-graph traces subdirectory.
	TraceFile string `json:"trace_file" yaml:"trace_file"`
}

// RecordEntry is one entry of the record: the deployed state of one absolute target path.
type RecordEntry struct {

	// Target is the absolute target path — the fold key.
	Target string `json:"target" yaml:"target"`

	// Source is the absolute source path the target was deployed from.
	Source string `json:"source" yaml:"source"`

	// Action is the target-producing action name (e.g. "file.link", "file.write_text").
	Action string `json:"action" yaml:"action"`

	// Scope is the graph origin's scope ("System" / "Home", or "" for unscoped runs).
	Scope string `json:"scope,omitempty" yaml:"scope,omitempty"`

	// Project is the owning project recorded at plan time.
	Project string `json:"project,omitempty" yaml:"project,omitempty"`

	// Layer is the contributing layer recorded at plan time, or "" in single-source mode.
	Layer string `json:"layer,omitempty" yaml:"layer,omitempty"`

	// TargetRoot is the scope's target root from the run's origin annotations (e.g. $HOME for home) — the
	// confinement root and prune boundary for removal consumers.
	TargetRoot string `json:"target_root" yaml:"target_root"`

	// RecordedEtag is the target's cheap change-detection token captured in the run's ledger snapshot
	// (phase-8 step 48), or "" for runs traced before the capture existed.
	RecordedEtag string `json:"recorded_etag,omitempty" yaml:"recorded_etag,omitempty"`

	// RecordedDigest is the target's as-deployed content identity ("<algo>:<hex>") captured in the run's
	// ledger snapshot (phase-8 step 48) — what drift attribution compares against; "" for pre-capture runs.
	RecordedDigest string `json:"recorded_digest,omitempty" yaml:"recorded_digest,omitempty"`

	// RecordedSourceDigest is the SOURCE file's content identity from the same snapshot, when the run
	// cataloged the source (encrypted chains use it: the encrypted source's bytes are hashable without
	// decrypting); "" when the source was not cataloged or the run predates the capture.
	RecordedSourceDigest string `json:"recorded_source_digest,omitempty" yaml:"recorded_source_digest,omitempty"`

	// GraphChecksum identifies the graph whose run last touched this target.
	GraphChecksum string `json:"graph_checksum" yaml:"graph_checksum"`

	// At is the trace timestamp of the run that last touched this target.
	At time.Time `json:"at" yaml:"at"`
}

// Lifetime is the document of one lifetime.
type Lifetime struct {

	// ID is the lifetime's UUIDv7, minted by the deploy invocation that opened it; its leading 48 bits are the
	// moment it was minted.
	ID string `json:"id" yaml:"id"`

	// Opened is the UTC moment the lifetime was minted.
	Opened time.Time `json:"opened" yaml:"opened"`

	// Closed is the UTC moment the lifetime stopped being current: replaced or ended. Zero while current.
	Closed time.Time `json:"closed,omitzero" yaml:"closed,omitempty"`

	// State is [LifetimeCurrent], [LifetimeReplaced] or [LifetimeEnded].
	State string `json:"state" yaml:"state"`

	// Carried is what the opening deploy took over from the record it replaced (#960): each entry whose file stood as
	// writ made it, and each entry from a directory the deploy didn't read. The fold starts from these entries, and a
	// run's receipt replaces or removes one.
	Carried []RecordEntry `json:"carried,omitempty" yaml:"carried,omitempty"`

	// Runs is every run the lifetime owns, in write order.
	Runs []LifetimeRun `json:"runs" yaml:"runs"`
}

// LifetimesDir returns the lifetimes directory under the store root.
//
// Returns:
//   - `string`: the absolute path of `lifetimes` under [StoreHome].
func LifetimesDir() string {
	return storePath(lifetimesDirname)
}

// NewLifetime mints a lifetime that is not yet on disk.
//
// A deploy mints after its pre-flight passes and before its first scope runs; the lifetime reaches the store,
// and replaces the current one, when its first run is appended -- so a deploy that fails before it writes any
// trace replaces nothing.
//
// Returns:
//   - `*Lifetime`: the minted lifetime, state [LifetimeCurrent], no runs, not persisted.
func NewLifetime() *Lifetime {

	now := time.Now().UTC()
	return &Lifetime{ID: uuid.Must(uuid.NewV7()).String(), Opened: now, State: LifetimeCurrent}
}

// CurrentLifetime loads the current lifetime.
//
// Returns:
//   - `*Lifetime`: the lifetime `current` names.
//   - `error`: [os.ErrNotExist] when the store has no current lifetime; any read or decode failure otherwise.
func CurrentLifetime() (*Lifetime, error) {

	data, err := os.ReadFile(filepath.Join(LifetimesDir(), currentFilename))
	if err != nil {
		return nil, err
	}

	return LoadLifetime(strings.TrimSpace(string(data)))
}

// LoadLifetime loads one lifetime by id.
//
// Parameters:
//   - `id`: the lifetime's id.
//
// Returns:
//   - `*Lifetime`: the decoded document.
//   - `error`: [os.ErrNotExist] when no such lifetime is on disk; any read or decode failure otherwise.
func LoadLifetime(id string) (*Lifetime, error) {

	data, err := os.ReadFile(lifetimePath(id))
	if err != nil {
		return nil, err
	}

	var lifetime Lifetime
	if err := yaml.Unmarshal(data, &lifetime); err != nil {
		return nil, fmt.Errorf("decode lifetime %s: %w", id, err)
	}

	return &lifetime, nil
}

// AppendRun records a run on the lifetime and persists the document.
//
// The first run persisted for a [LifetimeCurrent] lifetime makes it the current one: the previous current, if
// any, becomes [LifetimeReplaced] with `Closed` set. A lifetime that is replaced or ended refuses the run: it is
// no longer the record, and nothing writes into history.
//
// Parameters:
//   - `run`: the run to record; `At` is set to now when zero.
//
// Returns:
//   - `error`: when the lifetime is not current, or the store cannot be written.
func (l *Lifetime) AppendRun(run LifetimeRun) (err error) {

	if l.State != LifetimeCurrent {
		return fmt.Errorf("lifetime %s is %s: it no longer records runs", l.ID, l.State)
	}

	if run.At.IsZero() {
		run.At = time.Now().UTC()
	}
	l.Runs = append(l.Runs, run)

	stateRoot, err := OpenTree(StoreHome())
	if err != nil {
		return err
	}
	defer iox.Close(&err, stateRoot)

	if err := stateRoot.MkdirAll(stateRoot.NewPath(LifetimesDir()), 0o750); err != nil {
		return fmt.Errorf("create lifetimes directory: %w", err)
	}

	if err := l.replacePrevious(stateRoot); err != nil {
		return err
	}

	if err := l.save(stateRoot); err != nil {
		return err
	}

	return writeAtomically(stateRoot, filepath.Join(LifetimesDir(), currentFilename), []byte(l.ID+"\n"))
}

// RequireCurrentLifetime loads the current lifetime for an operation that writes into it.
//
// Upgrade, reconcile, adopt and decommission write into the current deployment; with none there is nothing to
// write into, and the answer is not-found -- [ExitNoInput], the same code `writ reconcile` gives on a machine never
// deployed (#756).
//
// Parameters:
//   - `operation`: the RunOperation* constant naming the caller, for the message.
//
// Returns:
//   - `*Lifetime`: the current lifetime.
//   - `error`: an [ExitNoInput]-coded error when there is no current lifetime; any other read failure as is.
func RequireCurrentLifetime(operation string) (*Lifetime, error) {

	lifetime, err := CurrentLifetime()
	if errors.Is(err, os.ErrNotExist) {
		return nil, ExitWith(ExitNoInput,
			fmt.Errorf("%s: no current deployment to write into: nothing has been deployed, or it was decommissioned",
				operation))
	}
	if err != nil {
		return nil, err
	}

	return lifetime, nil
}

// WriteLifetimeTrace persists a run's trace and records the run on its lifetime.
//
// [WriteTrace] then [Lifetime.AppendRun]: the trace is in the store before the lifetime names it, so a crash
// between the two leaves a trace no lifetime owns -- which the fold does not read -- rather than a lifetime naming
// a trace that is not there.
//
// Parameters:
//   - `lifetime`: the lifetime the run belongs to; for a deploy, the one it minted, for the others, the current.
//   - `operation`: the RunOperation* constant naming the writer.
//   - `trace`: the run's trace.
//
// Returns:
//   - `string`: the trace's path, as [WriteTrace] returns it.
//   - `error`: when the trace cannot be written, or the lifetime refuses the run.
func WriteLifetimeTrace(lifetime *Lifetime, operation string, trace *op.Trace) (string, error) {

	path, err := WriteTrace(trace)
	if err != nil {
		return "", err
	}

	run := LifetimeRun{Operation: operation, GraphChecksum: trace.GraphChecksum, TraceFile: filepath.Base(path)}
	if err := lifetime.AppendRun(run); err != nil {
		return path, fmt.Errorf("record %s run on lifetime %s: %w", operation, lifetime.ID, err)
	}

	return path, nil
}

// replacePrevious marks the current lifetime replaced when `l` is about to take its place -- once, on `l`'s first
// persisted run. A previous current that is `l` itself, or none, changes nothing.
//
// Parameters:
//   - `stateRoot`: the open store root.
//
// Returns:
//   - `error`: when the previous lifetime cannot be read or rewritten.
func (l *Lifetime) replacePrevious(stateRoot fsroot.Dir) error {

	if len(l.Runs) != 1 {
		return nil
	}

	previous, err := CurrentLifetime()
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	if previous.ID == l.ID || previous.State != LifetimeCurrent {
		return nil
	}

	previous.State = LifetimeReplaced
	previous.Closed = time.Now().UTC()

	return previous.save(stateRoot)
}

// save writes the lifetime's document under [LifetimesDir], atomically.
//
// Parameters:
//   - `stateRoot`: the open store root.
//
// Returns:
//   - `error`: when the document cannot be encoded or written.
func (l *Lifetime) save(stateRoot fsroot.Dir) error {

	data, err := yaml.Marshal(l)
	if err != nil {
		return fmt.Errorf("encode lifetime %s: %w", l.ID, err)
	}

	return writeAtomically(stateRoot, lifetimePath(l.ID), data)
}

// lifetimePath returns the document path of the lifetime with `id`.
//
// Parameters:
//   - `id`: the lifetime's id.
//
// Returns:
//   - `string`: the absolute path of `<id>.yaml` under [LifetimesDir].
func lifetimePath(id string) string {
	return filepath.Join(LifetimesDir(), id+".yaml")
}

// writeAtomically writes `data` to `path` through a sibling temporary file and a rename, so a reader never sees a
// torn document.
//
// Parameters:
//   - `stateRoot`: the open store root.
//   - `path`: the absolute destination path under the store.
//   - `data`: the bytes to write.
//
// Returns:
//   - `error`: when the temporary file cannot be written or renamed into place.
func writeAtomically(stateRoot fsroot.Dir, path string, data []byte) error {

	temporary := stateRoot.NewPath(path + ".tmp")
	if err := stateRoot.WriteFile(temporary, data, 0o600); err != nil {
		return fmt.Errorf("write %s: %w", path, err)
	}

	if err := stateRoot.Rename(temporary, stateRoot.NewPath(path)); err != nil {
		return fmt.Errorf("place %s: %w", path, err)
	}

	return nil
}
