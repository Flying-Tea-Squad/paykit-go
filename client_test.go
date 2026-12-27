package paykit_test

import (
	"context"
	"errors"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Flying-Tea-Squad/paykit-go"
)

type stubGateway struct {
	name        string
	chargeFn    func(ctx context.Context, req *paykit.ChargeRequest) (*paykit.ChargeResponse, error)
	statusFn    func(ctx context.Context, req *paykit.StatusRequest) (*paykit.StatusResponse, error)
	refundFn    func(ctx context.Context, req *paykit.RefundRequest) (*paykit.RefundResponse, error)
	lastTimeout atomic.Bool
}

func (g *stubGateway) Name() string { return g.name }

func (g *stubGateway) Charge(ctx context.Context, req *paykit.ChargeRequest) (*paykit.ChargeResponse, error) {
	_, ok := ctx.Deadline()
	g.lastTimeout.Store(ok)
	if g.chargeFn != nil {
		return g.chargeFn(ctx, req)
	}
	return &paykit.ChargeResponse{Success: true, TransactionID: g.name + "-chg"}, nil
}

func (g *stubGateway) QueryStatus(ctx context.Context, req *paykit.StatusRequest) (*paykit.StatusResponse, error) {
	_, ok := ctx.Deadline()
	g.lastTimeout.Store(ok)
	if g.statusFn != nil {
		return g.statusFn(ctx, req)
	}
	return &paykit.StatusResponse{Success: true, TransactionID: req.TransactionID, Status: paykit.StatusSuccess}, nil
}

