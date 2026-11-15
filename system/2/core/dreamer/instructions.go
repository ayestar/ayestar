package dreamer

import _ "embed"

// Instructions is the portable dreamer role. The host supplies the model and
// agent runtime; this package supplies no execution loop or orchestration.
//
//go:embed instructions.md
var Instructions string
