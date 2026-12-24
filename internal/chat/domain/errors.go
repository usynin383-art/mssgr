package domain

import "errors"

var (
	ErrChatNotFound            = errors.New("chat not found")
	ErrNotChatMember           = errors.New("user not chat member")
	ErrDirectChatAlreadyExists = errors.New("direct chat already exists")
	ErrDuplicateMessage        = errors.New("duplicate message")
	ErrInvalidCursor           = errors.New("invalid cursor")
)
