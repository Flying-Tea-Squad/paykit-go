// Package driver is reserved for side-effect blank imports that register
// built-in payment provider drivers with [github.com/Flying-Tea-Squad/paykit-go].
//
// Currently this package is a stub and does not register providers on import.
// Only [github.com/Flying-Tea-Squad/paykit-go/bogus] self-registers in init();
// other providers should be constructed directly from their own packages or
// registered with [github.com/Flying-Tea-Squad/paykit-go.Register] and
// resolved with [github.com/Flying-Tea-Squad/paykit-go.Get].
package driver
