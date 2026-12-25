// SPDX-License-Identifier: Apache-2.0
// Copyright Noble Factor. All rights reserved.

// Package op is a fixture: a path that ends like an exempt file's. Reported.
package op

import (
	"io"

	"github.com/NobleFactor/devlore-cli/pkg/result"
)

func render(out io.Writer, value any) error {
	return result.JSONFormatter{}.Format(out, value)
}
