package airtel_test

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"

	"github.com/Flying-Tea-Squad/paykit-go"
	"github.com/Flying-Tea-Squad/paykit-go/airtel"
)

// newExampleServer returns a local server that stands in for Airtel Money so
// the examples run without network access or real credentials.
func newExampleServer() *httptest.Server {
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/auth/oauth2/token":
			_, _ = w.Write([]byte(`{"access_token":"token-123","token_type":"Bearer","expires_in":3600}`))
		case "/standard/v1/payments/TXN-1001":
			_, _ = w.Write([]byte(`{
				"data": {
					"transaction": {
						"airtel_money_id": "AM-999",
						"id": "TXN-1001",
						"message": "Transaction is successful",
						"status": "TS",
						"statusCode": "200"
					}
				},
				"status": {
					"code": "200",
					"message": "Success",
					"success": true
				}
			}`))
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
}

func ExampleNew() {
	gw, err := airtel.New(airtel.Config{
		ClientID:     "your-client-id",
		ClientSecret: "your-client-secret",
		Country:      "KE",
		Currency:     "KES",
		Environment:  airtel.EnvironmentSandbox,
	})
	if err != nil {
		fmt.Println("error:", err)
		return
	}
	fmt.Println(gw.Name())
	// Output: airtel
}

func ExampleGateway_QueryStatus() {
	server := newExampleServer()
	defer server.Close()

	gw, err := airtel.New(airtel.Config{
		ClientID:     "your-client-id",
		ClientSecret: "your-client-secret",
		Country:      "KE",
		Currency:     "KES",
		BaseURL:      server.URL, // leave empty to use EnvironmentSandbox or EnvironmentProduction
	})
	if err != nil {
		fmt.Println("error:", err)
		return
	}

	resp, err := gw.QueryStatus(context.Background(), &paykit.StatusRequest{
		TransactionID: "TXN-1001",
	})
	if err != nil {
		fmt.Println("error:", err)
		return
	}

	fmt.Println(resp.Success, resp.Status, resp.TransactionID)
	// Output: true success TXN-1001
}
