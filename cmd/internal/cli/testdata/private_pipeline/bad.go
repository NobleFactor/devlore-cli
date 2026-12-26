// SPDX-License-Identifier: Apache-2.0
// Copyright Noble Factor. All rights reserved.

// Package bad is a fixture: a package that builds its own rendering. NoPrivatePipeline must report the import. The
// packages beside it import the same: some where a repository's exempt files are, and some where a path only ends like
// theirs.
package bad

import (
	"os"

	"github.com/NobleFactor/devlore-cli/pkg/result"
)

func render(value any) error {
	formatter, err := result.FormatterByName("json")
	if err != nil {
		return err
	}
	return formatter.Format(os.Stderr, value)
}
