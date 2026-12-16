// Package driver provides a single blank-import convenience entrypoint that registers
// all built-in payment gateway drivers with the paykit registry.
//
// Import it once at application startup:
//
//	import _ "github.com/Flying-Tea-Squad/paykit-go/driver"
package driver

import (
	_ "github.com/Flying-Tea-Squad/paykit-go/bogus"
	_ "github.com/Flying-Tea-Squad/paykit-go/mpesa"
)
