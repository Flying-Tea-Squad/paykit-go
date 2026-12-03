// Package driver is reserved for side-effect imports that register built-in payment
// provider drivers with the [github.com/Flying-Tea-Squad/paykit-go] registry.
//
// Currently, this package is a stub and does not register providers automatically.
// Only the in-memory test double [github.com/Flying-Tea-Squad/paykit-go/bogus]
// registers itself via init(); other providers can be instantiated directly through
// their package constructors or registered manually with
// [github.com/Flying-Tea-Squad/paykit-go.Register].
//
// # Usage
//
// To resolve the built-in "bogus" test driver through the global registry, blank-import
// the bogus package and call [github.com/Flying-Tea-Squad/paykit-go.Get]:
//
//	import (
//	    "log"
//
//	    "github.com/Flying-Tea-Squad/paykit-go"
//	    _ "github.com/Flying-Tea-Squad/paykit-go/bogus"
//	)
//
//	func main() {
//	    gw, err := paykit.Get("bogus")
//	    if err != nil {
//	        log.Fatal(err)
//	    }
//	    _ = gw
//	}
package driver
