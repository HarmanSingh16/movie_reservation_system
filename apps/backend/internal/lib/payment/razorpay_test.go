package payment

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"

	"github.com/stretchr/testify/require"
)

type fixtureTransport func(*http.Request) (*http.Response, error)

func (f fixtureTransport) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func TestRazorpayTestModeAdapter(t *testing.T) {
	_, err := NewRazorpay("rzp_live_fixture", "local-fixture")
	require.ErrorIs(t, err, ErrUnavailable)
	gateway, err := NewRazorpay("rzp_test_fixture", "local-fixture")
	require.NoError(t, err)
	var orderCalls atomic.Int32
	handle := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		key, secret, ok := r.BasicAuth()
		if !ok || key != "rzp_test_fixture" || secret != "local-fixture" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		switch {
		case r.URL.Path == "/v1/orders" && r.Method == http.MethodPost:
			orderCalls.Add(1)
			var order Order
			if json.NewDecoder(r.Body).Decode(&order) != nil || order.Amount != 90000 || order.Receipt != "receipt_order" || order.Currency != "INR" {
				w.WriteHeader(http.StatusBadRequest)
				return
			}
			// Simulate a provider response missing after it accepted the order.
			w.WriteHeader(http.StatusBadGateway)
		case r.URL.Path == "/v1/orders" && r.Method == http.MethodGet && r.URL.Query().Get("receipt") == "receipt_order":
			_, _ = w.Write([]byte(`{"items":[{"id":"order_test","receipt":"receipt_order","amount":90000,"currency":"INR"}]}`))
		case r.URL.Path == "/v1/payments/pay_test/refund" && r.Method == http.MethodPost && r.Header.Get("X-Refund-Idempotency") == "receipt_refund":
			_, _ = w.Write([]byte(`{"id":"rfnd_test","receipt":"receipt_refund","payment_id":"pay_test","amount":90000,"status":"processed"}`))
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	})
	gateway.client.Transport = fixtureTransport(func(r *http.Request) (*http.Response, error) {
		if r.Body != nil {
			defer func() { _ = r.Body.Close() }()
		}
		w := httptest.NewRecorder()
		handle.ServeHTTP(w, r)
		return w.Result(), nil
	})
	_, err = gateway.CreateOrder(context.Background(), Order{Receipt: "receipt_order", Amount: 90000, Currency: "INR"})
	require.ErrorIs(t, err, ErrUnavailable)
	order, err := gateway.FindOrder(context.Background(), "receipt_order")
	require.NoError(t, err)
	require.Equal(t, "order_test", order.ID)
	require.EqualValues(t, 1, orderCalls.Load())
	refund, err := gateway.CreateRefund(context.Background(), "pay_test", "receipt_refund", 90000)
	require.NoError(t, err)
	require.Equal(t, "processed", refund.Status)
}
