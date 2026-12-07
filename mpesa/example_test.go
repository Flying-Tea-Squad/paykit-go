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
		case "/mpesa/b2c/v1/paymentrequest":
			_, _ = w.Write([]byte(`{
				"ConversationID": "AG_B2C_999",
				"OriginatorConversationID": "ORIG_B2C_999",
				"ResponseCode": "0",
				"ResponseDescription": "Accept the service request successfully."
			}`))
		case "/mpesa/reversal/v1/request":
			_, _ = w.Write([]byte(`{
				"ConversationID": "AG_REV_999",
				"OriginatorConversationID": "ORIG_REV_999",
				"ResponseCode": "0",
				"ResponseDescription": "Accept the service request successfully."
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

		// B2C payouts and reversals also need initiator credentials. Instead of a
		// ready SecurityCredential you can set InitiatorPassword and CertificatePEM.
		InitiatorName:      "your-initiator",
		SecurityCredential: "your-security-credential",
		ResultURL:          "https://example.com/mpesa/result",
		QueueTimeOutURL:    "https://example.com/mpesa/timeout",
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

func ExampleGateway_Disburse() {
	server := newExampleServer()
	defer server.Close()
	gw := newExampleGateway(server.URL)

	// Pay 50 KES to a customer phone (B2C).
	resp, err := gw.Disburse(context.Background(), &paykit.DisbursementRequest{
		Amount:      paykit.NewKES(5000),
		Phone:       "254712345678",
		Reference:   "PAYOUT-77",
		Description: "Refund for order 1001",
	})
	if err != nil {
		fmt.Println("error:", err)
		return
	}

	// Daraja processes B2C asynchronously. The final outcome is posted to the
	// ResultURL, so the immediate status is processing, not success.
	fmt.Println(resp.Success, resp.Status, resp.TransactionID)
	// Output: true processing AG_B2C_999
}

func ExampleGateway_Refund() {
	server := newExampleServer()
	defer server.Close()
	gw := newExampleGateway(server.URL)

	// M-Pesa reversals need an explicit amount in whole shillings. Here, 100 KES
	// of the transaction with the M-Pesa receipt number "ABC123XYZ".
	resp, err := gw.Refund(context.Background(), &paykit.RefundRequest{
		TransactionID: "ABC123XYZ",
		Amount:        paykit.NewKES(10000),
		Reason:        "Customer cancelled the order",
	})
	if err != nil {
		fmt.Println("error:", err)
		return
	}

	// Like B2C, the reversal result arrives later at the ResultURL.
	fmt.Println(resp.Success, resp.Status, resp.RefundID)
	// Output: true processing AG_REV_999
}

func ExampleParseSTKPushCallback() {
	// body is what Daraja POSTs to your callback URL after the customer
	// answers the STK Push prompt. In a handler, read it from r.Body.
	body := []byte(`{
		"Body": {
			"stkCallback": {
				"MerchantRequestID": "m-123",
				"CheckoutRequestID": "ws_CO_123",
				"ResultCode": 0,
				"ResultDesc": "The service request is processed successfully.",
				"CallbackMetadata": {
					"Item": [
						{"Name": "Amount", "Value": 100},
						{"Name": "MpesaReceiptNumber", "Value": "ABC123XYZ"},
						{"Name": "TransactionDate", "Value": 20260802140530},
						{"Name": "PhoneNumber", "Value": 254712345678}
					]
				}
			}
		}
	}`)

	result, err := mpesa.ParseSTKPushCallback(body)
	if err != nil {
		fmt.Println("error:", err)
		return
	}

	// A non-zero ResultCode, such as 1032 for a cancelled prompt, is a valid
	// result and not an error. Check it before treating the payment as paid.
	if result.ResultCode == 0 {
		fmt.Println(result.CheckoutRequestID, result.TransactionID, result.Amount)
	}
	// Output: ws_CO_123 ABC123XYZ 100
}
