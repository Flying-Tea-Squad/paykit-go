package mpesa

import (
	"encoding/json"
	"errors"
)

// STKPushRequest encapsulates parameters required to initiate an STK Push (Lipa Na M-Pesa Online) customer charge.
type STKPushRequest struct {
	IdempotencyKey    string `json:"-"`                 // Optional caller-defined key sent in the Idempotency-Key header to safely retry this request.
	BusinessShortCode string `json:"BusinessShortCode"` // Business short code that receives the STK Push payment.
	Password          string `json:"Password"`          // Daraja password derived from the business short code, passkey, and timestamp; Gateway constructs it when using the high-level API.
	Timestamp         string `json:"Timestamp"`         // Request timestamp in Daraja's YYYYMMDDHHmmss format.
	TransactionType   string `json:"TransactionType"`   // Daraja transaction type, such as CustomerPayBillOnline or CustomerBuyGoodsOnline.
	Amount            int    `json:"Amount"`            // Payment amount in whole Kenyan shillings, as required by Daraja.
	PartyA            string `json:"PartyA"`            // Customer phone number sending the payment, in 254XXXXXXXXX format.
	PartyB            string `json:"PartyB"`            // Identifier of the receiving party; for STK Push this is the business short code.
	PhoneNumber       string `json:"PhoneNumber"`       // Customer phone number that receives the STK Push prompt, in 254XXXXXXXXX format.
	CallBackURL       string `json:"CallBackURL"`       // HTTPS endpoint that receives the asynchronous STK Push result.
	AccountReference  string `json:"AccountReference"`  // Reference shown on the customer prompt and associated with the payment.
	TransactionDesc   string `json:"TransactionDesc"`   // Human-readable description of the payment shown to the customer.
}

// STKPushResponse represents Daraja's immediate synchronous response to an STK Push initiation.
type STKPushResponse struct {
	MerchantRequestID   string `json:"MerchantRequestID"`   // Merchant request identifier returned by Daraja for the transaction.
	CheckoutRequestID   string `json:"CheckoutRequestID"`   // Checkout identifier used to query an STK Push transaction status.
	ResponseCode        string `json:"ResponseCode"`        // Daraja response code for the immediate API acknowledgement.
	ResponseDescription string `json:"ResponseDescription"` // Human-readable description of the immediate API response.
	CustomerMessage     string `json:"CustomerMessage"`     // Message suitable for showing to the customer about the STK Push request.
}

// STKPushQueryRequest encapsulates parameters required to query the status of an STK Push transaction.
type STKPushQueryRequest struct {
	IdempotencyKey    string `json:"-"`                 // Optional caller-defined key sent in the Idempotency-Key header to safely retry this request.
	BusinessShortCode string `json:"BusinessShortCode"` // Business short code that receives the STK Push payment.
	Password          string `json:"Password"`          // Daraja password derived from the business short code, passkey, and timestamp; Gateway constructs it when using the high-level API.
	Timestamp         string `json:"Timestamp"`         // Request timestamp in Daraja's YYYYMMDDHHmmss format.
	CheckoutRequestID string `json:"CheckoutRequestID"` // Checkout identifier used to query an STK Push transaction status.
}

// STKPushQueryResponse represents Daraja's response to an STK Push query request.
type STKPushQueryResponse struct {
	ResponseCode        string `json:"ResponseCode"`        // Daraja response code for the immediate API acknowledgement.
	ResponseDescription string `json:"ResponseDescription"` // Human-readable description of the immediate API response.
	MerchantRequestID   string `json:"MerchantRequestID"`   // Merchant request identifier returned by Daraja for the transaction.
	CheckoutRequestID   string `json:"CheckoutRequestID"`   // Checkout identifier used to query an STK Push transaction status.
	ResultCode          string `json:"ResultCode"`          // Numeric result code for the completed operation; zero indicates success and non-zero values indicate failure or cancellation.
	ResultDesc          string `json:"ResultDesc"`          // Human-readable description of the completed operation result.
}

// C2BRegisterRequest encapsulates configuration parameters for registering C2B validation and confirmation URLs.
type C2BRegisterRequest struct {
	IdempotencyKey  string `json:"-"`               // Optional caller-defined key sent in the Idempotency-Key header to safely retry this request.
	ShortCode       string `json:"ShortCode"`       // Business short code to register for C2B notifications or use in a sandbox simulation.
	ResponseType    string `json:"ResponseType"`    // Action Daraja takes when a validation request times out, such as Completed or Cancelled.
	ConfirmationURL string `json:"ConfirmationURL"` // HTTPS endpoint that receives C2B payment confirmations.
	ValidationURL   string `json:"ValidationURL"`   // HTTPS endpoint that receives C2B validation requests before a payment is accepted.
}

