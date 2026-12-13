package httpclient

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"laguna-escondida/backend/internal/domain/dto"
	domainError "laguna-escondida/backend/internal/domain/error"
	"laguna-escondida/backend/internal/platform/config"

	"github.com/shopspring/decimal"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func createTestClient(server *httptest.Server) *ElectronicInvoiceClient {
	cfg := config.ElectronicInvoice{
		URL:      server.URL,
		User:     "testuser",
		Password: "testpass",
	}

	httpClient := &Client{
		Client: server.Client(),
	}

	return NewElectronicInvoiceClient(cfg, httpClient)
}

func createTestBill() *dto.Bill {
	description := "Test Description"

	return &dto.Bill{
		ID:             "bill-123",
		TotalAmount:    decimal.NewFromFloat(100.00),
		DiscountAmount: decimal.NewFromFloat(10.00),
		TaxAmount:      decimal.NewFromFloat(19.00),
		PayAmount:      decimal.NewFromFloat(109.00),
		Customer: &dto.Customer{
			DocumentNumber: "123456789",
			DocumentType:   dto.DocumentTypeNationalIdentificationNumber,
			Name:           "Test Customer",
			Email:          "test@example.com",
		},
		Products: []dto.BillProduct{
			{
				ProductID:   "prod-1",
				Name:        "Test Product",
				Quantity:    2,
				UnitPrice:   decimal.NewFromFloat(50.00),
				Description: &description,
				Category:    "Test Category",
				Code:        "SKU-001",
				Taxes: []dto.InvoiceTax{
					{TaxCode: dto.TaxCodeVAT, TaxAmount: "19.00", Percent: "19"},
				},
			},
		},
	}
}

func createSuccessResponse() invoiceResponse {
	return invoiceResponse{
		InvoiceResult: invoiceResult{
			Status: invoiceStatus{
				Code: 200,
				Text: "Success",
			},
			Document: invoiceDocument{
				Tascode: "TAS123456",
				CUFE:    "CUFE123456789",
			},
		},
	}
}

// Create Method Tests

func TestCreate_Success(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, "POST", r.Method)
		assert.Equal(t, "/facturacion.v30/invoice/", r.URL.Path)
		assert.Equal(t, "application/json", r.Header.Get("Content-Type"))
		assert.NotEmpty(t, r.Header.Get("Authorization"))

		response := createSuccessResponse()
		w.Header().Set("Content-Type", "application/json")
		err := json.NewEncoder(w).Encode(response)
		require.NoError(t, err)
	}))
	defer server.Close()

	client := createTestClient(server)

	req := &dto.CreateElectronicInvoiceRequest{
		Prefix:      "FE",
		Consecutive: 1001,
		PaymentCode: dto.ElectronicInvoicePaymentCodeCash,
		Bill:        createTestBill(),
	}

	resp, err := client.Create(context.Background(), req)

	require.NoError(t, err)
	assert.Equal(t, "TAS123456", resp.Tascode)
	assert.Equal(t, "CUFE123456789", resp.CUFE)
}

func TestCreate_SuccessWithDefaultCustomer(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var reqBody invoiceRequest
		err := json.NewDecoder(r.Body).Decode(&reqBody)
		require.NoError(t, err)

		assert.Equal(t, "222222222222", reqBody.Invoice.Customer.DocumentNumber)
		assert.Equal(t, "consumidor final", reqBody.Invoice.Customer.Name)
		assert.Equal(t, "noenviar@noenviar.com", reqBody.Invoice.Customer.Email)

		response := createSuccessResponse()
		w.Header().Set("Content-Type", "application/json")
		err = json.NewEncoder(w).Encode(response)
		require.NoError(t, err)
	}))
	defer server.Close()

	client := createTestClient(server)

	bill := createTestBill()
	bill.Customer = nil

	req := &dto.CreateElectronicInvoiceRequest{
		Prefix:      "FE",
		Consecutive: 1001,
		PaymentCode: dto.ElectronicInvoicePaymentCodeCash,
		Bill:        bill,
	}

	resp, err := client.Create(context.Background(), req)

	require.NoError(t, err)
	assert.NotNil(t, resp)
}

