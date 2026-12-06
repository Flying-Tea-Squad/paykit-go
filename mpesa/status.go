package mpesa

import (
	"context"
	"errors"
	"strings"
)

const (
	defaultStatusCommandID = "TransactionStatusQuery"
	defaultStatusRemarks   = "Transaction Status Query"
)

// TransactionStatus queries the processing state of an M-Pesa transaction via
// Safaricom Daraja's transaction status endpoint (/mpesa/transactionstatus/v1/query).
//
// Callers must provide Initiator, SecurityCredential, PartyA, ResultURL,
// QueueTimeOutURL, and at least one of TransactionID or OriginalConversationID.
//
// Daraja acknowledges the query synchronously and delivers the detailed
// transaction status asynchronously to req.ResultURL (or req.QueueTimeOutURL on
// timeout). When omitted, CommandID defaults to "TransactionStatusQuery",
// IdentifierType defaults to "4" (organization shortcode), and Remarks defaults
// to "Transaction Status Query".
func (c *Client) TransactionStatus(ctx context.Context, req StatusRequest) (*StatusResponse, error) {
	if strings.TrimSpace(req.Initiator) == "" {
		return nil, errors.New("mpesa: initiator is required for transaction status query")
	}
	if strings.TrimSpace(req.SecurityCredential) == "" {
		return nil, errors.New("mpesa: security credential is required for transaction status query")
	}
	if strings.TrimSpace(req.PartyA) == "" {
		return nil, errors.New("mpesa: party A (short code) is required for transaction status query")
	}
	if strings.TrimSpace(req.ResultURL) == "" {
		return nil, errors.New("mpesa: result URL is required for transaction status query")
	}
	if strings.TrimSpace(req.QueueTimeOutURL) == "" {
		return nil, errors.New("mpesa: queue timeout URL is required for transaction status query")
	}
	if strings.TrimSpace(req.TransactionID) == "" && strings.TrimSpace(req.OriginalConversationID) == "" {
		return nil, errors.New("mpesa: transaction ID or original conversation ID is required for transaction status query")
	}

	if strings.TrimSpace(req.CommandID) == "" {
		req.CommandID = defaultStatusCommandID
	}
	if strings.TrimSpace(req.IdentifierType) == "" {
		req.IdentifierType = defaultIdentifierType
	}
	if strings.TrimSpace(req.Remarks) == "" {
		req.Remarks = defaultStatusRemarks
	}

	var resp StatusResponse
	if err := c.doAuthenticatedPost(ctx, "/mpesa/transactionstatus/v1/query", req, req.IdempotencyKey, &resp); err != nil {
		return nil, err
	}

	return &resp, nil
}
