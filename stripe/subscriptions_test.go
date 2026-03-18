package stripe

import (
	"testing"
	"time"

	"github.com/International-Combat-Archery-Alliance/payments"
	"github.com/Rhymond/go-money"
	"github.com/stripe/stripe-go/v82"
)

func TestConvertStripeSubscription_BasicFields(t *testing.T) {
	now := time.Now().Unix()
	periodEnd := time.Now().AddDate(0, 1, 0).Unix()

	stripeSub := &stripe.Subscription{
		ID:       "sub_123456",
		Status:   stripe.SubscriptionStatusActive,
		Created:  now,
		Metadata: map[string]string{"donor_id": "user_123"},
		Customer: &stripe.Customer{
			ID: "cus_789",
		},
		Items: &stripe.SubscriptionItemList{
			Data: []*stripe.SubscriptionItem{
				{
					ID: "si_item123",
					Price: &stripe.Price{
						ID:         "price_456",
						UnitAmount: 5000,
						Currency:   "usd",
						Recurring: &stripe.PriceRecurring{
							Interval: "month",
						},
					},
					CurrentPeriodEnd: periodEnd,
				},
			},
		},
	}

	sub := convertStripeSubscription(stripeSub)

	if sub.ID != "sub_123456" {
		t.Errorf("expected ID 'sub_123456', got: %s", sub.ID)
	}

	if sub.Status != string(stripe.SubscriptionStatusActive) {
		t.Errorf("expected status 'active', got: %s", sub.Status)
	}

	if sub.CustomerID != "cus_789" {
		t.Errorf("expected customer ID 'cus_789', got: %s", sub.CustomerID)
	}

	if sub.Interval != payments.BillingIntervalMonthly {
		t.Errorf("expected interval 'month', got: %s", sub.Interval)
	}

	if sub.Metadata["donor_id"] != "user_123" {
		t.Errorf("expected metadata donor_id 'user_123', got: %s", sub.Metadata["donor_id"])
	}
}

func TestConvertStripeSubscription_Amount(t *testing.T) {
	stripeSub := &stripe.Subscription{
		ID:     "sub_123",
		Status: stripe.SubscriptionStatusActive,
		Items: &stripe.SubscriptionItemList{
			Data: []*stripe.SubscriptionItem{
				{
					Price: &stripe.Price{
						UnitAmount: 10000,
						Currency:   "usd",
						Recurring: &stripe.PriceRecurring{
							Interval: "year",
						},
					},
					CurrentPeriodEnd: time.Now().AddDate(1, 0, 0).Unix(),
				},
			},
		},
		Customer: &stripe.Customer{ID: "cus_1"},
	}

	sub := convertStripeSubscription(stripeSub)

	expectedAmount := money.New(10000, "USD")
	if sub.Amount.Amount() != expectedAmount.Amount() {
		t.Errorf("expected amount %d, got: %d", expectedAmount.Amount(), sub.Amount.Amount())
	}

	if sub.Interval != payments.BillingIntervalYearly {
		t.Errorf("expected interval 'year', got: %s", sub.Interval)
	}
}

func TestConvertStripeSubscription_NoItems(t *testing.T) {
	stripeSub := &stripe.Subscription{
		ID:       "sub_empty",
		Status:   stripe.SubscriptionStatusActive,
		Customer: &stripe.Customer{ID: "cus_1"},
		Items:    &stripe.SubscriptionItemList{Data: []*stripe.SubscriptionItem{}},
	}

	sub := convertStripeSubscription(stripeSub)

	if sub.ID != "sub_empty" {
		t.Errorf("expected ID 'sub_empty', got: %s", sub.ID)
	}

	if sub.Amount != nil {
		t.Error("expected nil amount when no items, got non-nil")
	}

	if sub.Interval != "" {
		t.Errorf("expected empty interval, got: %s", sub.Interval)
	}
}

func TestBuildSubscriptionListParams_Basic(t *testing.T) {
	params := payments.SubscriptionListParams{
		Status: "active",
	}

	listParams := buildSubscriptionListParams(params)

	if *listParams.Status != "active" {
		t.Errorf("expected status 'active', got: %s", *listParams.Status)
	}
}

func TestBuildSubscriptionListParams_WithDates(t *testing.T) {
	after := time.Date(2024, 1, 1, 0, 0, 0, 0, time.UTC)
	before := time.Date(2024, 12, 31, 0, 0, 0, 0, time.UTC)

	params := payments.SubscriptionListParams{
		Status:        "canceled",
		CreatedAfter:  &after,
		CreatedBefore: &before,
	}

	listParams := buildSubscriptionListParams(params)

	if *listParams.Status != "canceled" {
		t.Errorf("expected status 'canceled', got: %s", *listParams.Status)
	}
}

func TestConvertToSubscriptionListParams(t *testing.T) {
	after := time.Now().AddDate(0, -1, 0)
	before := time.Now()

	paginatedParams := payments.SubscriptionListPaginatedParams{
		CreatedAfter:   &after,
		CreatedBefore:  &before,
		Status:         "active",
		MetadataFilter: map[string]string{"source": "web"},
		Limit:          25,
		Cursor:         "sub_cursor123",
	}

	params := convertToSubscriptionListParams(paginatedParams)

	if params.Status != "active" {
		t.Errorf("expected status 'active', got: %s", params.Status)
	}

	if params.MetadataFilter["source"] != "web" {
		t.Errorf("expected metadata source 'web', got: %s", params.MetadataFilter["source"])
	}

	if params.CreatedAfter.Unix() != after.Unix() {
		t.Error("CreatedAfter mismatch")
	}

	if params.CreatedBefore.Unix() != before.Unix() {
		t.Error("CreatedBefore mismatch")
	}
}