func TestCreate_SuccessWithNITCustomer(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var reqBody invoiceRequest
		err := json.NewDecoder(r.Body).Decode(&reqBody)
		require.NoError(t, err)

		assert.Equal(t, "31", reqBody.Invoice.Customer.DocumentType)
		assert.Equal(t, "1", reqBody.Invoice.Customer.AdditionalAccountID)

		response := createSuccessResponse()
		w.Header().Set("Content-Type", "application/json")
		err = json.NewEncoder(w).Encode(response)
		require.NoError(t, err)
	}))
	defer server.Close()

	client := createTestClient(server)

	bill := createTestBill()
	bill.Customer.DocumentType = dto.DocumentTypeNIT

	req := &dto.CreateElectronicInvoiceRequest{
		Prefix:      "FE",
		Consecutive: 1001,
		PaymentCode: dto.ElectronicInvoicePaymentCodeCash,
		Bill:        bill,
	}

	resp, err := client.Create(context.Background(), req)

	require.NoError(t, err)
	assert.NotNil(t, resp)
}

func TestCreate_HTTPError(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
		_, err := w.Write([]byte("Internal Server Error"))
		require.NoError(t, err)
	}))
	defer server.Close()

	client := createTestClient(server)

	req := &dto.CreateElectronicInvoiceRequest{
		Prefix:      "FE",
		Consecutive: 1001,
		PaymentCode: dto.ElectronicInvoicePaymentCodeCash,
		Bill:        createTestBill(),
	}

	resp, err := client.Create(context.Background(), req)

	assert.Nil(t, resp)
	assert.Error(t, err)
	assert.Contains(t, err.Error(), "invoice API returned status 500")
}

func TestCreate_APIError(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		response := invoiceResponse{
			InvoiceResult: invoiceResult{
				Status: invoiceStatus{
					Code: 400,
					Text: "Invalid invoice data",
				},
			},
		}
		w.Header().Set("Content-Type", "application/json")
		err := json.NewEncoder(w).Encode(response)
		require.NoError(t, err)
	}))
	defer server.Close()

	client := createTestClient(server)

	req := &dto.CreateElectronicInvoiceRequest{
		Prefix:      "FE",
		Consecutive: 1001,
		PaymentCode: dto.ElectronicInvoicePaymentCodeCash,
		Bill:        createTestBill(),
	}

	resp, err := client.Create(context.Background(), req)

	assert.Nil(t, resp)
	assert.Error(t, err)
	assert.Contains(t, err.Error(), "Invalid invoice data")
}

func TestCreate_InvalidJSONResponse(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, err := w.Write([]byte("invalid json"))
		require.NoError(t, err)
	}))
	defer server.Close()

	client := createTestClient(server)

	req := &dto.CreateElectronicInvoiceRequest{
		Prefix:      "FE",
		Consecutive: 1001,
		PaymentCode: dto.ElectronicInvoicePaymentCodeCash,
		Bill:        createTestBill(),
	}

	resp, err := client.Create(context.Background(), req)

	assert.Nil(t, resp)
	assert.Error(t, err)
	assert.Contains(t, err.Error(), "failed to unmarshal response")
}

func TestCreate_ProductWithEmptyCategory(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var reqBody invoiceRequest
		err := json.NewDecoder(r.Body).Decode(&reqBody)
		require.NoError(t, err)

		// When category is empty, Brand and Model should be set to "unknown"
		assert.Equal(t, "unknown", reqBody.Invoice.Items[0].Brand)
		assert.Equal(t, "unknown", reqBody.Invoice.Items[0].Model)

		response := createSuccessResponse()
		w.Header().Set("Content-Type", "application/json")
		err = json.NewEncoder(w).Encode(response)
		require.NoError(t, err)
	}))
	defer server.Close()

	client := createTestClient(server)

	bill := createTestBill()
	bill.Products[0].Category = ""

	req := &dto.CreateElectronicInvoiceRequest{
		Prefix:      "FE",
		Consecutive: 1001,
		PaymentCode: dto.ElectronicInvoicePaymentCodeCash,
		Bill:        bill,
	}

	resp, err := client.Create(context.Background(), req)

	require.NoError(t, err)
	assert.NotNil(t, resp)
}

