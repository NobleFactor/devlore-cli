// SPDX-License-Identifier: Apache-2.0
// Copyright Noble Factor. All rights reserved.

// Package cli is a fixture: a path that ends like the shared package's. Reported.
package cli

import (
	"io"

	"github.com/NobleFactor/devlore-cli/pkg/result"
)

func render(out io.Writer, value any) error {
	return result.JSONFormatter{}.Format(out, value)
}
