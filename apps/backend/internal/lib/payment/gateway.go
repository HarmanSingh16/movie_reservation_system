package payment

import (
	"context"
	"errors"
)

var ErrUnavailable = errors.New("payment gateway unavailable")

type Order struct {
	ID       string `json:"id,omitempty"`
	Receipt  string `json:"receipt"`
	Amount   int64  `json:"amount"`
	Currency string `json:"currency"`
}

type Gateway interface {
	CreateOrder(context.Context, Order) (Order, error)
	FindOrder(context.Context, string) (Order, error)
	FetchOrder(context.Context, string) (Order, error)
}

type Charge struct {
	ID        string `json:"id"`
	OrderID   string `json:"order_id"`
	Amount    int64  `json:"amount"`
	Currency  string `json:"currency"`
	Status    string `json:"status"`
	Captured  bool   `json:"captured"`
	CreatedAt int64  `json:"created_at"`
}

type Refund struct {
	ID        string `json:"id"`
	PaymentID string `json:"payment_id"`
	Receipt   string `json:"receipt"`
	Amount    int64  `json:"amount"`
	Status    string `json:"status"`
}

type SettlementGateway interface {
	Gateway
	Charges(context.Context, string) ([]Charge, error)
	Refunds(context.Context, string) ([]Refund, error)
	CreateRefund(context.Context, string, string, int64) (Refund, error)
}
