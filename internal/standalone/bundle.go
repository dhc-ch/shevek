//go:build standalone

package standalone

import _ "embed"

//go:embed postgres.tar.xz
var bundle []byte
