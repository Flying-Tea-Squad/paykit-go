package telco_test

import (
	"context"
	"errors"
	"fmt"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/Flying-Tea-Squad/paykit-go"
	"github.com/Flying-Tea-Squad/paykit-go/telco"
)

var (
	_ paykit.Gateway   = (*telco.Router)(nil)
	_ paykit.Disburser = (*telco.Router)(nil)
)

type stubGateway struct {
	name          string
	chargeCalls   int
	lastCharge    *paykit.ChargeRequest
	statusCalls   int
	refundCalls   int
	disburseCalls int
}

func (s *stubGateway) Name() string {
	return s.name
}

func (s *stubGateway) Charge(_ context.Context, req *paykit.ChargeRequest) (*paykit.ChargeResponse, error) {
	s.chargeCalls++
	s.lastCharge = req
	return &paykit.ChargeResponse{
		Success:       true,
		TransactionID: s.name + "-tx-1",
		Status:        paykit.StatusPendingAction,
	}, nil
}

func (s *stubGateway) QueryStatus(_ context.Context, _ *paykit.StatusRequest) (*paykit.StatusResponse, error) {
	s.statusCalls++
	return &paykit.StatusResponse{
		Success: true,
		Status:  paykit.StatusSuccess,
	}, nil
}

func (s *stubGateway) Refund(_ context.Context, _ *paykit.RefundRequest) (*paykit.RefundResponse, error) {
	s.refundCalls++
	return &paykit.RefundResponse{
		Success: true,
		Status:  paykit.StatusSuccess,
	}, nil
}

type stubDisburserGateway struct {
	stubGateway
}

func (s *stubDisburserGateway) Disburse(_ context.Context, _ *paykit.DisbursementRequest) (*paykit.DisbursementResponse, error) {
	s.disburseCalls++
	return &paykit.DisbursementResponse{
		Success:       true,
		TransactionID: s.name + "-b2c-1",
		Status:        paykit.StatusProcessing,
	}, nil
}

func TestDetectTelco_AllActivePrefixes(t *testing.T) {
	t.Parallel()

	type prefixRange struct {
		start int
		end   int
		want  telco.Telco
	}

	ranges := []prefixRange{
		// Safaricom ranges
		{700, 729, telco.TelcoSafaricom},
		{740, 743, telco.TelcoSafaricom},
		{745, 748, telco.TelcoSafaricom},
		{757, 759, telco.TelcoSafaricom},
		{768, 769, telco.TelcoSafaricom},
		{790, 799, telco.TelcoSafaricom},
		{110, 115, telco.TelcoSafaricom},

		// Airtel ranges
		{730, 739, telco.TelcoAirtel},
		{750, 756, telco.TelcoAirtel},
		{780, 789, telco.TelcoAirtel},
		{100, 106, telco.TelcoAirtel},
	}

	for _, r := range ranges {
		for p := r.start; p <= r.end; p++ {
			prefix := fmt.Sprintf("%03d", p)
			t.Run("prefix_"+prefix, func(t *testing.T) {
				t.Parallel()

				got, err := telco.DetectTelco("+254" + prefix + "123456")
				require.NoError(t, err)
				assert.Equal(t, r.want, got)
			})
		}
	}
}

