package service

import (
	"context"
	"errors"
	"mssgr/internal/chat/domain"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
)

type mockChatRepo struct {
	createDirectChat func(ctx context.Context, chat domain.Chat, user1ID uuid.UUID, user2ID uuid.UUID) error
	createGroupChat  func(ctx context.Context, chat domain.Chat, creatorID uuid.UUID, memberIDs []uuid.UUID) error
	isMember         func(ctx context.Context, chatID uuid.UUID, userID uuid.UUID) (bool, error)
	updateLastRead   func(ctx context.Context, chatID uuid.UUID, userID, lastReadMessageID uuid.UUID) error
	getUserChats     func(ctx context.Context, userID uuid.UUID) ([]domain.Chat, error)
	getChatMemberIDs func(ctx context.Context, chatID uuid.UUID) ([]uuid.UUID, error)
}

func (m *mockChatRepo) CreateDirectChat(ctx context.Context, chat domain.Chat, user1ID uuid.UUID, user2ID uuid.UUID) error {
	if m.createDirectChat == nil {
		panic("unexpected call to CreateDirectChat")
	}
	return m.createDirectChat(ctx, chat, user1ID, user2ID)
}

func (m *mockChatRepo) CreateGroupChat(ctx context.Context, chat domain.Chat, creatorID uuid.UUID, memberIDs []uuid.UUID) error {
	if m.createGroupChat == nil {
		panic("unexpected call to CreateGroupChat")
	}
	return m.createGroupChat(ctx, chat, creatorID, memberIDs)
}

func (m *mockChatRepo) IsMember(ctx context.Context, chatID uuid.UUID, userID uuid.UUID) (bool, error) {
	if m.isMember == nil {
		panic("unexpected call to isMember")
	}
	return m.isMember(ctx, chatID, userID)
}

func (m *mockChatRepo) UpdateLastRead(ctx context.Context, chatID uuid.UUID, userID, lastReadMessageID uuid.UUID) error {
	if m.updateLastRead == nil {
		panic("unexpected call to UpdateLastRead")
	}
	return m.updateLastRead(ctx, chatID, userID, lastReadMessageID)
}
func (m *mockChatRepo) GetUserChats(ctx context.Context, userID uuid.UUID) ([]domain.Chat, error) {
	if m.getUserChats == nil {
		panic("unexpected call to GetUserChats")
	}
	return m.getUserChats(ctx, userID)
}
func (m *mockChatRepo) GetChatMemberIDs(ctx context.Context, chatID uuid.UUID) ([]uuid.UUID, error) {
	if m.getChatMemberIDs == nil {
		panic("unexpected call to GetChatMemberIDs")
	}
	return m.getChatMemberIDs(ctx, chatID)
}

// -------------------------------------------------------------------------------

type mockMessageRepo struct {
	saveMessage func(ctx context.Context, msg domain.Message) error
	getMessages func(ctx context.Context, chatID uuid.UUID, beforeMessageID *uuid.UUID, limit int) ([]domain.Message, bool, error)
}

func (m *mockMessageRepo) SaveMessage(ctx context.Context, msg domain.Message) error {
	if m.saveMessage == nil {
		panic("unexpected call to SaveMessage")
	}
	return m.saveMessage(ctx, msg)
}

func (m *mockMessageRepo) GetMessages(ctx context.Context, chatID uuid.UUID, beforeMessageID *uuid.UUID, limit int) ([]domain.Message, bool, error) {
	if m.getMessages == nil {
		panic("unexpected call to GetMessages")
	}
	return m.getMessages(ctx, chatID, beforeMessageID, limit)
}

// ---------------------------------------------------------------------------------

type mockEventBroker struct {
	publish   func(ctx context.Context, userID uuid.UUID, event domain.ChatEvent) error
	subscribe func(ctx context.Context, userID uuid.UUID) (<-chan domain.ChatEvent, func() error, error)
}

