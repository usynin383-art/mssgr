package redis

import (
	"context"
	"mssgr/internal/chat/domain"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/alicebob/miniredis/v2"
	"github.com/redis/go-redis/v9"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func setupBroker(t *testing.T) *EventBroker {
	mr := miniredis.RunT(t)
	client := redis.NewClient(&redis.Options{Addr: mr.Addr()})
	t.Cleanup(func() {
		assert.NoError(t, client.Close())
	})
	broker := NewEventBroker(client)
	return broker
}
func TestEventBroker_PublishAndSubscribe(t *testing.T) {

	broker := setupBroker(t)

	ctx, cancel := context.WithTimeout(t.Context(), 2*time.Second)
	defer cancel()

	expected := domain.ChatEvent{
		EventType: domain.EventUserTyping,
		ChatID:    uuid.New(),
		UserID:    uuid.New(),
		IsTyping:  true,
	}

	events, unsubscribe, err := broker.Subscribe(ctx, expected.UserID)
	require.NoError(t, err)
	defer func() { _ = unsubscribe() }()

	err = broker.Publish(ctx, expected.UserID, expected)

	require.NoError(t, err)
	select {
	case actual, ok := <-events:
		require.True(t, ok)
		assert.Equal(t, expected, actual)
	case <-ctx.Done():
		require.Fail(t, "timeout waiting for event")
	}
}

func TestEventBroker_ChannelIsolation(t *testing.T) {
	broker := setupBroker(t)
	userA := uuid.New()
	userB := uuid.New()

	events, unsubscribe, err := broker.Subscribe(t.Context(), userB)
	require.NoError(t, err)
	defer func() { _ = unsubscribe() }()

	expected := domain.ChatEvent{
		EventType: domain.EventUserTyping,
		ChatID:    uuid.New(),
		UserID:    uuid.New(),
		IsTyping:  true,
	}

	err = broker.Publish(t.Context(), userA, expected)
	require.NoError(t, err)

	select {
	case ev := <-events:
		require.Failf(t, "unexpected event received", "got: %+v", ev)
	case <-time.After(100 * time.Millisecond):
		// expected timeout: no events received
	}
}

func TestEventBroker_Unsubscribe(t *testing.T) {
	broker := setupBroker(t)
	userA := uuid.New()

	events, unsubscribe, err := broker.Subscribe(t.Context(), userA)
	require.NoError(t, err)
	err = unsubscribe()
	require.NoError(t, err)

	select {
	case _, ok := <-events:
		require.False(t, ok, "events channel must be closed after unsubscribe")
	case <-time.After(time.Second):
		require.Fail(t, "timeout waiting for events channel to close")
	}
}
