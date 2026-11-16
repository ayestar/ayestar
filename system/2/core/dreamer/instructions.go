package dreamer

import (
	_ "embed"
	"mem/system/2/core/wiki"
)

//go:embed instructions.md
var role string

var Instructions = role + "\n\n" + wiki.AuthoringGuide
