package domain

import "errors"

var (
	ErrTenantRequired    = errors.New("tenant is required")
	ErrInvalidCurrency   = errors.New("currency must be a three-letter uppercase ISO 4217 code")
	ErrInvalidProduct    = errors.New("product id is required")
	ErrInvalidQuantity   = errors.New("quantity must be between 1 and 1000000")
	ErrInvalidPrice      = errors.New("unit price must be between 0 and 1000000000 minor units")
	ErrTooManyItems      = errors.New("an order can contain at most 100 line items")
	ErrDuplicateProduct  = errors.New("a product can appear only once per order")
	ErrEmptyOrder        = errors.New("an order must contain at least one line item before it can be placed")
	ErrInvalidTransition = errors.New("invalid order status transition")
	ErrOverflow          = errors.New("order total overflows int64")
)
