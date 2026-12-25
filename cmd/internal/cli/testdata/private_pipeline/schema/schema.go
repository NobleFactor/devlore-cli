// SPDX-License-Identifier: Apache-2.0
// Copyright Noble Factor. All rights reserved.

// Package schema is a fixture: a package in a folder of its own. Reported.
package schema

import (
	"io"

	"github.com/NobleFactor/devlore-cli/pkg/result"
)

func render(out io.Writer, value any) error {
	return result.JSONFormatter{}.Format(out, value)
}
