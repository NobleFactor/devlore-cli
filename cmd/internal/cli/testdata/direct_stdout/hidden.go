// SPDX-License-Identifier: Apache-2.0
// Copyright Noble Factor. All rights reserved.

package bad

import (
	"fmt"
	"os"

	"github.com/NobleFactor/devlore-cli/cmd/internal/cli/testdata/direct_stdout/os"
)

// hidden reaches stdout beside a package whose path ends in `os` as well.
func hidden() {
	fmt.Fprintln(os.Stdout, platform.Name) // 1: the real os
	_ = platform.Open(os.Stdout) == nil    // 2: a function of the other package gets the stream
	_ = platform.Stream(os.Stdout) == nil  // a comparison that converts the stream: not reported
}
