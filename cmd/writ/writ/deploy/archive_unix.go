// SPDX-License-Identifier: Apache-2.0
// Copyright Noble Factor. All rights reserved.

//go:build unix

package deploy

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"

	"golang.org/x/sys/unix"
)

// canArchive reports whether a run can archive a file to its recovery site.
//
// An archive is a rename into `.devlore/recovery` under the run's root ([op.RecoverySite]). The account has to be able
// to write to that directory, or to the nearest one above it that exists, and a rename can't leave its filesystem. The
// root isn't always one the account can write to: it is `/` for the System scope, which a Mac mounts read-only, and a
// directory above both the home and the layers when the layers lie outside the home.
//
// Parameters:
//   - `runRoot`: the root of the run.
//   - `target`: the file's absolute path.
//
// Returns:
//   - `bool`: true when the run can archive the file.
func canArchive(runRoot, target string) bool {

	site := filepath.Join(runRoot, ".devlore", "recovery")
	for site != runRoot {
		if _, err := os.Lstat(site); !errors.Is(err, fs.ErrNotExist) {
			break
		}
		site = filepath.Dir(site)
	}

	var siteStat, parentStat unix.Stat_t
	return unix.Access(site, unix.W_OK|unix.X_OK) == nil &&
		unix.Stat(site, &siteStat) == nil &&
		unix.Stat(filepath.Dir(target), &parentStat) == nil &&
		siteStat.Dev == parentStat.Dev
}
