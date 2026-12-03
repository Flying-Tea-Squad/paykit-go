package mpesa_test

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"

	"github.com/Flying-Tea-Squad/paykit-go"
	"github.com/Flying-Tea-Squad/paykit-go/mpesa"
)

// newExampleServer returns a local server that stands in for Daraja so the
// examples run without network access or real credentials.
func newExampleServer() *httptest.Server {
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/oauth/v1/generate":
			_, _ = w.Write([]byte(`{"access_token":"token-123","expires_in":"3599"}`))
		case "/mpesa/stkpush/v1/processrequest":
			_, _ = w.Write([]byte(`{
				"MerchantRequestID": "m-123",
				"CheckoutRequestID": "ws_CO_123",
				"ResponseCode": "0",
				"ResponseDescription": "Success",
				"CustomerMessage": "Success. Request accepted for processing"
			}`))
		case "/mpesa/stkpushquery/v1/query":
			_, _ = w.Write([]byte(`{
				"ResponseCode": "0",
				"ResponseDescription": "Success",
				"MerchantRequestID": "m-123",
				"CheckoutRequestID": "ws_CO_123",
				"ResultCode": "0",
				"ResultDesc": "The service request is processed successfully."
			}`))
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
}

func newExampleGateway(baseURL string) *mpesa.Gateway {
	gw, err := mpesa.New(mpesa.Config{
		ConsumerKey:       "your-consumer-key",
		ConsumerSecret:    "your-consumer-secret",
		Passkey:           "your-passkey",
		BusinessShortCode: "174379",
		CallbackURL:       "https://example.com/mpesa/callback",
		BaseURL:           baseURL, // leave empty to use the Daraja sandbox
	})
	if err != nil {
		panic(err)
	}
	return gw
}

func ExampleNew() {
	gw, err := mpesa.New(mpesa.Config{
		ConsumerKey:       "your-consumer-key",
		ConsumerSecret:    "your-consumer-secret",
		Passkey:           "your-passkey",
		BusinessShortCode: "174379",
		Environment:       mpesa.EnvironmentSandbox,
		CallbackURL:       "https://example.com/mpesa/callback",
	})
	if err != nil {
		fmt.Println("error:", err)
		return
	}
	fmt.Println(gw.Name())
	// Output: mpesa
}

func ExampleGateway_Charge() {
	server := newExampleServer()
	defer server.Close()
	gw := newExampleGateway(server.URL)

	// 10000 minor units is 100 KES. M-Pesa only accepts whole shillings.
	resp, err := gw.Charge(context.Background(), &paykit.ChargeRequest{
		Amount:      paykit.NewKES(10000),
		Phone:       "+254712345678",
		Reference:   "INV-1001",
		Description: "Order 1001",
	})
	if err != nil {
		fmt.Println("error:", err)
		return
	}

	// The customer now has a PIN prompt on their phone. Keep the
	// CheckoutRequestID to query the result later.
	fmt.Println(resp.Success, resp.Status, resp.CheckoutRequestID)
	// Output: true pending_action ws_CO_123
}

func ExampleGateway_QueryStatus() {
	server := newExampleServer()
	defer server.Close()
	gw := newExampleGateway(server.URL)

	resp, err := gw.QueryStatus(context.Background(), &paykit.StatusRequest{
		TransactionID: "ws_CO_123", // the CheckoutRequestID from Charge
	})
	if err != nil {
		fmt.Println("error:", err)
		return
	}
	fmt.Println(resp.Success, resp.Status)
	// Output: true success
}
