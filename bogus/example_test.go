package bogus_test

import (
	"context"
	"fmt"
	"log"

	paykit "github.com/Flying-Tea-Squad/paykit-go"
	"github.com/Flying-Tea-Squad/paykit-go/bogus"
)

// ExampleNew demonstrates deterministic charge and status simulation with bogus.
func ExampleNew() {
	ctx := context.Background()
	client := bogus.New()

	okResp, err := client.Charge(ctx, &paykit.ChargeRequest{
		Amount:    paykit.NewKES(100.00),
		Phone:     "254712345678",
		Reference: "ORD-1",
	})
	if err != nil {
		log.Fatal(err)
	}

	timeoutResp, err := client.Charge(ctx, &paykit.ChargeRequest{
		Amount:    paykit.NewKES(100.02),
		Phone:     "254712345678",
		Reference: "ORD-2",
	})
	if err != nil {
		log.Fatal(err)
	}

	statusResp, err := client.QueryStatus(ctx, &paykit.StatusRequest{
		TransactionID: "fail_txn_1",
	})
	if err != nil {
		log.Fatal(err)
	}

	fmt.Println("Charge 100.00:", okResp.Success, okResp.Status)
	fmt.Println("Charge 100.02:", timeoutResp.Success, timeoutResp.Status)
	fmt.Println("Query fail_*:", statusResp.Success, statusResp.Status)

	// Output:
	// Charge 100.00: true success
	// Charge 100.02: false timeout
	// Query fail_*: false failed
}

// ExampleClient_Disburse demonstrates deterministic disbursement simulation.
func ExampleClient_Disburse() {
	ctx := context.Background()
	client := bogus.New()

	okResp, err := client.Disburse(ctx, &paykit.DisbursementRequest{
		Amount:    paykit.NewKES(50.00),
		Phone:     "254712345678",
		Reference: "PAY-1",
	})
	if err != nil {
		log.Fatal(err)
	}

	failResp, err := client.Disburse(ctx, &paykit.DisbursementRequest{
		Amount:    paykit.NewKES(50.50),
		Phone:     "254712345678",
		Reference: "PAY-2",
	})
	if err != nil {
		log.Fatal(err)
	}

	fmt.Println("Disburse 50.00:", okResp.Success, okResp.Status)
	fmt.Println("Disburse 50.50:", failResp.Success, failResp.Status)

	// Output:
	// Disburse 50.00: true success
	// Disburse 50.50: false failed
}
