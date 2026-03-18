package stripe

import (
	"context"
	"fmt"
	"iter"
	"time"

	"github.com/International-Combat-Archery-Alliance/payments"
	"github.com/Rhymond/go-money"
	"github.com/stripe/stripe-go/v82"
)

func (c *Client) CreateSubscription(ctx context.Context, params payments.SubscriptionParams) (payments.SubscriptionInfo, error) {
	// Create a Price with the variable amount for the subscription
	priceParams := &stripe.PriceCreateParams{
		Currency:   stripe.String(params.Amount.Currency().Code),
		UnitAmount: stripe.Int64(params.Amount.Amount()),
		Recurring: &stripe.PriceCreateRecurringParams{
			Interval: stripe.String(string(params.Interval)),
		},
		ProductData: &stripe.PriceCreateProductDataParams{
			Name: stripe.String("Donation Membership"),
		},
	}

	pr, err := c.client.V1Prices.Create(ctx, priceParams)
	if err != nil {
		return payments.SubscriptionInfo{}, payments.NewFailedToCreatePriceError("failed to create price", err)
	}

	// Create Checkout Session in subscription mode
	checkoutParams := &stripe.CheckoutSessionCreateParams{
		Mode:          stripe.String(string(stripe.CheckoutSessionModeSubscription)),
		UIMode:        stripe.String("embedded"),
		ReturnURL:     stripe.String(params.ReturnURL),
		LineItems:     []*stripe.CheckoutSessionCreateLineItemParams{{Price: stripe.String(pr.ID), Quantity: stripe.Int64(1)}},
		Metadata:      params.Metadata,
		CustomerEmail: params.CustomerEmail,
	}

	if params.SessionAliveDuration != nil {
		checkoutParams.ExpiresAt = stripe.Int64(time.Now().Add(*params.SessionAliveDuration).Unix())
	}

	s, err := c.client.V1CheckoutSessions.Create(ctx, checkoutParams)
	if err != nil {
		return payments.SubscriptionInfo{}, payments.NewFailedToCreateSubscriptionError("failed to create subscription checkout session", err)
	}

	return payments.SubscriptionInfo{
		ClientSecret:   s.ClientSecret,
		SubscriptionId: s.Subscription.ID,
	}, nil
}

func (c *Client) CancelSubscription(ctx context.Context, subscriptionID string, timing payments.CancellationTiming) error {
	// For canceling at period end, we need to use Update instead of Cancel
	if timing == payments.CancellationTimingPeriodEnd {
		updateParams := &stripe.SubscriptionUpdateParams{
			CancelAtPeriodEnd: stripe.Bool(true),
		}
		_, err := c.client.V1Subscriptions.Update(ctx, subscriptionID, updateParams)
		if err != nil {
			return payments.NewFailedToCancelSubscriptionError("failed to schedule subscription cancellation", err)
		}
		return nil
	}

	// For immediate cancellation, use the Cancel method
	cancelParams := &stripe.SubscriptionCancelParams{}
	_, err := c.client.V1Subscriptions.Cancel(ctx, subscriptionID, cancelParams)
	if err != nil {
		return payments.NewFailedToCancelSubscriptionError("failed to cancel subscription", err)
	}

	return nil
}

func (c *Client) ListSubscriptions(ctx context.Context, params payments.SubscriptionListParams) iter.Seq2[payments.Subscription, error] {
	return func(yield func(payments.Subscription, error) bool) {
		listParams := buildSubscriptionListParams(params)

		for sub, err := range c.client.V1Subscriptions.List(ctx, listParams) {
			if err != nil {
				yield(payments.Subscription{}, err)
				return
			}

			subscription := convertStripeSubscription(sub)
			if !yield(subscription, nil) {
				return
			}
		}
	}
}

func (c *Client) ListSubscriptionsPaginated(ctx context.Context, params payments.SubscriptionListPaginatedParams) (payments.SubscriptionsPage, error) {
	limit := params.Limit
	if limit <= 0 {
		limit = 10
	}
	if limit > 100 {
		limit = 100
	}

	listParams := buildSubscriptionListParams(convertToSubscriptionListParams(params))
	listParams.Limit = stripe.Int64(int64(limit))

	if params.Cursor != "" {
		listParams.StartingAfter = stripe.String(params.Cursor)
	}

	result := payments.SubscriptionsPage{
		Subscriptions: make([]payments.Subscription, 0, limit),
	}

	// Collect subscriptions from iterator
	for sub, err := range c.client.V1Subscriptions.List(ctx, listParams) {
		if err != nil {
			return result, err
		}
		subscription := convertStripeSubscription(sub)
		result.Subscriptions = append(result.Subscriptions, subscription)
		if len(result.Subscriptions) >= limit {
			result.HasMore = true
			result.NextCursor = sub.ID
			break
		}
	}

	return result, nil
}

func buildSubscriptionListParams(params payments.SubscriptionListParams) *stripe.SubscriptionListParams {
	listParams := &stripe.SubscriptionListParams{}

	if params.Status != "" {
		listParams.Status = stripe.String(params.Status)
	}

	// Add date range filters using Filters
	if params.CreatedAfter != nil {
		listParams.Filters.AddFilter("created[gte]", "", fmt.Sprintf("%d", params.CreatedAfter.Unix()))
	}
	if params.CreatedBefore != nil {
		listParams.Filters.AddFilter("created[lte]", "", fmt.Sprintf("%d", params.CreatedBefore.Unix()))
	}

	return listParams
}

func convertToSubscriptionListParams(params payments.SubscriptionListPaginatedParams) payments.SubscriptionListParams {
	return payments.SubscriptionListParams{
		CreatedAfter:   params.CreatedAfter,
		CreatedBefore:  params.CreatedBefore,
		Status:         params.Status,
		MetadataFilter: params.MetadataFilter,
	}
}

func convertStripeSubscription(sub *stripe.Subscription) payments.Subscription {
	subscription := payments.Subscription{
		ID:         sub.ID,
		Status:     string(sub.Status),
		Created:    time.Unix(sub.Created, 0),
		Metadata:   sub.Metadata,
		CustomerID: sub.Customer.ID,
	}

	// Get billing details from the first subscription item
	if len(sub.Items.Data) > 0 {
		item := sub.Items.Data[0]

		// Get interval from the item's price
		if item.Price != nil && item.Price.Recurring != nil {
			subscription.Interval = payments.BillingInterval(item.Price.Recurring.Interval)
		}

		// Get amount from the item's price
		if item.Price != nil {
			subscription.Amount = money.New(item.Price.UnitAmount, string(item.Price.Currency))
		}

		// Get current period end from the subscription item
		subscription.CurrentPeriodEnd = time.Unix(item.CurrentPeriodEnd, 0)
	}

	return subscription
}
