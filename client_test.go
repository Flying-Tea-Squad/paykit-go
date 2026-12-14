package paykit_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/Flying-Tea-Squad/paykit-go"
)

type stubGateway struct {
	name        string
	chargeFn    func(ctx context.Context, req *paykit.ChargeRequest) (*paykit.ChargeResponse, error)
	statusFn    func(ctx context.Context, req *paykit.StatusRequest) (*paykit.StatusResponse, error)
	refundFn    func(ctx context.Context, req *paykit.RefundRequest) (*paykit.RefundResponse, error)
	lastTimeout bool
}

func (g *stubGateway) Name() string { return g.name }

func (g *stubGateway) Charge(ctx context.Context, req *paykit.ChargeRequest) (*paykit.ChargeResponse, error) {
	_, g.lastTimeout = ctx.Deadline()
	if g.chargeFn != nil {
		return g.chargeFn(ctx, req)
	}
	return &paykit.ChargeResponse{Success: true, TransactionID: g.name + "-chg"}, nil
}

func (g *stubGateway) QueryStatus(ctx context.Context, req *paykit.StatusRequest) (*paykit.StatusResponse, error) {
	_, g.lastTimeout = ctx.Deadline()
	if g.statusFn != nil {
		return g.statusFn(ctx, req)
	}
	return &paykit.StatusResponse{Success: true, TransactionID: req.TransactionID, Status: paykit.StatusSuccess}, nil
}

func (g *stubGateway) Refund(ctx context.Context, req *paykit.RefundRequest) (*paykit.RefundResponse, error) {
	_, g.lastTimeout = ctx.Deadline()
	if g.refundFn != nil {
		return g.refundFn(ctx, req)
	}
	return &paykit.RefundResponse{Success: true, TransactionID: req.TransactionID, Status: paykit.StatusSuccess}, nil
}

type stubDisbursingGateway struct {
	stubGateway
	disburseFn func(ctx context.Context, req *paykit.DisbursementRequest) (*paykit.DisbursementResponse, error)
}

func (g *stubDisbursingGateway) Disburse(ctx context.Context, req *paykit.DisbursementRequest) (*paykit.DisbursementResponse, error) {
	_, g.lastTimeout = ctx.Deadline()
	if g.disburseFn != nil {
		return g.disburseFn(ctx, req)
	}
	return &paykit.DisbursementResponse{Success: true, TransactionID: g.name + "-disb"}, nil
}

func TestClientNewOptionsAndGatewayLookup(t *testing.T) {
	t.Parallel()

	hc := paykit.NewHTTPClient(paykit.HTTPClientConfig{MaxAttempts: 1})
	mpesaGW := &stubGateway{name: "Mpesa"}

	client, err := paykit.New(
		paykit.WithGateway(mpesaGW),
		paykit.WithDefaultGateway("MPESA"),
		paykit.WithHTTPClient(hc),
		paykit.WithTimeout(5*time.Second),
	)
	if err != nil {
		t.Fatalf("New returned unexpected error: %v", err)
	}
	if client.HTTPClient() != hc {
		t.Error("expected configured HTTPClient to be retained")
	}
	if client.Timeout() != 5*time.Second {
		t.Errorf("Timeout = %v, want 5s", client.Timeout())
	}

	got, err := client.Gateway("mpesa")
	if err != nil {
		t.Fatalf("Gateway(\"mpesa\") returned error: %v", err)
	}
	if got != mpesaGW {
		t.Error("expected Gateway to return registered instance")
	}

	if _, err := client.Gateway("missing"); !errors.Is(err, paykit.ErrUnknownGateway) {
		t.Errorf("expected ErrUnknownGateway, got %v", err)
	}

	if _, err := paykit.New(paykit.WithDefaultGateway("missing")); !errors.Is(err, paykit.ErrUnknownGateway) {
		t.Errorf("expected ErrUnknownGateway when default gateway is missing, got %v", err)
	}
}

