package paykit_test

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/http/httptest"
	"strings"

	paykit "github.com/Flying-Tea-Squad/paykit-go"
	"github.com/Flying-Tea-Squad/paykit-go/bogus"
)

func Example() {
	phone, err := paykit.FormatKenyanPhone("0712 345 678")
	if err != nil {
		log.Fatal(err)
	}

	var gw paykit.Gateway = bogus.New()
	resp, err := gw.Charge(context.Background(), &paykit.ChargeRequest{
		Amount:    paykit.NewKES(100.00),
		Phone:     phone,
		Reference: "INV-1001",
	})
	if err != nil {
		log.Fatal(err)
	}
	if !resp.Success {
		log.Fatalf("charge rejected: %s", resp.Message)
	}

	fmt.Println(resp.Status, resp.TransactionID)
	// Output:
	// success bogus_chg_INV-1001
}

// ExampleNewKES demonstrates creating and formatting Kenyan shilling amounts.
func ExampleNewKES() {
	money := paykit.NewKES(150.50)

	fmt.Println("Amount in cents:", money.Amount())
	fmt.Println("Currency:", money.Currency())
	fmt.Println("Display string:", money.String())

	// Output:
	// Amount in cents: 15050
	// Currency: KES
	// Display string: KES 150.50
}

// ExampleNewMoney demonstrates creating monetary values directly from minor units.
func ExampleNewMoney() {
	m := paykit.NewMoney(2500, "usd")
	fmt.Println(m.String(), m.Amount())

	// Output:
	// USD 25.00 2500
}

// ExampleMoney_Add demonstrates currency-safe monetary arithmetic.
func ExampleMoney_Add() {
	a := paykit.NewKES(100.50)
	b := paykit.NewKES(49.50)

	fmt.Println(a.Add(b).String())

	// Output:
	// KES 150.00
}

// ExampleFormatKenyanPhone demonstrates normalizing Kenyan mobile numbers to E.164 format.
func ExampleFormatKenyanPhone() {
	p1, err := paykit.FormatKenyanPhone("0712345678")
	if err != nil {
		log.Fatal(err)
	}
	p2, err := paykit.FormatKenyanPhone("+254712345678")
	if err != nil {
		log.Fatal(err)
	}
	p3, err := paykit.FormatKenyanPhone("0700-000-001")
	if err != nil {
		log.Fatal(err)
	}

	fmt.Println("Local format:", p1)
	fmt.Println("International format:", p2)
	fmt.Println("Delimited format:", p3)

	// Output:
	// Local format: 254712345678
	// International format: 254712345678
	// Delimited format: 254700000001
}

// ExampleMapGatewayErrorCode demonstrates normalizing provider-specific error codes.
func ExampleMapGatewayErrorCode() {
	errUserCancel := paykit.MapGatewayErrorCode("mpesa", "1032")
	errPinTimeout := paykit.MapGatewayErrorCode("mpesa", "1037")
	errInsufficient := paykit.MapGatewayErrorCode("unknown_provider", "INSUFFICIENT_FUNDS")
	errUnknown := paykit.MapGatewayErrorCode("mpesa", "999999")

	fmt.Println("M-Pesa 1032:", errUserCancel)
	fmt.Println("M-Pesa 1037:", errPinTimeout)
	fmt.Println("Default fallback:", errInsufficient)
	fmt.Println("Unknown code:", errUnknown)

	// Output:
	// M-Pesa 1032: user_cancelled
	// M-Pesa 1037: pin_timeout
	// Default fallback: insufficient_funds
	// Unknown code: processing_error
}

