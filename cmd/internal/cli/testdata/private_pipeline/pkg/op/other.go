// SPDX-License-Identifier: Apache-2.0
// Copyright Noble Factor. All rights reserved.

// Package op is a fixture: a file beside an exempt one. Reported.
package op

import (
	"io"

	"github.com/NobleFactor/devlore-cli/pkg/result"
)

func render(out io.Writer, value any) error {
	return result.JSONFormatter{}.Format(out, value)
}
