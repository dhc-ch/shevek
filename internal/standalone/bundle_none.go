//go:build !standalone

package standalone

// The images and `go build` hold no PostgreSQL: only the releases' archives do.
var bundle []byte
