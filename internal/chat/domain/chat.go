package domain

import (
	"time"

	"github.com/google/uuid"
)

type ChatType int16

const (
	ChatTypeDirect ChatType = 1
	ChatTypeGroup  ChatType = 2
)

type Message struct {
	ID              uuid.UUID
	ChatID          uuid.UUID
	SenderID        uuid.UUID
	ClientMessageID uuid.UUID
	Content         string
	CreatedAt       time.Time
}

type Chat struct {
	ID          uuid.UUID
	Type        ChatType
	Title       string
	LastMessage *Message
	UnreadCount int
	UpdatedAt   time.Time
	CreatedAt   time.Time
}

type MemberRole int16

const (
	MemberRoleMember MemberRole = 1
	MemberRoleAdmin  MemberRole = 2
)

type ChatMember struct {
	ChatID            uuid.UUID
	UserID            uuid.UUID
	Role              MemberRole
	LastReadMessageID *uuid.UUID
	JoinedAt          time.Time
}

type EventType string

const (
	EventNewMessage  EventType = "new_message"
	EventMessageRead EventType = "message_read"
	EventUserTyping  EventType = "user_typing"
)

type ChatEvent struct {
	EventType         EventType
	ChatID            uuid.UUID
	UserID            uuid.UUID
	Message           *Message
	LastReadMessageID *uuid.UUID
	IsTyping          bool
}
