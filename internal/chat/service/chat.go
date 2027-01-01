package service

import (
	"context"
	"fmt"
	"mssgr/internal/chat/domain"
	"time"

	"github.com/google/uuid"
)

type ChatRepository interface {
	CreateDirectChat(ctx context.Context, chat domain.Chat, user1ID uuid.UUID, user2ID uuid.UUID) error
	CreateGroupChat(ctx context.Context, chat domain.Chat, creatorID uuid.UUID, memberIDs []uuid.UUID) error
	IsMember(ctx context.Context, chatID uuid.UUID, userID uuid.UUID) (bool, error)
	UpdateLastRead(ctx context.Context, chatID uuid.UUID, userID, lastReadMessageID uuid.UUID) error
	GetUserChats(ctx context.Context, userID uuid.UUID) ([]domain.Chat, error)
	GetChatMemberIDs(ctx context.Context, chatID uuid.UUID) ([]uuid.UUID, error)
}

type MessageRepository interface {
	SaveMessage(ctx context.Context, msg domain.Message) error
	GetMessages(ctx context.Context, chatID uuid.UUID, beforeMessageID *uuid.UUID, limit int) ([]domain.Message, bool, error)
}

type EventBroker interface {
	Publish(ctx context.Context, userID uuid.UUID, event domain.ChatEvent) error
	Subscribe(ctx context.Context, userID uuid.UUID) (<-chan domain.ChatEvent, func() error, error)
}

type StreamHub interface {
	Register(userID uuid.UUID) (uuid.UUID, <-chan domain.ChatEvent)
	Unregister(userID, streamID uuid.UUID)
	Publish(userID uuid.UUID, event domain.ChatEvent)
}

type ChatService struct {
	chatRepository    ChatRepository
	messageRepository MessageRepository
	eventBroker       EventBroker
	streamHub         StreamHub
}

func NewChatService(
	chatRepository ChatRepository,
	messageRepository MessageRepository,
	eventBroker EventBroker,
	streamHub StreamHub,
) *ChatService {
	return &ChatService{
		chatRepository:    chatRepository,
		messageRepository: messageRepository,
		eventBroker:       eventBroker,
		streamHub:         streamHub,
	}
}

func (s *ChatService) CreateDirectChat(ctx context.Context, user1ID, user2ID uuid.UUID) (*domain.Chat, error) {
	const op = "service.ChatService.CreateDirectChat"

	now := time.Now().UTC()

	chat := domain.Chat{
		ID:        uuid.New(),
		Type:      domain.ChatTypeDirect,
		CreatedAt: now,
		UpdatedAt: now,
	}
	err := s.chatRepository.CreateDirectChat(ctx, chat, user1ID, user2ID)
	if err != nil {
		return nil, fmt.Errorf("op: %s, %w", op, err)
	}
	return &chat, nil
}

func (s *ChatService) CreateGroupChat(ctx context.Context, title string, creatorID uuid.UUID, memberIDs []uuid.UUID) (*domain.Chat, error) {
	const op = "service.ChatService.CreateGroupChat"

	now := time.Now().UTC()

	chat := domain.Chat{
		ID:        uuid.New(),
		Type:      domain.ChatTypeGroup,
		Title:     title,
		CreatedAt: now,
		UpdatedAt: now,
	}
	err := s.chatRepository.CreateGroupChat(ctx, chat, creatorID, memberIDs)
	if err != nil {
		return nil, fmt.Errorf("op: %s, %w", op, err)
	}
	return &chat, nil
}

func (s *ChatService) SendMessage(ctx context.Context, chatID uuid.UUID, senderID uuid.UUID, clientMessageID uuid.UUID, content string) (*domain.Message, error) {
	const op = "service.ChatService.SendMessage"

	isMember, err := s.chatRepository.IsMember(ctx, chatID, senderID)
	if err != nil {
		return nil, fmt.Errorf("op: %s, %w", op, err)
	}
	if !isMember {
		return nil, fmt.Errorf("op: %s, %w", op, domain.ErrNotChatMember)
	}

	msg := domain.Message{
		ID:              uuid.New(),
		ClientMessageID: clientMessageID,
		ChatID:          chatID,
		SenderID:        senderID,
		Content:         content,
		CreatedAt:       time.Now().UTC(),
	}

	err = s.messageRepository.SaveMessage(ctx, msg)
	if err != nil {
		return nil, fmt.Errorf("op: %s, %w", op, err)
	}

	event := domain.ChatEvent{
		EventType: domain.EventNewMessage,
		ChatID:    chatID,
		UserID:    senderID,
		Message:   &msg,
	}

	memberIDs, err := s.chatRepository.GetChatMemberIDs(ctx, chatID)
	if err != nil {
		return nil, fmt.Errorf("op: %s, %w", op, err)
	}
	for _, memberID := range memberIDs {
		_ = s.eventBroker.Publish(ctx, memberID, event)
	}

	return &msg, nil
}
func (s *ChatService) GetUserChats(ctx context.Context, userID uuid.UUID) ([]domain.Chat, error) {
	const op = "service.ChatService.GetUserChats"
	chats, err := s.chatRepository.GetUserChats(ctx, userID)
	if err != nil {
		return nil, fmt.Errorf("op: %s, %w", op, err)
	}
	return chats, nil
}
func (s *ChatService) GetMessages(ctx context.Context, chatID uuid.UUID, userID uuid.UUID, beforeMessageID *uuid.UUID, limit int) ([]domain.Message, bool, error) {
	const op = "service.ChatService.GetMessages"

	isMember, err := s.chatRepository.IsMember(ctx, chatID, userID)
	if err != nil {
		return nil, false, fmt.Errorf("op: %s, %w", op, err)
	}
	if !isMember {
		return nil, false, fmt.Errorf("op: %s, %w", op, domain.ErrNotChatMember)
	}

	msgs, hasMore, err := s.messageRepository.GetMessages(ctx, chatID, beforeMessageID, limit)
	if err != nil {
		return nil, false, fmt.Errorf("op: %s, %w", op, err)
	}

	return msgs, hasMore, nil
}
func (s *ChatService) MarkAsRead(ctx context.Context, chatID, userID, lastReadMessageID uuid.UUID) error {
	const op = "service.ChatService.MarkAsRead"
	err := s.chatRepository.UpdateLastRead(ctx, chatID, userID, lastReadMessageID)
	if err != nil {
		return fmt.Errorf("op: %s, %w", op, err)
	}

	memberIDs, _ := s.chatRepository.GetChatMemberIDs(ctx, chatID)

	event := domain.ChatEvent{
		EventType:         domain.EventMessageRead,
		ChatID:            chatID,
		UserID:            userID,
		LastReadMessageID: &lastReadMessageID,
	}

	for _, memberID := range memberIDs {
		_ = s.eventBroker.Publish(ctx, memberID, event)
	}
	return nil
}
