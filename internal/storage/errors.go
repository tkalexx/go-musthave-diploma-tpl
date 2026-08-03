package storage

import "errors"

var (
	ErrLoginTaken        = errors.New("login already taken")
	ErrUserNotFound      = errors.New("user not found")
	ErrOrderExistsOwn    = errors.New("order already uploaded by this user")
	ErrOrderExistsOther  = errors.New("order already uploaded by another user")
	ErrInsufficientFunds = errors.New("insufficient funds")
)