// C2BRegisterResponse represents the response returned by the Daraja C2B URL registration endpoint.
type C2BRegisterResponse struct {
	OriginatorConversationID string `json:"OriginatorConversationID"` // Conversation identifier generated by the originator and returned by Daraja.
	ConversationID           string `json:"ConversationID"`           // Daraja conversation identifier for the request.
	ResponseCode             string `json:"ResponseCode,omitempty"`   // Daraja response code for the immediate API acknowledgement.
	ResponseDescription      string `json:"ResponseDescription"`      // Human-readable description of the immediate API response.
}

// UnmarshalJSON unmarshals C2BRegisterResponse from JSON, supporting both Daraja's
// known typo "OriginatorCoversationID" and the standard "OriginatorConversationID".
func (r *C2BRegisterResponse) UnmarshalJSON(data []byte) error {
	if r == nil {
		return errors.New("mpesa: UnmarshalJSON on nil *C2BRegisterResponse")
	}
	resp, err := unmarshalC2BResponse(data)
	if err != nil {
		return err
	}
	*r = C2BRegisterResponse(resp)
	return nil
}

// C2BSimulateRequest encapsulates parameters to simulate a C2B transaction in sandbox environments.
type C2BSimulateRequest struct {
	IdempotencyKey string `json:"-"`             // Optional caller-defined key sent in the Idempotency-Key header to safely retry this request.
	ShortCode      string `json:"ShortCode"`     // Business short code to register for C2B notifications or use in a sandbox simulation.
	CommandID      string `json:"CommandID"`     // Daraja command identifier selecting the operation to perform.
	Amount         int    `json:"Amount"`        // Payment amount in whole Kenyan shillings, as required by Daraja.
	Msisdn         string `json:"Msisdn"`        // Customer phone number for a simulated C2B payment, in 254XXXXXXXXX format.
	BillRefNumber  string `json:"BillRefNumber"` // Account or bill reference attached to the C2B transaction.
}

// CB2SimulateRequest is a backward-compatible alias for C2BSimulateRequest.
//
// Deprecated: CB2SimulateRequest is a deprecated alias for C2BSimulateRequest. Use C2BSimulateRequest instead.
type CB2SimulateRequest = C2BSimulateRequest

// C2BSimulateResponse represents the response returned by the Daraja C2B sandbox simulation endpoint.
type C2BSimulateResponse struct {
	OriginatorConversationID string `json:"OriginatorConversationID"` // Conversation identifier generated by the originator and returned by Daraja.
	ConversationID           string `json:"ConversationID"`           // Daraja conversation identifier for the request.
	ResponseCode             string `json:"ResponseCode,omitempty"`   // Daraja response code for the immediate API acknowledgement.
	ResponseDescription      string `json:"ResponseDescription"`      // Human-readable description of the immediate API response.
}

// UnmarshalJSON unmarshals C2BSimulateResponse from JSON, supporting both Daraja's
// known typo "OriginatorCoversationID" and the standard "OriginatorConversationID".
func (r *C2BSimulateResponse) UnmarshalJSON(data []byte) error {
	if r == nil {
		return errors.New("mpesa: UnmarshalJSON on nil *C2BSimulateResponse")
	}
	resp, err := unmarshalC2BResponse(data)
	if err != nil {
		return err
	}
	*r = C2BSimulateResponse(resp)
	return nil
}

// c2bResponse is an unexported common response structure used to deduplicate
// custom unmarshaling logic between C2BRegisterResponse and C2BSimulateResponse.
type c2bResponse struct {
	OriginatorConversationID string `json:"OriginatorConversationID"`
	ConversationID           string `json:"ConversationID"`
	ResponseCode             string `json:"ResponseCode,omitempty"`
	ResponseDescription      string `json:"ResponseDescription"`
}

func unmarshalC2BResponse(data []byte) (c2bResponse, error) {
	var resp c2bResponse
	type Alias c2bResponse
	aux := struct {
		OriginatorCoversationID string `json:"OriginatorCoversationID"`
		*Alias
	}{
		Alias: (*Alias)(&resp),
	}
	if err := json.Unmarshal(data, &aux); err != nil {
		return c2bResponse{}, err
	}
	if resp.OriginatorConversationID == "" && aux.OriginatorCoversationID != "" {
		resp.OriginatorConversationID = aux.OriginatorCoversationID
	}
	return resp, nil
}