func (m *mockEventBroker) Publish(ctx context.Context, userID uuid.UUID, event domain.ChatEvent) error {
	if m.publish == nil {
		panic("unexpected call to Publish")
	}
	return m.publish(ctx, userID, event)
}
func (m *mockEventBroker) Subscribe(ctx context.Context, userID uuid.UUID) (<-chan domain.ChatEvent, func() error, error) {
	if m.subscribe == nil {
		panic("unexpected call to Subscribe")
	}
	return m.subscribe(ctx, userID)
}

//-----------------------------------------------------------------------------------

func TestChatService_SendMessage(t *testing.T) {
	testCases := []struct {
		name            string
		chatID          uuid.UUID
		senderID        uuid.UUID
		clientMessageID uuid.UUID
		content         string
		setupMocks      func(c *mockChatRepo, m *mockMessageRepo, e *mockEventBroker)
		wantErr         error
		wantAnyErr      bool
	}{
		{
			name:            "success",
			chatID:          uuid.New(),
			senderID:        uuid.New(),
			clientMessageID: uuid.New(),
			content:         "test",
			setupMocks: func(c *mockChatRepo, m *mockMessageRepo, e *mockEventBroker) {
				c.isMember = func(_ context.Context, _ uuid.UUID, _ uuid.UUID) (bool, error) {
					return true, nil
				}
				m.saveMessage = func(_ context.Context, _ domain.Message) error {
					return nil
				}
				c.getChatMemberIDs = func(_ context.Context, _ uuid.UUID) ([]uuid.UUID, error) {
					return []uuid.UUID{uuid.New(), uuid.New()}, nil
				}
				e.publish = func(_ context.Context, _ uuid.UUID, _ domain.ChatEvent) error {
					return nil
				}
			},
		},
		{
			name:            "not chat member",
			chatID:          uuid.New(),
			senderID:        uuid.New(),
			clientMessageID: uuid.New(),
			content:         "test",
			setupMocks: func(c *mockChatRepo, _ *mockMessageRepo, _ *mockEventBroker) {
				c.isMember = func(_ context.Context, _ uuid.UUID, _ uuid.UUID) (bool, error) {
					return false, nil
				}
			},
			wantErr: domain.ErrNotChatMember,
		},
		{
			name:            "duplicate message",
			chatID:          uuid.New(),
			senderID:        uuid.New(),
			clientMessageID: uuid.New(),
			content:         "test",
			setupMocks: func(c *mockChatRepo, m *mockMessageRepo, _ *mockEventBroker) {
				c.isMember = func(_ context.Context, _ uuid.UUID, _ uuid.UUID) (bool, error) {
					return true, nil
				}
				m.saveMessage = func(_ context.Context, _ domain.Message) error {
					return domain.ErrDuplicateMessage
				}
			},
			wantErr: domain.ErrDuplicateMessage,
		},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			c := &mockChatRepo{}
			m := &mockMessageRepo{}
			e := &mockEventBroker{}

			tc.setupMocks(c, m, e)

			svc := NewChatService(c, m, e, nil)
			msg, err := svc.SendMessage(t.Context(), tc.chatID, tc.senderID, tc.clientMessageID, tc.content)

			if tc.wantErr != nil {
				require.ErrorIs(t, err, tc.wantErr)
				require.Nil(t, msg)
				return
			}
			if tc.wantAnyErr {
				require.Error(t, err)
				require.Nil(t, msg)
				return
			}
			require.NoError(t, err)
			require.NotNil(t, msg)
		})
	}
}
func TestChatService_GetMessages(t *testing.T) {
	cursorID := uuid.New()
	msg := domain.Message{
		ID:              uuid.New(),
		ChatID:          uuid.New(),
		SenderID:        uuid.New(),
		ClientMessageID: uuid.New(),
		Content:         "test",
		CreatedAt:       time.Now().UTC(),
	}
	testCases := []struct {
		name            string
		chatID          uuid.UUID
		userID          uuid.UUID
		beforeMessageID *uuid.UUID
		limit           int
		setupMocks      func(c *mockChatRepo, m *mockMessageRepo, e *mockEventBroker)
		wantErr         error
		wantAnyErr      bool
	}{
		{
			name:            "success",
			chatID:          uuid.New(),
			userID:          uuid.New(),
			beforeMessageID: &cursorID,
			limit:           2,
			setupMocks: func(c *mockChatRepo, m *mockMessageRepo, _ *mockEventBroker) {
				c.isMember = func(_ context.Context, _, _ uuid.UUID) (bool, error) {
					return true, nil
				}
				m.getMessages = func(_ context.Context, _ uuid.UUID, _ *uuid.UUID, _ int) ([]domain.Message, bool, error) {
					return []domain.Message{msg, msg}, true, nil
				}
			},
		},
		{
			name:            "not chat member",
			chatID:          uuid.New(),
			userID:          uuid.New(),
			beforeMessageID: &cursorID,
			limit:           2,
			setupMocks: func(c *mockChatRepo, _ *mockMessageRepo, _ *mockEventBroker) {
				c.isMember = func(_ context.Context, _, _ uuid.UUID) (bool, error) {
					return false, nil
				}
			},
			wantErr: domain.ErrNotChatMember,
		},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			c := &mockChatRepo{}
			m := &mockMessageRepo{}
			e := &mockEventBroker{}

			tc.setupMocks(c, m, e)

			svc := NewChatService(c, m, e, nil)
			msgs, hasMore, err := svc.GetMessages(t.Context(), tc.chatID, tc.userID, tc.beforeMessageID, tc.limit)

			if tc.wantErr != nil {
				require.ErrorIs(t, err, tc.wantErr)
				require.Nil(t, msgs)
				return
			}
			if tc.wantAnyErr {
				require.Error(t, err)
				require.Nil(t, msgs)
				return
			}
			require.True(t, hasMore)
			require.NoError(t, err)
			require.NotNil(t, msgs)
		})
	}
}
func TestChatService_CreateDirectChat(t *testing.T) {
	testCases := []struct {
		name       string
		user1ID    uuid.UUID
		user2ID    uuid.UUID
		setupMocks func(c *mockChatRepo, m *mockMessageRepo, e *mockEventBroker)
		wantErr    error
		wantAnyErr bool
	}{
		{
			name:    "success",
			user1ID: uuid.New(),
			user2ID: uuid.New(),
			setupMocks: func(c *mockChatRepo, _ *mockMessageRepo, _ *mockEventBroker) {
				c.createDirectChat = func(_ context.Context, _ domain.Chat, _, _ uuid.UUID) error {
					return nil
				}
			},
		},
		{
			name:    "already exists",
			user1ID: uuid.New(),
			user2ID: uuid.New(),
			setupMocks: func(c *mockChatRepo, _ *mockMessageRepo, _ *mockEventBroker) {
				c.createDirectChat = func(_ context.Context, _ domain.Chat, _, _ uuid.UUID) error {
					return domain.ErrDirectChatAlreadyExists
				}
			},
			wantErr: domain.ErrDirectChatAlreadyExists,
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			c := &mockChatRepo{}
			m := &mockMessageRepo{}
			e := &mockEventBroker{}

			tc.setupMocks(c, m, e)

			svc := NewChatService(c, m, e, nil)
			chat, err := svc.CreateDirectChat(t.Context(), tc.user1ID, tc.user2ID)

			if tc.wantErr != nil {
				require.ErrorIs(t, err, tc.wantErr)
				require.Nil(t, chat)
				return
			}
			if tc.wantAnyErr {
				require.Error(t, err)
				require.Nil(t, chat)
				return
			}

			require.NoError(t, err)
			require.NotNil(t, chat)
		})
	}
}