func TestCreate_ProductCategoryUsedAsBrandAndModel(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var reqBody invoiceRequest
		err := json.NewDecoder(r.Body).Decode(&reqBody)
		require.NoError(t, err)

		// Category should be used for both Brand and Model
		assert.Equal(t, "Test Category", reqBody.Invoice.Items[0].Brand)
		assert.Equal(t, "Test Category", reqBody.Invoice.Items[0].Model)

		response := createSuccessResponse()
		w.Header().Set("Content-Type", "application/json")
		err = json.NewEncoder(w).Encode(response)
		require.NoError(t, err)
	}))
	defer server.Close()

	client := createTestClient(server)

	req := &dto.CreateElectronicInvoiceRequest{
		Prefix:      "FE",
		Consecutive: 1001,
		PaymentCode: dto.ElectronicInvoicePaymentCodeCash,
		Bill:        createTestBill(),
	}

	resp, err := client.Create(context.Background(), req)

	require.NoError(t, err)
	assert.NotNil(t, resp)
}

func TestCreate_ProductWithEmptyName(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var reqBody invoiceRequest
		err := json.NewDecoder(r.Body).Decode(&reqBody)
		require.NoError(t, err)

		assert.Equal(t, "unknown", reqBody.Invoice.Items[0].Description)

		response := createSuccessResponse()
		w.Header().Set("Content-Type", "application/json")
		err = json.NewEncoder(w).Encode(response)
		require.NoError(t, err)
	}))
	defer server.Close()

	client := createTestClient(server)

	bill := createTestBill()
	bill.Products[0].Name = ""

	req := &dto.CreateElectronicInvoiceRequest{
		Prefix:      "FE",
		Consecutive: 1001,
		PaymentCode: dto.ElectronicInvoicePaymentCodeCash,
		Bill:        bill,
	}

	resp, err := client.Create(context.Background(), req)

	require.NoError(t, err)
	assert.NotNil(t, resp)
}

func TestCreate_WithAllowances(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var reqBody invoiceRequest
		err := json.NewDecoder(r.Body).Decode(&reqBody)
		require.NoError(t, err)

		require.Len(t, reqBody.Invoice.Items[0].Allowance, 1)
		assert.Equal(t, "false", reqBody.Invoice.Items[0].Allowance[0].Charge)
		assert.Equal(t, "00", reqBody.Invoice.Items[0].Allowance[0].ReasonCode)
		assert.Equal(t, "Discount", reqBody.Invoice.Items[0].Allowance[0].Description)

		response := createSuccessResponse()
		w.Header().Set("Content-Type", "application/json")
		err = json.NewEncoder(w).Encode(response)
		require.NoError(t, err)
	}))
	defer server.Close()

	client := createTestClient(server)

	bill := createTestBill()
	bill.Products[0].Allowance = []dto.InvoiceAllowance{
		{
			Charge:      "false",
			ReasonCode:  "00",
			Description: "Discount",
			BaseAmount:  "100.00",
			Amount:      "10.00",
		},
	}

	req := &dto.CreateElectronicInvoiceRequest{
		Prefix:      "FE",
		Consecutive: 1001,
		PaymentCode: dto.ElectronicInvoicePaymentCodeCash,
		Bill:        bill,
	}

	resp, err := client.Create(context.Background(), req)

	require.NoError(t, err)
	assert.NotNil(t, resp)
}

func TestCreate_WithICOTax(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var reqBody invoiceRequest
		err := json.NewDecoder(r.Body).Decode(&reqBody)
		require.NoError(t, err)

		require.Len(t, reqBody.Invoice.Items[0].Taxes, 1)
		assert.Equal(t, "04", reqBody.Invoice.Items[0].Taxes[0].ID)

		response := createSuccessResponse()
		w.Header().Set("Content-Type", "application/json")
		err = json.NewEncoder(w).Encode(response)
		require.NoError(t, err)
	}))
	defer server.Close()

	client := createTestClient(server)

	bill := createTestBill()
	bill.Products[0].Taxes = []dto.InvoiceTax{
		{TaxCode: dto.TaxCodeICO, TaxAmount: "5.00", Percent: "5"},
	}

	req := &dto.CreateElectronicInvoiceRequest{
		Prefix:      "FE",
		Consecutive: 1001,
		PaymentCode: dto.ElectronicInvoicePaymentCodeCash,
		Bill:        bill,
	}

	resp, err := client.Create(context.Background(), req)

	require.NoError(t, err)
	assert.NotNil(t, resp)
}

