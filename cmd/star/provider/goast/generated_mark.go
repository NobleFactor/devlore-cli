// SPDX-License-Identifier: Apache-2.0
// Copyright Noble Factor. All rights reserved.

package goast

import (
	"fmt"

	"github.com/NobleFactor/devlore-cli/cmd/star/provider/goast/gosource"
)

// region EXPORTED METHODS

// region Behaviors

// GeneratedMark returns the line that marks a Go file as generated, which names the program that wrote the file.
//
// Parameters:
//   - `path`: the file, or a folder, which has no mark.
//
// Returns:
//   - `string`: what [gosource.Mark] finds.
//   - `error`: a file that can't be read.
func (p *Provider) GeneratedMark(path string) (string, error) {

	mark, err := gosource.Mark(path)
	if err != nil {
		return "", fmt.Errorf("goast.generated_mark: %w", err)
	}
	return mark, nil
}

// endregion

// endregion