func TestDetectTelco_FormatsAndEdgeCases(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		phone   string
		want    telco.Telco
		wantErr error
	}{
		// Valid formatted and unformatted Safaricom numbers
		{name: "safaricom local 07xx", phone: "0712345678", want: telco.TelcoSafaricom},
		{name: "safaricom no leading zero", phone: "712345678", want: telco.TelcoSafaricom},
		{name: "safaricom 254 without plus", phone: "254712345678", want: telco.TelcoSafaricom},
		{name: "safaricom +254 full e164", phone: "+254712345678", want: telco.TelcoSafaricom},
		{name: "safaricom with spaces", phone: " +254 722 123 456 ", want: telco.TelcoSafaricom},
		{name: "safaricom with hyphens", phone: "0790-123-456", want: telco.TelcoSafaricom},
		{name: "safaricom with dots", phone: "0740.123.456", want: telco.TelcoSafaricom},
		{name: "safaricom 0110 prefix", phone: "0110123456", want: telco.TelcoSafaricom},
		{name: "safaricom 0115 prefix", phone: "+254115123456", want: telco.TelcoSafaricom},

		// Valid formatted and unformatted Airtel numbers
		{name: "airtel local 073x", phone: "0733123456", want: telco.TelcoAirtel},
		{name: "airtel no leading zero", phone: "786123456", want: telco.TelcoAirtel},
		{name: "airtel 254 without plus", phone: "254750123456", want: telco.TelcoAirtel},
		{name: "airtel +254 full e164", phone: "+254100123456", want: telco.TelcoAirtel},
		{name: "airtel with delimiters", phone: "0106-123.456", want: telco.TelcoAirtel},

		// Valid Kenyan mobile numbers belonging to other/unassigned operators
		{name: "telkom 077x unknown", phone: "0770123456", want: telco.TelcoUnknown},
		{name: "faiba 0744 unknown", phone: "0744123456", want: telco.TelcoUnknown},
		{name: "equitel 0763 unknown", phone: "0763123456", want: telco.TelcoUnknown},
		{name: "unassigned 0107 unknown", phone: "0107123456", want: telco.TelcoUnknown},
		{name: "unassigned 0116 unknown", phone: "0116123456", want: telco.TelcoUnknown},

		// Invalid phone numbers
		{name: "empty", phone: "", want: telco.TelcoUnknown, wantErr: paykit.ErrInvalidPhoneNumberSentinel},
		{name: "whitespace only", phone: "   ", want: telco.TelcoUnknown, wantErr: paykit.ErrInvalidPhoneNumberSentinel},
		{name: "too short", phone: "07123456", want: telco.TelcoUnknown, wantErr: paykit.ErrInvalidPhoneNumberSentinel},
		{name: "too long", phone: "07123456789", want: telco.TelcoUnknown, wantErr: paykit.ErrInvalidPhoneNumberSentinel},
		{name: "non-numeric", phone: "0712abc678", want: telco.TelcoUnknown, wantErr: paykit.ErrInvalidPhoneNumberSentinel},
		{name: "landline 020", phone: "0201234567", want: telco.TelcoUnknown, wantErr: paykit.ErrInvalidPhoneNumberSentinel},
		{name: "non-kenyan US", phone: "+15551234567", want: telco.TelcoUnknown, wantErr: paykit.ErrInvalidPhoneNumberSentinel},
		{name: "non-kenyan Tanzania", phone: "+255712345678", want: telco.TelcoUnknown, wantErr: paykit.ErrInvalidPhoneNumberSentinel},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			got, err := telco.DetectTelco(tc.phone)
			if tc.wantErr != nil {
				require.Error(t, err)
				assert.True(t, errors.Is(err, tc.wantErr), "expected error %v, got %v", tc.wantErr, err)
				assert.Equal(t, tc.want, got)
				return
			}

			require.NoError(t, err)
			assert.Equal(t, tc.want, got)
		})
	}
}

func TestRouter_Charge_AutoRouting(t *testing.T) {
	t.Parallel()

	mpesaGW := &stubGateway{name: "mpesa"}
	airtelGW := &stubGateway{name: "airtel"}
	fallbackGW := &stubGateway{name: "pesapal"}

	router := telco.NewRouter(
		telco.WithSafaricom(mpesaGW),
		telco.WithAirtel(airtelGW),
		telco.WithFallback(fallbackGW),
	)
	assert.Equal(t, "telco-router", router.Name())

	ctx := context.Background()

	// Safaricom number routes to M-Pesa
	resp, err := router.Charge(ctx, &paykit.ChargeRequest{
		Amount: paykit.NewKES(100),
		Phone:  "0712 345 678",
	})
	require.NoError(t, err)
	assert.Equal(t, "mpesa-tx-1", resp.TransactionID)
	assert.Equal(t, 1, mpesaGW.chargeCalls)
	assert.Equal(t, 0, airtelGW.chargeCalls)

	// Airtel number routes to Airtel Money
	resp, err = router.Charge(ctx, &paykit.ChargeRequest{
		Amount: paykit.NewKES(250),
		Phone:  "+254733123456",
	})
	require.NoError(t, err)
	assert.Equal(t, "airtel-tx-1", resp.TransactionID)
	assert.Equal(t, 1, airtelGW.chargeCalls)

	// Unknown Kenyan telco (e.g. Telkom 077x) routes to fallback
	resp, err = router.Charge(ctx, &paykit.ChargeRequest{
		Amount: paykit.NewKES(500),
		Phone:  "0770123456",
	})
	require.NoError(t, err)
	assert.Equal(t, "pesapal-tx-1", resp.TransactionID)
	assert.Equal(t, 1, fallbackGW.chargeCalls)
}