// Get Method Tests

func TestGet_Success(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, "POST", r.Method)
		assert.Equal(t, "/facturacion.v30/invoice/", r.URL.Path)

		var reqBody verifyStatusRequest
		err := json.NewDecoder(r.Body).Decode(&reqBody)
		require.NoError(t, err)
		assert.Equal(t, "TAS123456", reqBody.VerifyStatus.Tascode)

		response := verifyStatusResponse{
			InvoiceResult: verifyStatusResult{
				Status: invoiceStatus{
					Code: 200,
					Text: "Success",
				},
				Document: verifyStatusDocument{
					PDF: "https://example.com/invoice.pdf",
				},
			},
		}
		w.Header().Set("Content-Type", "application/json")
		err = json.NewEncoder(w).Encode(response)
		require.NoError(t, err)
	}))
	defer server.Close()

	client := createTestClient(server)

	resp, err := client.Get(context.Background(), "TAS123456")

	require.NoError(t, err)
	assert.Equal(t, 200, resp.StatusCode)
	assert.Equal(t, "Success", resp.StatusText)
	assert.Equal(t, "https://example.com/invoice.pdf", resp.PDF)
}

func TestGet_HTTPError(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
		_, err := w.Write([]byte("Internal Server Error"))
		require.NoError(t, err)
	}))
	defer server.Close()

	client := createTestClient(server)

	resp, err := client.Get(context.Background(), "TAS123456")

	assert.Nil(t, resp)
	assert.Error(t, err)
	assert.Contains(t, err.Error(), "invoice API returned status 500")
}

func TestGet_InvalidJSONResponse(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, err := w.Write([]byte("invalid json"))
		require.NoError(t, err)
	}))
	defer server.Close()

	client := createTestClient(server)

	resp, err := client.Get(context.Background(), "TAS123456")

	assert.Nil(t, resp)
	assert.Error(t, err)
	assert.Contains(t, err.Error(), "failed to unmarshal response")
}

// Helper Function Tests

func TestMapTaxCodeToID(t *testing.T) {
	tests := []struct {
		name     string
		taxCode  dto.TaxCode
		expected string
	}{
		{"VAT returns 01", dto.TaxCodeVAT, "01"},
		{"ICO returns 04", dto.TaxCodeICO, "04"},
		{"Unknown returns itself", dto.TaxCode("UNKNOWN"), "UNKNOWN"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := mapTaxCodeToID(tt.taxCode)
			assert.Equal(t, tt.expected, result)
		})
	}
}

func TestMapDocumentTypeToCode(t *testing.T) {
	tests := []struct {
		name         string
		documentType dto.DocumentType
		expected     string
	}{
		{"NIT returns 31", dto.DocumentTypeNIT, "31"},
		{"CC returns 13", dto.DocumentTypeNationalIdentificationNumber, "13"},
		{"Unknown returns 13", dto.DocumentType("UNKNOWN"), "13"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := mapDocumentTypeToCode(tt.documentType)
			assert.Equal(t, tt.expected, result)
		})
	}
}

func TestMapDocumentTypeToAdditionalAccountID(t *testing.T) {
	tests := []struct {
		name         string
		documentType dto.DocumentType
		expected     string
	}{
		{"NIT returns 1", dto.DocumentTypeNIT, "1"},
		{"CC returns 2", dto.DocumentTypeNationalIdentificationNumber, "2"},
		{"Unknown returns 2", dto.DocumentType("UNKNOWN"), "2"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := mapDocumentTypeToAdditionalAccountID(tt.documentType)
			assert.Equal(t, tt.expected, result)
		})
	}
}

// Payment Code Tests

