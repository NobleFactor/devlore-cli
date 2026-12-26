// SPDX-License-Identifier: Apache-2.0
// Copyright Noble Factor. All rights reserved.

package bad

import (
	"io"
	"os"
)

func elsewhere() {
	_, _ = io.WriteString(os.Stdout, "a result") // 1: in a file for one platform
}