// B2CRequest encapsulates parameters required to initiate a Business-to-Customer (B2C) payout.
type B2CRequest struct {
	IdempotencyKey     string `json:"-"`                  // Optional caller-defined key sent in the Idempotency-Key header to safely retry this request.
	InitiatorName      string `json:"InitiatorName"`      // Daraja API initiator username authorized to make B2C, status, reversal, or balance requests.
	SecurityCredential string `json:"SecurityCredential"` // Encrypted initiator credential required by authenticated Daraja operations.
	CommandID          string `json:"CommandID"`          // Daraja command identifier selecting the operation to perform.
	Amount             int    `json:"Amount"`             // Payment amount in whole Kenyan shillings, as required by Daraja.
	PartyA             string `json:"PartyA"`             // Business short code from which the B2C payout is sent.
	PartyB             string `json:"PartyB"`             // Customer phone number receiving the B2C payout, in 254XXXXXXXXX format.
	Remarks            string `json:"Remarks"`            // Human-readable remarks for the operation.
	QueueTimeOutURL    string `json:"QueueTimeOutURL"`    // HTTPS endpoint notified when Daraja cannot process an asynchronous request before its timeout.
	ResultURL          string `json:"ResultURL"`          // HTTPS endpoint that receives the asynchronous operation result.
	Occasion           string `json:"Occasion,omitempty"` // Optional additional reference or occasion for the operation.
}

// B2CResponse represents Daraja's immediate acknowledgment of a B2C payment request.
type B2CResponse struct {
	ConversationID           string `json:"ConversationID"`           // Daraja conversation identifier for the request.
	OriginatorConversationID string `json:"OriginatorConversationID"` // Conversation identifier generated by the originator and returned by Daraja.
	ResponseCode             string `json:"ResponseCode"`             // Daraja response code for the immediate API acknowledgement.
	ResponseDescription      string `json:"ResponseDescription"`      // Human-readable description of the immediate API response.
}

// StatusRequest encapsulates parameters required to query the status of an M-Pesa transaction via the transaction status endpoint.
type StatusRequest struct {
	IdempotencyKey         string `json:"-"`                      // Optional caller-defined key sent in the Idempotency-Key header to safely retry this request.
	Initiator              string `json:"Initiator"`              // Daraja API initiator username authorized to query the transaction status.
	SecurityCredential     string `json:"SecurityCredential"`     // Encrypted initiator credential required by authenticated Daraja operations.
	CommandID              string `json:"CommandID"`              // Daraja command identifier selecting the operation to perform.
	TransactionID          string `json:"TransactionID"`          // M-Pesa transaction identifier to query or reverse.
	OriginalConversationID string `json:"OriginalConversationID"` // Original conversation identifier associated with the transaction being queried.
	PartyA                 string `json:"PartyA"`                 // Business short code or other identifier associated with the transaction status request.
	IdentifierType         string `json:"IdentifierType"`         // Daraja identifier type for PartyA, such as 4 for a business short code.
	ResultURL              string `json:"ResultURL"`              // HTTPS endpoint that receives the asynchronous operation result.
	QueueTimeOutURL        string `json:"QueueTimeOutURL"`        // HTTPS endpoint notified when Daraja cannot process an asynchronous request before its timeout.
	Remarks                string `json:"Remarks"`                // Human-readable remarks for the operation.
	Occasion               string `json:"Occasion,omitempty"`     // Optional additional reference or occasion for the operation.
}

// StatusResponse represents Daraja's immediate acknowledgment of a transaction status query request.
type StatusResponse struct {
	OriginatorConversationID string `json:"OriginatorConversationID"` // Conversation identifier generated by the originator and returned by Daraja.
	ConversationID           string `json:"ConversationID"`           // Daraja conversation identifier for the request.
	ResponseCode             string `json:"ResponseCode"`             // Daraja response code for the immediate API acknowledgement.
	ResponseDescription      string `json:"ResponseDescription"`      // Human-readable description of the immediate API response.
}

