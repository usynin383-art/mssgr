package service

import (
	"mssgr/internal/chat/domain"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestHub(t *testing.T) {
	t.Run("delivery to multiple devices", func(t *testing.T) {
		hub := NewHub()
		userID := uuid.New()
		streamID1, ch1 := hub.Register(userID)
		_, ch2 := hub.Register(userID)
		expected := domain.ChatEvent{
			EventType: domain.EventUserTyping,
			ChatID:    uuid.New(),
			UserID:    uuid.New(),
			IsTyping:  true,
		}
		hub.Publish(userID, expected)

		var actual domain.ChatEvent
		select {
		case actual = <-ch1:
		case <-time.After(200 * time.Millisecond):
			require.Fail(t, "timeout waiting for event on ch1")
		}
		assert.Equal(t, expected, actual)

		actual = domain.ChatEvent{}

		select {
		case actual = <-ch2:
		case <-time.After(200 * time.Millisecond):
			require.Fail(t, "timeout waiting for event on ch2")
		}
		assert.Equal(t, expected, actual)

		hub.Unregister(userID, streamID1)
		_, ok := <-ch1
		require.False(t, ok)

		hub.Publish(userID, expected)

		actual = domain.ChatEvent{}

		select {
		case actual = <-ch2:
		case <-time.After(200 * time.Millisecond):
			require.Fail(t, "timeout waiting for event on ch2")
		}
		assert.Equal(t, expected, actual)

	})
	t.Run("slow consumer does not block", func(t *testing.T) {
		hub := NewHub()
		userID := uuid.New()
		_, ch := hub.Register(userID)
		event := domain.ChatEvent{
			EventType: domain.EventUserTyping,
			ChatID:    uuid.New(),
			UserID:    uuid.New(),
			IsTyping:  true,
		}
		done := make(chan struct{})
		go func() {
			for range 100 {
				hub.Publish(userID, event)
			}
			close(done)
		}()
		select {
		case <-done:
		case <-time.After(200 * time.Millisecond):
			require.Fail(t, "Publish blocked on slow consumer")
		}
		assert.Equal(t, streamBufSize, len(ch))
	})

	t.Run("concurrent register publish unregister", func(_ *testing.T) {
		hub := NewHub()
		userID := uuid.New()
		event := domain.ChatEvent{
			EventType: domain.EventUserTyping,
			ChatID:    uuid.New(),
			UserID:    uuid.New(),
			IsTyping:  true,
		}
		wg := &sync.WaitGroup{}
		for i := 0; i < 30; i++ {
			wg.Add(1)
			go func() {
				defer wg.Done()
				streamID, _ := hub.Register(userID)
				hub.Publish(userID, event)
				hub.Unregister(userID, streamID)
			}()
		}
		wg.Wait()
	})
}
