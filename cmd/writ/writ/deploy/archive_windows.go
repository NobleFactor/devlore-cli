// SPDX-License-Identifier: Apache-2.0
// Copyright Noble Factor. All rights reserved.

package deploy

// canArchive reports whether a run can archive a file to its recovery site.
//
// The check is for Unix. On Windows the removal itself finds out, and a removal that fails, fails its scope.
//
// Parameters:
//   - `runRoot`: the root of the run.
//   - `target`: the file's absolute path.
//
// Returns:
//   - `bool`: always true.
func canArchive(_, _ string) bool {
	return true
}