// ReversalRequest encapsulates parameters required to initiate an M-Pesa transaction reversal.
type ReversalRequest struct {
	IdempotencyKey         string `json:"-"`                      // Optional caller-defined key sent in the Idempotency-Key header to safely retry this request.
	Initiator              string `json:"Initiator"`              // Daraja API initiator username authorized to query the transaction status.
	SecurityCredential     string `json:"SecurityCredential"`     // Encrypted initiator credential required by authenticated Daraja operations.
	CommandID              string `json:"CommandID"`              // Daraja command identifier; use TransactionReversal for a reversal.
	TransactionID          string `json:"TransactionID"`          // M-Pesa transaction identifier to query or reverse.
	Amount                 int    `json:"Amount"`                 // Payment amount in whole Kenyan shillings, as required by Daraja.
	ReceiverParty          string `json:"ReceiverParty"`          // Daraja party identifier for the receiver of the reversal operation.
	RecieverIdentifierType string `json:"RecieverIdentifierType"` // Receiver identifier type; the misspelled field name is preserved to match Daraja's JSON schema.
	ResultURL              string `json:"ResultURL"`              // HTTPS endpoint that receives the asynchronous operation result.
	QueueTimeOutURL        string `json:"QueueTimeOutURL"`        // HTTPS endpoint notified when Daraja cannot process an asynchronous request before its timeout.
	Remarks                string `json:"Remarks"`                // Human-readable remarks for the operation.
	Occasion               string `json:"Occasion,omitempty"`     // Optional additional reference or occasion for the operation.
}

// ReversalResponse represents Daraja's immediate acknowledgment of a reversal request.
type ReversalResponse struct {
	ConversationID           string `json:"ConversationID"`           // Daraja conversation identifier for the request.
	OriginatorConversationID string `json:"OriginatorConversationID"` // Conversation identifier generated by the originator and returned by Daraja.
	ResponseCode             string `json:"ResponseCode"`             // Daraja response code for the immediate API acknowledgement.
	ResponseDescription      string `json:"ResponseDescription"`      // Human-readable description of the immediate API response.
}

// BalanceRequest initiates a real-time query of your M-PESA account balances.
type BalanceRequest struct {
	IdempotencyKey     string `json:"-"`                  // Optional caller-defined key sent in the Idempotency-Key header to safely retry this request.
	Initiator          string `json:"Initiator"`          // Daraja API initiator username authorized to query the transaction status.
	SecurityCredential string `json:"SecurityCredential"` // Encrypted initiator credential required by authenticated Daraja operations.
	CommandID          string `json:"CommandID"`          // Daraja command identifier; use AccountBalance for a balance query.
	PartyA             string `json:"PartyA"`             // Organization short code whose M-Pesa account balance is queried.
	IdentifierType     string `json:"IdentifierType"`     // Daraja identifier type for PartyA, such as 4 for a business short code.
	Remarks            string `json:"Remarks"`            // Human-readable remarks for the operation.
	QueueTimeOutURL    string `json:"QueueTimeOutURL"`    // HTTPS endpoint notified when Daraja cannot process an asynchronous request before its timeout.
	ResultURL          string `json:"ResultURL"`          // HTTPS endpoint that receives the asynchronous operation result.
}

// BalanceResponse represents Daraja's immediate synchronous acknowledgment.
type BalanceResponse struct {
	OriginatorConversationID string `json:"OriginatorConversationID"` // Conversation identifier generated by the originator and returned by Daraja.
	ConversationID           string `json:"ConversationID"`           // Daraja conversation identifier for the request.
	ResponseCode             string `json:"ResponseCode"`             // Daraja response code for the immediate API acknowledgement.
	ResponseDescription      string `json:"ResponseDescription"`      // Human-readable description of the immediate API response.
}

// DynamicQRRequest encapsulates the configuration for creating an M-PESA dynamic QR code.
type DynamicQRRequest struct {
	IdempotencyKey string `json:"-"`            // Optional caller-defined key sent in the Idempotency-Key header to safely retry this request.
	MerchantName   string `json:"MerchantName"` // Merchant name encoded in the dynamic QR code.
	RefNo          string `json:"RefNo"`        // Merchant reference encoded in the dynamic QR code.
	Amount         uint32 `json:"Amount"`       // Payment amount in whole Kenyan shillings, as required by Daraja.
	TrxCode        string `json:"TrxCode"`      // Daraja transaction code for the QR payload, such as BG, WA, PB, SM, or SB.
	CPI            string `json:"CPI"`          // Credit party identifier encoded in the QR code, such as a short code, MSISDN, or till number.
	Size           string `json:"Size"`         // Dimensions of the generated QR image in pixels.
}

// QRResponse delivers the synchronous payload containing the base64 image data.
type DynamicQRResponse struct {
	ResponseCode        string `json:"ResponseCode"`        // Daraja response code for the immediate API acknowledgement.
	RequestID           string `json:"RequestID"`           // Unique identifier for the dynamic QR generation request.
	ResponseDescription string `json:"ResponseDescription"` // Human-readable description of the immediate API response.
	QRCode              string `json:"QRCode"`              // Base64-encoded QR image returned by Daraja.
}