func TestRouter_Charge_Errors(t *testing.T) {
	t.Parallel()

	mpesaGW := &stubGateway{name: "mpesa"}
	router := telco.NewRouter(telco.WithSafaricom(mpesaGW))
	ctx := context.Background()

	t.Run("nil request", func(t *testing.T) {
		t.Parallel()
		_, err := router.Charge(ctx, nil)
		require.ErrorIs(t, err, telco.ErrNilRequest)
	})

	t.Run("invalid phone", func(t *testing.T) {
		t.Parallel()
		_, err := router.Charge(ctx, &paykit.ChargeRequest{Phone: "invalid"})
		require.ErrorIs(t, err, paykit.ErrInvalidPhoneNumberSentinel)
	})

	t.Run("unsupported telco without fallback", func(t *testing.T) {
		t.Parallel()
		_, err := router.Charge(ctx, &paykit.ChargeRequest{Phone: "0770123456"})
		require.ErrorIs(t, err, telco.ErrUnsupportedTelco)
	})

	t.Run("missing gateway for detected telco", func(t *testing.T) {
		t.Parallel()
		_, err := router.Charge(ctx, &paykit.ChargeRequest{Phone: "0733123456"})
		require.ErrorIs(t, err, telco.ErrGatewayNotConfigured)
	})
}

func TestRouter_Disburse_And_MetadataRouting(t *testing.T) {
	t.Parallel()

	mpesaDisburser := &stubDisburserGateway{stubGateway: stubGateway{name: "mpesa"}}
	airtelNonDisburser := &stubGateway{name: "airtel"}

	router := telco.NewRouter(
		telco.WithSafaricom(mpesaDisburser),
		telco.WithAirtel(airtelNonDisburser),
	)
	ctx := context.Background()

	// Disburse succeeds when target gateway implements paykit.Disburser
	dResp, err := router.Disburse(ctx, &paykit.DisbursementRequest{
		Amount: paykit.NewKES(100),
		Phone:  "0722000001",
	})
	require.NoError(t, err)
	assert.Equal(t, "mpesa-b2c-1", dResp.TransactionID)
	assert.Equal(t, 1, mpesaDisburser.disburseCalls)

	// Disburse fails clearly when target gateway does not implement paykit.Disburser
	_, err = router.Disburse(ctx, &paykit.DisbursementRequest{
		Amount: paykit.NewKES(100),
		Phone:  "0733000001",
	})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "does not support disbursements")

	// QueryStatus and Refund route via Metadata["telco"]
	_, err = router.QueryStatus(ctx, &paykit.StatusRequest{
		TransactionID: "tx-1",
		Metadata:      map[string]string{"telco": "safaricom"},
	})
	require.NoError(t, err)
	assert.Equal(t, 1, mpesaDisburser.statusCalls)

	_, err = router.Refund(ctx, &paykit.RefundRequest{
		TransactionID: "tx-1",
		Metadata:      map[string]string{"telco": "airtel"},
	})
	require.NoError(t, err)
	assert.Equal(t, 1, airtelNonDisburser.refundCalls)

	// Missing metadata without fallback returns ErrGatewayNotConfigured
	_, err = router.QueryStatus(ctx, &paykit.StatusRequest{TransactionID: "tx-1"})
	require.ErrorIs(t, err, telco.ErrGatewayNotConfigured)
}