func TestCreate_WithDifferentPaymentCodes(t *testing.T) {
	tests := []struct {
		name        string
		paymentCode dto.ElectronicInvoicePaymentCode
		expected    string
	}{
		{"CreditCard", dto.ElectronicInvoicePaymentCodeCreditCard, "48"},
		{"DebitCard", dto.ElectronicInvoicePaymentCodeDebitCard, "49"},
		{"Cash", dto.ElectronicInvoicePaymentCodeCash, "10"},
		{"TransferCreditBank", dto.ElectronicInvoicePaymentCodeTransferCreditBank, "45"},
		{"TransferDebitInterbank", dto.ElectronicInvoicePaymentCodeTransferDebitInterbank, "46"},
		{"TransferDebitBank", dto.ElectronicInvoicePaymentCodeTransferDebitBank, "47"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				var reqBody invoiceRequest
				err := json.NewDecoder(r.Body).Decode(&reqBody)
				require.NoError(t, err)

				assert.Equal(t, tt.expected, reqBody.Invoice.PaymentCode)

				response := createSuccessResponse()
				w.Header().Set("Content-Type", "application/json")
				err = json.NewEncoder(w).Encode(response)
				require.NoError(t, err)
			}))
			defer server.Close()

			client := createTestClient(server)

			req := &dto.CreateElectronicInvoiceRequest{
				Prefix:      "FE",
				Consecutive: 1001,
				PaymentCode: tt.paymentCode,
				Bill:        createTestBill(),
			}

			resp, err := client.Create(context.Background(), req)

			require.NoError(t, err)
			assert.NotNil(t, resp)
		})
	}
}

func TestCreate_SendsLineBaseAsItemTotal(t *testing.T) {
	var reqBody invoiceRequest
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		require.NoError(t, json.NewDecoder(r.Body).Decode(&reqBody))
		w.Header().Set("Content-Type", "application/json")
		require.NoError(t, json.NewEncoder(w).Encode(createSuccessResponse()))
	}))
	defer server.Close()

	bill := createTestBill()
	bill.TotalAmount = decimal.RequireFromString("99318.52")
	bill.DiscountAmount = decimal.Zero
	bill.TaxAmount = decimal.RequireFromString("7945.48")
	bill.PayAmount = decimal.RequireFromString("107264")
	bill.Products = []dto.BillProduct{{
		ProductID: "prod-1", Name: "Gramo Pescado de Lago", Quantity: 3352, Code: "SKU1",
		UnitPrice: decimal.RequireFromString("29.63"),
		Total:     decimal.RequireFromString("99318.52"),
		Taxes:     []dto.InvoiceTax{{TaxCode: dto.TaxCodeICO, TaxAmount: "7945.48", Percent: "8.00"}},
	}}
	_, err := createTestClient(server).Create(context.Background(), &dto.CreateElectronicInvoiceRequest{
		Prefix: "LAG", Consecutive: 365, PaymentCode: dto.ElectronicInvoicePaymentCodeCash, Bill: bill,
	})
	require.NoError(t, err)

	require.Len(t, reqBody.Invoice.Items, 1)
	item := reqBody.Invoice.Items[0]
	assert.Equal(t, "3352.00", item.Quantity)
	assert.Equal(t, "29.63", item.UnitPrice)
	assert.Equal(t, "99318.52", item.Total, "the line base, not unitPrice × qty (99319.76)")
	assert.Equal(t, []invoiceTax{{ID: "04", TaxAmount: "7945.48", Percent: "8.00"}}, item.Taxes)
	assert.Equal(t, invoiceAmounts{TotalAmount: "99318.52", DiscountAmount: "0.00", TaxAmount: "7945.48", PayAmount: "107264.00"},
		reqBody.Invoice.Amounts)
}

// Payloads cached before lines carried a Total still send unit price × quantity.
func TestCreate_LegacyPayloadWithoutLineTotal(t *testing.T) {
	var reqBody invoiceRequest
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		require.NoError(t, json.NewDecoder(r.Body).Decode(&reqBody))
		w.Header().Set("Content-Type", "application/json")
		require.NoError(t, json.NewEncoder(w).Encode(createSuccessResponse()))
	}))
	defer server.Close()

	_, err := createTestClient(server).Create(context.Background(), &dto.CreateElectronicInvoiceRequest{
		Prefix: "FE", Consecutive: 1, PaymentCode: dto.ElectronicInvoicePaymentCodeCash, Bill: createTestBill(),
	})
	require.NoError(t, err)
	assert.Equal(t, "100.00", reqBody.Invoice.Items[0].Total)
}

// Invoice note tests