func TestChatService_CreateGroupChat(t *testing.T) {
	testCases := []struct {
		name       string
		creatorID  uuid.UUID
		title      string
		memberIDs  []uuid.UUID
		setupMocks func(c *mockChatRepo, m *mockMessageRepo, e *mockEventBroker)
		wantErr    error
		wantAnyErr bool
	}{
		{
			name:      "success",
			creatorID: uuid.New(),
			title:     "Go Developers",
			memberIDs: []uuid.UUID{uuid.New(), uuid.New()},
			setupMocks: func(c *mockChatRepo, _ *mockMessageRepo, _ *mockEventBroker) {
				c.createGroupChat = func(_ context.Context, _ domain.Chat, _ uuid.UUID, _ []uuid.UUID) error {
					return nil
				}
			},
		},
		{
			name:      "repo error",
			creatorID: uuid.New(),
			title:     "Go Developers",
			memberIDs: []uuid.UUID{uuid.New()},
			setupMocks: func(c *mockChatRepo, _ *mockMessageRepo, _ *mockEventBroker) {
				c.createGroupChat = func(_ context.Context, _ domain.Chat, _ uuid.UUID, _ []uuid.UUID) error {
					return errors.New("db error")
				}
			},
			wantAnyErr: true,
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			c := &mockChatRepo{}
			m := &mockMessageRepo{}
			e := &mockEventBroker{}

			tc.setupMocks(c, m, e)

			svc := NewChatService(c, m, e, nil)
			chat, err := svc.CreateGroupChat(t.Context(), tc.title, tc.creatorID, tc.memberIDs)

			if tc.wantErr != nil {
				require.ErrorIs(t, err, tc.wantErr)
				require.Nil(t, chat)
				return
			}
			if tc.wantAnyErr {
				require.Error(t, err)
				require.Nil(t, chat)
				return
			}

			require.NoError(t, err)
			require.NotNil(t, chat)
		})
	}
}

