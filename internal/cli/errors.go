// Adapted from Jguer/yay v13.1.1 on 2026-12-24 for the Warmyay CLI. GPL-3.0-or-later.
package cli

import (
	"errors"

	"github.com/leonelquinteros/gotext"
)

var ErrPackagesNotFound = errors.New(gotext.Get("could not find all required packages"))