func testNoteLines() []dto.InvoiceNoteLine {
	return []dto.InvoiceNoteLine{
		{
			Description:        "Plato",
			Code:               "P1",
			Quantity:           1,
			UnitPriceWithTaxes: decimal.RequireFromString("50000.00"),
			Total:              decimal.RequireFromString("46296.30"),
			TaxAmount:          decimal.RequireFromString("3703.70"),
			Taxes: []dto.InvoiceTax{
				{TaxCode: dto.TaxCodeICO, TaxAmount: "3703.70", Percent: "8.00"},
			},
		},
	}
}

func testNoteRequest() *dto.CreateInvoiceNoteProviderRequest {
	return &dto.CreateInvoiceNoteProviderRequest{
		ID:              "note-uuid-1",
		Prefix:          "NCR",
		Tascode:         "TAS-INV-1",
		DiscrepancyCode: 1,
		Reason:          "Devolución de un plato",
		Lines:           testNoteLines(),
		TotalAmount:     decimal.RequireFromString("46296.30"),
		TaxAmount:       decimal.RequireFromString("3703.70"),
		PayAmount:       decimal.RequireFromString("50000.00"),
	}
}

func noteSuccessBody() string {
	return `{"invoiceResult":{"status":{"code":200,"text":"OK"},"document":{"tascode":"TAS-NOTE-1","document":"NCR-0000002","CUDE":"CUDE-1"}}}`
}

func decodeBody(t *testing.T, r *http.Request) map[string]any {
	t.Helper()
	var body map[string]any
	require.NoError(t, json.NewDecoder(r.Body).Decode(&body))
	return body
}

func TestCreateCreditNote_Success(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, "POST", r.Method)
		assert.Equal(t, "/facturacion.v30/creditNote/", r.URL.Path)
		user, pass, ok := r.BasicAuth()
		assert.True(t, ok)
		assert.Equal(t, "testuser", user)
		assert.Equal(t, "testpass", pass)

		body := decodeBody(t, r)
		note, ok := body["creditNote"].(map[string]any)
		require.True(t, ok, "root key must be creditNote")
		assert.Equal(t, "NCR", note["prefix"])
		assert.Equal(t, "TAS-INV-1", note["tascode"])
		assert.Equal(t, "note-uuid-1", note["intID"])
		assert.Equal(t, "1", note["discrepancyCode"])
		assert.Equal(t, "Devolución de un plato", note["note2"])
		assert.NotContains(t, note, "rangeKey")

		amounts, _ := note["amounts"].(map[string]any)
		assert.Equal(t, "46296.30", amounts["totalAmount"])
		assert.Equal(t, "0.00", amounts["discountAmount"])
		assert.Equal(t, "0.00", amounts["extraAmount"])
		assert.Equal(t, "3703.70", amounts["taxAmount"])
		assert.Equal(t, "50000.00", amounts["payAmount"])

		items, _ := note["items"].([]any)
		require.Len(t, items, 1)
		item, _ := items[0].(map[string]any)
		assert.Equal(t, "46296.30", item["total"])
		assert.Equal(t, "46296.30", item["unitPrice"])
		// LaFactura refuses a note item with an empty brand or model (creditNote/items(1)/brand no puede estar vacio).
		assert.Equal(t, "unknown", item["brand"])
		assert.Equal(t, "unknown", item["model"])
		taxes, _ := item["taxes"].([]any)
		require.Len(t, taxes, 1)
		tax, _ := taxes[0].(map[string]any)
		assert.Equal(t, "04", tax["ID"])
		assert.Equal(t, "8.00", tax["percent"])
		assert.Equal(t, "3703.70", tax["taxAmount"])

		w.Header().Set("Content-Type", "application/json")
		_, err := w.Write([]byte(noteSuccessBody()))
		require.NoError(t, err)
	}))
	defer server.Close()

	res, err := createTestClient(server).CreateCreditNote(context.Background(), testNoteRequest())

	require.NoError(t, err)
	assert.Equal(t, "TAS-NOTE-1", res.Tascode)
	assert.Equal(t, "NCR-0000002", res.DocumentNumber)
	assert.Equal(t, "CUDE-1", res.CUDE)
}