// ExampleGateway demonstrates initiating a charge and checking its status.
func ExampleGateway() {
	ctx := context.Background()
	var gw paykit.Gateway = bogus.New()

	phone, err := paykit.FormatKenyanPhone("0712345678")
	if err != nil {
		log.Fatal(err)
	}

	chargeResp, err := gw.Charge(ctx, &paykit.ChargeRequest{
		Amount:      paykit.NewKES(100.00),
		Phone:       phone,
		Description: "Order #104",
		Reference:   "ORD-104",
	})
	if err != nil {
		log.Fatal(err)
	}
	if !chargeResp.Success {
		log.Fatalf("charge rejected: %s", chargeResp.Message)
	}

	statusResp, err := gw.QueryStatus(ctx, &paykit.StatusRequest{
		TransactionID: chargeResp.TransactionID,
	})
	if err != nil {
		log.Fatal(err)
	}

	fmt.Println("Gateway:", gw.Name())
	fmt.Println("Charge Status:", chargeResp.Status, "Terminal:", chargeResp.Status.IsTerminal())
	fmt.Println("Query Status:", statusResp.Status)

	// Output:
	// Gateway: bogus
	// Charge Status: success Terminal: true
	// Query Status: success
}

// ExampleDisburser demonstrates runtime capability discovery and outbound payouts.
func ExampleDisburser() {
	ctx := context.Background()
	var gw paykit.Gateway = bogus.New()

	disburser, ok := gw.(paykit.Disburser)
	if !ok {
		log.Fatal("gateway does not support disbursements")
	}

	resp, err := disburser.Disburse(ctx, &paykit.DisbursementRequest{
		Amount:      paykit.NewKES(50.00),
		Phone:       "254712345678",
		Description: "Vendor payout",
		Reference:   "DISB-104",
	})
	if err != nil {
		log.Fatal(err)
	}
	if !resp.Success {
		log.Fatalf("disbursement rejected: %s", resp.Message)
	}

	fmt.Println("Disbursement:", resp.Status, resp.TransactionID)

	// Output:
	// Disbursement: success bogus_disb_DISB-104
}

type exampleWebhookAndBalanceGateway struct {
	paykit.Gateway
}

func (exampleWebhookAndBalanceGateway) ParseAndVerify(r *http.Request) (*paykit.Event, error) {
	body, err := io.ReadAll(r.Body)
	if err != nil {
		return nil, err
	}
	return &paykit.Event{
		Provider:      "example",
		Type:          paykit.EventChargeCompleted,
		TransactionID: "TXN-104",
		Status:        paykit.StatusSuccess,
		Raw:           json.RawMessage(body),
	}, nil
}

func (exampleWebhookAndBalanceGateway) CheckBalance(ctx context.Context, req *paykit.BalanceRequest) (*paykit.BalanceResponse, error) {
	return &paykit.BalanceResponse{
		Success:          true,
		AvailableBalance: paykit.NewKES(5000.00),
		LedgerBalance:    paykit.NewKES(5000.00),
	}, nil
}

// ExampleWebhookHandler demonstrates discovering and invoking WebhookHandler.
func ExampleWebhookHandler() {
	var gw paykit.Gateway = exampleWebhookAndBalanceGateway{Gateway: bogus.New()}

	wh, ok := gw.(paykit.WebhookHandler)
	if !ok {
		log.Fatal("gateway does not support webhooks")
	}

	req := httptest.NewRequest(http.MethodPost, "/webhooks/example", strings.NewReader(`{"id":"TXN-104"}`))
	evt, err := wh.ParseAndVerify(req)
	if err != nil {
		log.Fatal(err)
	}

	fmt.Println(evt.Provider, evt.Type, evt.TransactionID, evt.Status)

	// Output:
	// example charge.completed TXN-104 success
}

// ExampleBalanceChecker demonstrates discovering and invoking BalanceChecker.
func ExampleBalanceChecker() {
	var gw paykit.Gateway = exampleWebhookAndBalanceGateway{Gateway: bogus.New()}

	bc, ok := gw.(paykit.BalanceChecker)
	if !ok {
		log.Fatal("gateway does not support balance checks")
	}

	resp, err := bc.CheckBalance(context.Background(), &paykit.BalanceRequest{Currency: "KES"})
	if err != nil {
		log.Fatal(err)
	}
	if !resp.Success {
		log.Fatalf("balance check failed: %s", resp.Message)
	}

	fmt.Println("Available:", resp.AvailableBalance)

	// Output:
	// Available: KES 5000.00
}