func TestClientRoutesChargeByPhoneAndMetadata(t *testing.T) {
	t.Parallel()

	mpesaGW := &stubGateway{name: "mpesa"}
	airtelGW := &stubGateway{name: "airtel"}
	pesapalGW := &stubGateway{name: "pesapal"}

	client, err := paykit.New(
		paykit.WithGateway(mpesaGW),
		paykit.WithGateway(airtelGW),
		paykit.WithGateway(pesapalGW),
		paykit.WithDefaultGateway("pesapal"),
		paykit.WithTimeout(2*time.Second),
	)
	if err != nil {
		t.Fatalf("New returned error: %v", err)
	}

	tests := []struct {
		name   string
		req    *paykit.ChargeRequest
		wantID string
	}{
		{
			name: "Safaricom phone routes to mpesa",
			req: &paykit.ChargeRequest{
				Amount: paykit.NewKES(100),
				Phone:  "254712345678",
			},
			wantID: "mpesa-chg",
		},
		{
			name: "Airtel phone routes to airtel",
			req: &paykit.ChargeRequest{
				Amount: paykit.NewKES(100),
				Phone:  "0733123456",
			},
			wantID: "airtel-chg",
		},
		{
			name: "Explicit metadata provider overrides phone routing",
			req: &paykit.ChargeRequest{
				Amount:   paykit.NewKES(100),
				Phone:    "254712345678",
				Metadata: map[string]string{"provider": "pesapal"},
			},
			wantID: "pesapal-chg",
		},
		{
			name: "Non-Safaricom/Airtel phone falls back to default gateway",
			req: &paykit.ChargeRequest{
				Amount: paykit.NewKES(100),
				Phone:  "254770123456",
			},
			wantID: "pesapal-chg",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			resp, err := client.Charge(context.Background(), tt.req)
			if err != nil {
				t.Fatalf("Charge returned error: %v", err)
			}
			if resp.TransactionID != tt.wantID {
				t.Errorf("TransactionID = %q, want %q", resp.TransactionID, tt.wantID)
			}
		})
	}

	if !mpesaGW.lastTimeout || !airtelGW.lastTimeout || !pesapalGW.lastTimeout {
		t.Error("expected WithTimeout to attach deadline to gateway contexts")
	}
}

func TestClientQueryStatusRefundAndDisburse(t *testing.T) {
	t.Parallel()

	nonDisburser := &stubGateway{name: "pesapal"}
	disburser := &stubDisbursingGateway{stubGateway: stubGateway{name: "mpesa"}}

	client, err := paykit.New(
		paykit.WithGateway(nonDisburser),
		paykit.WithGateway(disburser),
		paykit.WithDefaultGateway("pesapal"),
	)
	if err != nil {
		t.Fatalf("New returned error: %v", err)
	}

	statusResp, err := client.QueryStatus(context.Background(), &paykit.StatusRequest{
		TransactionID: "TX-1",
	})
	if err != nil || !statusResp.Success {
		t.Fatalf("QueryStatus failed: resp=%+v err=%v", statusResp, err)
	}

	refundResp, err := client.Refund(context.Background(), &paykit.RefundRequest{
		TransactionID: "TX-1",
		Metadata:      map[string]string{"provider": "mpesa"},
	})
	if err != nil || !refundResp.Success {
		t.Fatalf("Refund failed: resp=%+v err=%v", refundResp, err)
	}

	disbResp, err := client.Disburse(context.Background(), &paykit.DisbursementRequest{
		Amount: paykit.NewKES(50),
		Phone:  "254712345678",
	})
	if err != nil || disbResp.TransactionID != "mpesa-disb" {
		t.Fatalf("Disburse failed: resp=%+v err=%v", disbResp, err)
	}

	_, err = client.Disburse(context.Background(), &paykit.DisbursementRequest{
		Amount:   paykit.NewKES(50),
		Metadata: map[string]string{"provider": "pesapal"},
	})
	if !errors.Is(err, paykit.ErrDisbursementNotSupported) {
		t.Fatalf("expected ErrDisbursementNotSupported, got %v", err)
	}
}

func TestClientErrorPaths(t *testing.T) {
	t.Parallel()

	emptyClient, err := paykit.New()
	if err != nil {
		t.Fatalf("New() failed: %v", err)
	}

	if _, err := emptyClient.Charge(context.Background(), nil); !errors.Is(err, paykit.ErrNilRequest) {
		t.Errorf("expected ErrNilRequest for Charge(nil), got %v", err)
	}
	if _, err := emptyClient.QueryStatus(context.Background(), nil); !errors.Is(err, paykit.ErrNilRequest) {
		t.Errorf("expected ErrNilRequest for QueryStatus(nil), got %v", err)
	}
	if _, err := emptyClient.Refund(context.Background(), nil); !errors.Is(err, paykit.ErrNilRequest) {
		t.Errorf("expected ErrNilRequest for Refund(nil), got %v", err)
	}
	if _, err := emptyClient.Disburse(context.Background(), nil); !errors.Is(err, paykit.ErrNilRequest) {
		t.Errorf("expected ErrNilRequest for Disburse(nil), got %v", err)
	}
	if _, err := emptyClient.Charge(context.Background(), &paykit.ChargeRequest{Amount: paykit.NewKES(10)}); !errors.Is(err, paykit.ErrNoGatewayConfigured) {
		t.Errorf("expected ErrNoGatewayConfigured, got %v", err)
	}
}
