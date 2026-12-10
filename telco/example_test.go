package telco_test

import (
	"context"
	"fmt"

	"github.com/Flying-Tea-Squad/paykit-go"
	"github.com/Flying-Tea-Squad/paykit-go/bogus"
	"github.com/Flying-Tea-Squad/paykit-go/telco"
)

func ExampleDetectTelco() {
	safaricom, err := telco.DetectTelco("0712345678")
	if err != nil {
		fmt.Println("error:", err)
		return
	}

	airtelOp, err := telco.DetectTelco("+254733123456")
	if err != nil {
		fmt.Println("error:", err)
		return
	}

	other, err := telco.DetectTelco("0770123456")
	if err != nil {
		fmt.Println("error:", err)
		return
	}

	fmt.Println(safaricom, airtelOp, other)
	// Output: safaricom airtel unknown
}

func ExampleNewRouter() {
	router := telco.NewRouter(
		telco.WithSafaricom(bogus.New()),
		telco.WithAirtel(bogus.New()),
		telco.WithFallback(bogus.New()),
	)

	fmt.Println(router.Name())
	// Output: telco-router
}

func ExampleRouter_ResolveGateway() {
	router := telco.NewRouter(
		telco.WithSafaricom(bogus.New()),
		telco.WithAirtel(bogus.New()),
	)

	gw, operator, err := router.ResolveGateway("0733123456")
	if err != nil {
		fmt.Println("error:", err)
		return
	}

	fmt.Println(operator, gw.Name())
	// Output: airtel bogus
}

func ExampleRouter_Charge() {
	router := telco.NewRouter(
		telco.WithSafaricom(bogus.New()),
		telco.WithAirtel(bogus.New()),
	)

	resp, err := router.Charge(context.Background(), &paykit.ChargeRequest{
		Amount:    paykit.NewKES(10000),
		Phone:     "0712345678",
		Reference: "INV-1001",
	})
	if err != nil {
		fmt.Println("error:", err)
		return
	}

	fmt.Println(resp.Success, resp.Status)
	// Output: true success
}

func ExampleRouter_Disburse() {
	router := telco.NewRouter(
		telco.WithSafaricom(bogus.New()),
		telco.WithAirtel(bogus.New()),
	)

	resp, err := router.Disburse(context.Background(), &paykit.DisbursementRequest{
		Amount:    paykit.NewKES(5000),
		Phone:     "0733123456",
		Reference: "PAYOUT-1001",
	})
	if err != nil {
		fmt.Println("error:", err)
		return
	}

	fmt.Println(resp.Success, resp.Status)
	// Output: true success
}