func TestChatService_MarkAsRead(t *testing.T) {
	userID := uuid.New()
	memberID := uuid.New()

	testCases := []struct {
		name              string
		chatID            uuid.UUID
		userID            uuid.UUID
		lastReadMessageID uuid.UUID
		setupMocks        func(c *mockChatRepo, m *mockMessageRepo, e *mockEventBroker)
		wantErr           error
		wantAnyErr        bool
	}{
		{
			name:              "success",
			chatID:            uuid.New(),
			userID:            userID,
			lastReadMessageID: uuid.New(),
			setupMocks: func(c *mockChatRepo, _ *mockMessageRepo, e *mockEventBroker) {
				c.updateLastRead = func(_ context.Context, _, _, _ uuid.UUID) error {
					return nil
				}
				c.getChatMemberIDs = func(_ context.Context, _ uuid.UUID) ([]uuid.UUID, error) {
					return []uuid.UUID{userID, memberID}, nil
				}
				e.publish = func(_ context.Context, _ uuid.UUID, _ domain.ChatEvent) error {
					return nil
				}
			},
		},
		{
			name:              "not chat member",
			chatID:            uuid.New(),
			userID:            userID,
			lastReadMessageID: uuid.New(),
			setupMocks: func(c *mockChatRepo, _ *mockMessageRepo, _ *mockEventBroker) {
				c.updateLastRead = func(_ context.Context, _, _, _ uuid.UUID) error {
					return domain.ErrNotChatMember
				}
			},
			wantErr: domain.ErrNotChatMember,
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			c := &mockChatRepo{}
			m := &mockMessageRepo{}
			e := &mockEventBroker{}

			tc.setupMocks(c, m, e)

			svc := NewChatService(c, m, e, nil)
			err := svc.MarkAsRead(t.Context(), tc.chatID, tc.userID, tc.lastReadMessageID)

			if tc.wantErr != nil {
				require.ErrorIs(t, err, tc.wantErr)
				return
			}
			if tc.wantAnyErr {
				require.Error(t, err)
				return
			}

			require.NoError(t, err)
		})
	}
}
