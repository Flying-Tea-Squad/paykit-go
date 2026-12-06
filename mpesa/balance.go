package mpesa

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"github.com/Flying-Tea-Squad/paykit-go"
)

const (
	defaultBalanceCommandID = "AccountBalance"
	defaultIdentifierType   = "4"
	defaultBalanceRemarks   = "Account Balance Query"
)

var _ paykit.BalanceChecker = (*Gateway)(nil)

// AccountBalance sends an account balance query to Safaricom Daraja.
//
// Daraja acknowledges the query synchronously with a ConversationID and
// OriginatorConversationID, then delivers the detailed account balance
// breakdown asynchronously to req.ResultURL (or req.QueueTimeOutURL on timeout).
//
// When omitted, CommandID defaults to "AccountBalance", IdentifierType defaults
// to "4" (organization shortcode), and Remarks defaults to "Account Balance Query".
func (c *Client) AccountBalance(ctx context.Context, req BalanceRequest) (*BalanceResponse, error) {
	if strings.TrimSpace(req.Initiator) == "" {
		return nil, errors.New("mpesa: initiator is required for account balance query")
	}
	if strings.TrimSpace(req.SecurityCredential) == "" {
		return nil, errors.New("mpesa: security credential is required for account balance query")
	}
	if strings.TrimSpace(req.PartyA) == "" {
		return nil, errors.New("mpesa: party A (short code) is required for account balance query")
	}
	if strings.TrimSpace(req.ResultURL) == "" {
		return nil, errors.New("mpesa: result URL is required for account balance query")
	}
	if strings.TrimSpace(req.QueueTimeOutURL) == "" {
		return nil, errors.New("mpesa: queue timeout URL is required for account balance query")
	}

	if strings.TrimSpace(req.CommandID) == "" {
		req.CommandID = defaultBalanceCommandID
	}
	if strings.TrimSpace(req.IdentifierType) == "" {
		req.IdentifierType = defaultIdentifierType
	}
	if strings.TrimSpace(req.Remarks) == "" {
		req.Remarks = defaultBalanceRemarks
	}

	var resp BalanceResponse
	if err := c.doAuthenticatedPost(ctx, "/mpesa/accountbalance/v1/query", req, req.IdempotencyKey, &resp); err != nil {
		return nil, err
	}

	return &resp, nil
}

// CheckBalance queries the M-Pesa organization account balance via Daraja.
//
// Configuration fields (InitiatorName, SecurityCredential, BusinessShortCode,
// ResultURL, and QueueTimeOutURL) are loaded from the gateway's Config and can be
// overridden per request using req.Metadata keys: "initiator",
// "security_credential", "party_a", "identifier_type", "result_url",
// "queue_timeout_url", and "remarks".
//
// Because Daraja processes account balance queries asynchronously, a successful
// response indicates that the query was accepted (ResponseCode "0") and carries
// ConversationID and OriginatorConversationID in Metadata while the actual ledger
// balances are delivered asynchronously to ResultURL.
func (g *Gateway) CheckBalance(ctx context.Context, req *paykit.BalanceRequest) (*paykit.BalanceResponse, error) {
	if req == nil {
		return nil, errors.New("mpesa: balance request cannot be nil")
	}

	if cur := strings.ToUpper(strings.TrimSpace(req.Currency)); cur != "" && cur != "KES" {
		return nil, fmt.Errorf("mpesa: unsupported currency %q (only KES is supported)", req.Currency)
	}

	initiator := resolveMetadataOverride(g.cfg.InitiatorName, req.Metadata, "initiator")
	if strings.TrimSpace(initiator) == "" {
		return nil, errors.New("mpesa: initiator is required for account balance query")
	}

	cred := resolveMetadataOverride(g.cfg.SecurityCredential, req.Metadata, "security_credential")
	if strings.TrimSpace(cred) == "" {
		return nil, errors.New("mpesa: security credential is required for account balance query")
	}

	partyA := resolveMetadataOverride(g.cfg.BusinessShortCode, req.Metadata, "party_a")
	if strings.TrimSpace(partyA) == "" {
		return nil, errors.New("mpesa: party A (short code) is required for account balance query")
	}

	resultURL := resolveMetadataOverride(g.cfg.ResultURL, req.Metadata, "result_url")
	if strings.TrimSpace(resultURL) == "" {
		return nil, errors.New("mpesa: result URL is required for account balance query")
	}

	timeoutURL := resolveMetadataOverride(g.cfg.QueueTimeOutURL, req.Metadata, "queue_timeout_url")
	if strings.TrimSpace(timeoutURL) == "" {
		return nil, errors.New("mpesa: queue timeout URL is required for account balance query")
	}

	identifierType := resolveMetadataOverride("", req.Metadata, "identifier_type")
	remarks := resolveMetadataOverride("", req.Metadata, "remarks")

	balReq := BalanceRequest{
		IdempotencyKey:     req.IdempotencyKey,
		Initiator:          initiator,
		SecurityCredential: cred,
		PartyA:             partyA,
		IdentifierType:     identifierType,
		Remarks:            remarks,
		QueueTimeOutURL:    timeoutURL,
		ResultURL:          resultURL,
	}

	balResp, err := g.client.AccountBalance(ctx, balReq)
	if err != nil {
		return nil, fmt.Errorf("mpesa: account balance query failed: %w", err)
	}

	rawJSON, _ := json.Marshal(balResp)

	return &paykit.BalanceResponse{
		Success: balResp.ResponseCode == "0",
		Message: balResp.ResponseDescription,
		Raw:     rawJSON,
		Metadata: map[string]any{
			"conversationID":           balResp.ConversationID,
			"originatorConversationID": balResp.OriginatorConversationID,
			"responseCode":             balResp.ResponseCode,
		},
	}, nil
}

func resolveMetadataOverride(fallback string, metadata map[string]string, key string) string {
	if metadata != nil && strings.TrimSpace(metadata[key]) != "" {
		return metadata[key]
	}
	return fallback
}
