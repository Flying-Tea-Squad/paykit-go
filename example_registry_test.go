package paykit_test

import (
	"fmt"
	"log"

	paykit "github.com/Flying-Tea-Squad/paykit-go"
	"github.com/Flying-Tea-Squad/paykit-go/bogus"
)

// ExampleGet demonstrates registering a gateway factory and resolving it by name.
func ExampleGet() {
	paykit.Register("demo", func() (paykit.Gateway, error) {
		return bogus.New(), nil
	})

	gw, err := paykit.Get("demo")
	if err != nil {
		log.Fatal(err)
	}

	fmt.Println("Resolved:", gw.Name())

	// Output:
	// Resolved: bogus
}
