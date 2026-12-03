package bogus_test

import (
	"fmt"
	"log"

	paykit "github.com/Flying-Tea-Squad/paykit-go"
	_ "github.com/Flying-Tea-Squad/paykit-go/bogus"
)

// Example_registry demonstrates resolving the auto-registered "bogus" driver via paykit.Get.
func Example_registry() {
	gw, err := paykit.Get("bogus")
	if err != nil {
		log.Fatal(err)
	}

	fmt.Println("Resolved:", gw.Name())

	// Output:
	// Resolved: bogus
}
