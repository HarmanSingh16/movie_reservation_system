package payment

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/url"
	"strconv"

	"strings"
	"time"
)

type Razorpay struct {
	key, secret, base string
	client            *http.Client
}

func NewRazorpay(key, secret string) (*Razorpay, error) {
	if !strings.HasPrefix(key, "rzp_test_") || len(key) == len("rzp_test_") || secret == "" {
		return nil, ErrUnavailable
	}
	return &Razorpay{key: key, secret: secret, base: "https://api.razorpay.com/v1", client: &http.Client{
		Timeout:       10 * time.Second,
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}}, nil
}

func (r *Razorpay) request(ctx context.Context, method, path string, input, output any, headers ...http.Header) error {
	var body io.Reader
	if input != nil {
		raw, err := json.Marshal(input)
		if err != nil {
			return err
		}
		body = bytes.NewReader(raw)
	}
	req, err := http.NewRequestWithContext(ctx, method, r.base+path, body)
	if err != nil {
		return ErrUnavailable
	}
	for _, values := range headers {
		for key, value := range values {
			req.Header[key] = value
		}
	}
	req.SetBasicAuth(r.key, r.secret)
	if input != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := r.client.Do(req)
	if err != nil {
		return ErrUnavailable
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return ErrUnavailable
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 2<<20)).Decode(output); err != nil {
		return ErrUnavailable
	}
	return nil
}

func (r *Razorpay) CreateOrder(ctx context.Context, order Order) (out Order, err error) {
	err = r.request(ctx, http.MethodPost, "/orders", order, &out)
	return
}

func (r *Razorpay) FindOrder(ctx context.Context, receipt string) (Order, error) {
	var list struct {
		Items []Order `json:"items"`
	}
	if err := r.request(ctx, http.MethodGet, "/orders?count=2&receipt="+url.QueryEscape(receipt), nil, &list); err != nil {
		return Order{}, err
	}
	// A missing or ambiguous lookup cannot prove an earlier create failed.
	if len(list.Items) != 1 || list.Items[0].Receipt != receipt {
		return Order{}, ErrUnavailable
	}
	return list.Items[0], nil
}

func (r *Razorpay) FetchOrder(ctx context.Context, id string) (out Order, err error) {
	err = r.request(ctx, http.MethodGet, "/orders/"+url.PathEscape(id), nil, &out)
	return
}

type collection[T any] struct {
	Items []T `json:"items"`
}

func readCollection[T any](ctx context.Context, r *Razorpay, path string) ([]T, error) {
	const size = 100
	var all []T
	for skip := 0; skip < 1000; skip += size {
		var list collection[T]
		query := url.Values{"count": {"100"}, "skip": {strconv.Itoa(skip)}}
		if err := r.request(ctx, http.MethodGet, path+"?"+query.Encode(), nil, &list); err != nil {
			return nil, err
		}
		all = append(all, list.Items...)
		if len(list.Items) < size {
			return all, nil
		}
	}
	return nil, ErrUnavailable
}
func (r *Razorpay) Charges(ctx context.Context, order string) ([]Charge, error) {
	return readCollection[Charge](ctx, r, "/orders/"+url.PathEscape(order)+"/payments")
}
func (r *Razorpay) Refunds(ctx context.Context, charge string) ([]Refund, error) {
	return readCollection[Refund](ctx, r, "/payments/"+url.PathEscape(charge)+"/refunds")
}
func (r *Razorpay) CreateRefund(ctx context.Context, charge, receipt string, amount int64) (out Refund, err error) {
	payload := struct {
		Amount  int64  `json:"amount"`
		Receipt string `json:"receipt"`
		Speed   string `json:"speed"`
	}{amount, receipt, "normal"}
	err = r.request(ctx, http.MethodPost, "/payments/"+url.PathEscape(charge)+"/refund", payload, &out, http.Header{"X-Refund-Idempotency": {receipt}})
	return
}