func (g *stubGateway) Refund(ctx context.Context, req *paykit.RefundRequest) (*paykit.RefundResponse, error) {
	_, ok := ctx.Deadline()
	g.lastTimeout.Store(ok)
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
	_, ok := ctx.Deadline()
	g.lastTimeout.Store(ok)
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

	if !mpesaGW.lastTimeout.Load() || !airtelGW.lastTimeout.Load() || !pesapalGW.lastTimeout.Load() {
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

func TestClientSoleGatewayFallback(t *testing.T) {
	t.Parallel()

	pesapalGW := &stubGateway{
		name: "pesapal",
		statusFn: func(_ context.Context, req *paykit.StatusRequest) (*paykit.StatusResponse, error) {
			return &paykit.StatusResponse{Success: true, TransactionID: "pesapal-" + req.TransactionID, Status: paykit.StatusSuccess}, nil
		},
		refundFn: func(_ context.Context, req *paykit.RefundRequest) (*paykit.RefundResponse, error) {
			return &paykit.RefundResponse{Success: true, TransactionID: "pesapal-" + req.TransactionID, Status: paykit.StatusSuccess}, nil
		},
	}
	client, err := paykit.New(paykit.WithGateway(pesapalGW))
	if err != nil {
		t.Fatalf("New returned error: %v", err)
	}

	chgEmpty, err := client.Charge(context.Background(), &paykit.ChargeRequest{Amount: paykit.NewKES(100)})
	if err != nil || chgEmpty.TransactionID != "pesapal-chg" {
		t.Fatalf("Charge without phone: resp=%+v err=%v, want pesapal-chg", chgEmpty, err)
	}

	chgSafaricom, err := client.Charge(context.Background(), &paykit.ChargeRequest{
		Amount: paykit.NewKES(100),
		Phone:  "254712345678",
	})
	if err != nil || chgSafaricom.TransactionID != "pesapal-chg" {
		t.Fatalf("Charge with Safaricom phone and no mpesa gateway: resp=%+v err=%v, want pesapal-chg", chgSafaricom, err)
	}

	statusResp, err := client.QueryStatus(context.Background(), &paykit.StatusRequest{TransactionID: "TX-1"})
	if err != nil || statusResp.TransactionID != "pesapal-TX-1" {
		t.Fatalf("QueryStatus: resp=%+v err=%v, want pesapal-TX-1", statusResp, err)
	}

	refundResp, err := client.Refund(context.Background(), &paykit.RefundRequest{TransactionID: "TX-2"})
	if err != nil || refundResp.TransactionID != "pesapal-TX-2" {
		t.Fatalf("Refund: resp=%+v err=%v, want pesapal-TX-2", refundResp, err)
	}
}

func TestClientAmbiguousMultiGatewayRouting(t *testing.T) {
	t.Parallel()

	client, err := paykit.New(
		paykit.WithGateway(&stubGateway{name: "mpesa"}),
		paykit.WithGateway(&stubGateway{name: "airtel"}),
	)
	if err != nil {
		t.Fatalf("New returned error: %v", err)
	}

	tests := []struct {
		name string
		call func() error
	}{
		{
			name: "QueryStatus without provider",
			call: func() error {
				_, err := client.QueryStatus(context.Background(), &paykit.StatusRequest{TransactionID: "TX-1"})
				return err
			},
		},
		{
			name: "Refund without provider",
			call: func() error {
				_, err := client.Refund(context.Background(), &paykit.RefundRequest{TransactionID: "TX-1"})
				return err
			},
		},
		{
			name: "Charge with unrecognized Telkom phone",
			call: func() error {
				_, err := client.Charge(context.Background(), &paykit.ChargeRequest{
					Amount: paykit.NewKES(100),
					Phone:  "254770123456",
				})
				return err
			},
		},
		{
			name: "Charge with empty phone",
			call: func() error {
				_, err := client.Charge(context.Background(), &paykit.ChargeRequest{
					Amount: paykit.NewKES(100),
				})
				return err
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := tt.call()
			if !errors.Is(err, paykit.ErrAmbiguousGateway) {
				t.Errorf("expected ErrAmbiguousGateway, got %v", err)
			}
			if errors.Is(err, paykit.ErrNoGatewayConfigured) {
				t.Errorf("expected error not to match ErrNoGatewayConfigured, got %v", err)
			}
		})
	}

	resp, err := client.Charge(context.Background(), &paykit.ChargeRequest{
		Amount: paykit.NewKES(100),
		Phone:  "254712345678",
	})
	if err != nil || resp.TransactionID != "mpesa-chg" {
		t.Fatalf("Charge with Safaricom phone: resp=%+v err=%v, want mpesa-chg", resp, err)
	}
}

func TestClientConcurrentAccess(t *testing.T) {
	t.Parallel()

	client, err := paykit.New(
		paykit.WithGateway(&stubGateway{name: "mpesa"}),
		paykit.WithGateway(&stubGateway{name: "airtel"}),
		paykit.WithGateway(&stubGateway{name: "pesapal"}),
		paykit.WithDefaultGateway("pesapal"),
		paykit.WithTimeout(2*time.Second),
	)
	if err != nil {
		t.Fatalf("New returned error: %v", err)
	}

	const goroutines = 20
	const iterations = 25

	var wg sync.WaitGroup
	wg.Add(goroutines)
	for g := 0; g < goroutines; g++ {
		go func() {
			defer wg.Done()
			for i := 0; i < iterations; i++ {
				if resp, err := client.Charge(context.Background(), &paykit.ChargeRequest{
					Amount: paykit.NewKES(100),
					Phone:  "254712345678",
				}); err != nil || resp.TransactionID != "mpesa-chg" {
					t.Errorf("Charge(safaricom): resp=%+v err=%v", resp, err)
				}
				if resp, err := client.Charge(context.Background(), &paykit.ChargeRequest{
					Amount: paykit.NewKES(100),
					Phone:  "0733123456",
				}); err != nil || resp.TransactionID != "airtel-chg" {
					t.Errorf("Charge(airtel): resp=%+v err=%v", resp, err)
				}
				if resp, err := client.QueryStatus(context.Background(), &paykit.StatusRequest{
					TransactionID: "TX-1",
				}); err != nil || !resp.Success {
					t.Errorf("QueryStatus: resp=%+v err=%v", resp, err)
				}
				if gw, err := client.Gateway("pesapal"); err != nil || gw.Name() != "pesapal" {
					t.Errorf("Gateway(pesapal): gw=%v err=%v", gw, err)
				}
			}
		}()
	}
	wg.Wait()
}

func TestClientPreservesEarlierCallerDeadline(t *testing.T) {
	t.Parallel()

	t.Run("earlier caller deadline is preserved when WithTimeout is longer", func(t *testing.T) {
		var gotDeadline time.Time
		var gotOK bool
		gw := &stubGateway{
			name: "mpesa",
			chargeFn: func(ctx context.Context, _ *paykit.ChargeRequest) (*paykit.ChargeResponse, error) {
				gotDeadline, gotOK = ctx.Deadline()
				return &paykit.ChargeResponse{Success: true, TransactionID: "mpesa-chg"}, nil
			},
		}
		client, err := paykit.New(
			paykit.WithGateway(gw),
			paykit.WithTimeout(10*time.Second),
		)
		if err != nil {
			t.Fatalf("New returned error: %v", err)
		}

		callerDeadline := time.Now().Add(150 * time.Millisecond)
		ctx, cancel := context.WithDeadline(context.Background(), callerDeadline)
		defer cancel()

		if _, err := client.Charge(ctx, &paykit.ChargeRequest{Amount: paykit.NewKES(100)}); err != nil {
			t.Fatalf("Charge returned error: %v", err)
		}
		if !gotOK {
			t.Fatal("expected deadline on gateway context")
		}
		if !gotDeadline.Equal(callerDeadline) {
			t.Errorf("deadline = %v, want caller deadline %v", gotDeadline, callerDeadline)
		}
	})

	t.Run("shorter WithTimeout tightens longer caller deadline", func(t *testing.T) {
		var gotDeadline time.Time
		var gotOK bool
		gw := &stubGateway{
			name: "mpesa",
			chargeFn: func(ctx context.Context, _ *paykit.ChargeRequest) (*paykit.ChargeResponse, error) {
				gotDeadline, gotOK = ctx.Deadline()
				return &paykit.ChargeResponse{Success: true, TransactionID: "mpesa-chg"}, nil
			},
		}
		client, err := paykit.New(
			paykit.WithGateway(gw),
			paykit.WithTimeout(100*time.Millisecond),
		)
		if err != nil {
			t.Fatalf("New returned error: %v", err)
		}

		callerDeadline := time.Now().Add(10 * time.Second)
		ctx, cancel := context.WithDeadline(context.Background(), callerDeadline)
		defer cancel()

		if _, err := client.Charge(ctx, &paykit.ChargeRequest{Amount: paykit.NewKES(100)}); err != nil {
			t.Fatalf("Charge returned error: %v", err)
		}
		if !gotOK {
			t.Fatal("expected deadline on gateway context")
		}
		if !gotDeadline.Before(callerDeadline) {
			t.Errorf("expected tightened deadline before %v, got %v", callerDeadline, gotDeadline)
		}
	})
}