func TestCreateCreditNote_APIError(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, err := w.Write([]byte(`{"invoiceResult":{"status":{"code":400,"text":"Rango no activo"}}}`))
		require.NoError(t, err)
	}))
	defer server.Close()

	res, err := createTestClient(server).CreateCreditNote(context.Background(), testNoteRequest())

	assert.Nil(t, res)
	var providerErr *domainError.ProviderError
	require.True(t, errors.As(err, &providerErr))
	assert.Equal(t, "Rango no activo", providerErr.Text)
}

func TestCreateDebitNote_Success(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, "/facturacion.v30/debitNote/", r.URL.Path)
		body := decodeBody(t, r)
		note, ok := body["debitNote"].(map[string]any)
		require.True(t, ok, "root key must be debitNote")
		assert.Equal(t, "ND", note["prefix"])
		assert.Equal(t, "RK-9", note["rangeKey"])

		w.Header().Set("Content-Type", "application/json")
		_, err := w.Write([]byte(noteSuccessBody()))
		require.NoError(t, err)
	}))
	defer server.Close()

	req := testNoteRequest()
	req.Prefix = "ND"
	req.RangeKey = "RK-9"
	res, err := createTestClient(server).CreateDebitNote(context.Background(), req)

	require.NoError(t, err)
	assert.Equal(t, "TAS-NOTE-1", res.Tascode)
}

func TestCreateDebitNote_NoRangeKey(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body := decodeBody(t, r)
		note, _ := body["debitNote"].(map[string]any)
		assert.NotContains(t, note, "rangeKey")

		w.Header().Set("Content-Type", "application/json")
		_, err := w.Write([]byte(noteSuccessBody()))
		require.NoError(t, err)
	}))
	defer server.Close()

	req := testNoteRequest()
	req.Prefix = "ND"
	_, err := createTestClient(server).CreateDebitNote(context.Background(), req)

	require.NoError(t, err)
}

func TestVoidInvoice_Success(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, "/facturacion.v30/creditNote/", r.URL.Path)
		body := decodeBody(t, r)
		del, ok := body["deleteInvoice"].(map[string]any)
		require.True(t, ok, "root key must be deleteInvoice")
		assert.Equal(t, "TAS-INV-1", del["tascode"])
		assert.Equal(t, "void-uuid-1", del["intID"])
		assert.Equal(t, "Factura emitida por error", del["description"])
		assert.Equal(t, "NCR", del["prefix"])
		assert.Len(t, del, 4)

		w.Header().Set("Content-Type", "application/json")
		_, err := w.Write([]byte(`{"invoiceResult":{"status":{"code":"200","text":"OK"},"documento":{"tascode":"TAS-VOID-1","document":"NCR-0000003","CUDE":"CUDE-V"}}}`))
		require.NoError(t, err)
	}))
	defer server.Close()

	res, err := createTestClient(server).VoidInvoice(context.Background(), &dto.VoidInvoiceProviderRequest{
		ID:      "void-uuid-1",
		Prefix:  "NCR",
		Tascode: "TAS-INV-1",
		Reason:  "Factura emitida por error",
	})

	require.NoError(t, err)
	assert.Equal(t, "TAS-VOID-1", res.Tascode)
	assert.Equal(t, "NCR-0000003", res.DocumentNumber)
	assert.Equal(t, "CUDE-V", res.CUDE)
}

func TestGet_Process(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, err := w.Write([]byte(`{"invoiceResult":{"status":{"code":200,"text":"OK"},"document":{"process":2,"PDF":"p"}}}`))
		require.NoError(t, err)
	}))
	defer server.Close()

	resp, err := createTestClient(server).Get(context.Background(), "TAS")

	require.NoError(t, err)
	assert.Equal(t, 2, resp.Process)
}

func TestCreateCreditNote_ProviderThatNeverAnswersTimesOut(t *testing.T) {
	release := make(chan struct{})
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		select {
		case <-release:
		case <-r.Context().Done():
		}
	}))
	defer server.Close()
	defer close(release)
	previous := noteRequestTimeout
	noteRequestTimeout = 50 * time.Millisecond
	defer func() { noteRequestTimeout = previous }()

	res, err := createTestClient(server).CreateCreditNote(context.Background(), testNoteRequest())

	assert.Nil(t, res)
	require.Error(t, err)
	assert.NotContains(t, err.Error(), "testpass")
}
