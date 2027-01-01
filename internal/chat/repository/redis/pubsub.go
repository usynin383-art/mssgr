package redis

import (
	"context"
	"encoding/json"
	"fmt"
	"mssgr/internal/chat/domain"

	"github.com/google/uuid"
	"github.com/redis/go-redis/v9"
)

const eventChannelPrefix = "chat:events:"
const subscriberBufSize = 64

type EventBroker struct {
	client *redis.Client
}

func NewEventBroker(client *redis.Client) *EventBroker {
	return &EventBroker{client: client}
}
func channelName(userID uuid.UUID) string {
	return eventChannelPrefix + userID.String()
}
func (b *EventBroker) Publish(ctx context.Context, userID uuid.UUID, event domain.ChatEvent) error {
	const op = "redis.EventBroker.Publish"
	data, err := json.Marshal(event)
	if err != nil {
		return fmt.Errorf("op: %s, %w", op, err)
	}
	err = b.client.Publish(ctx, channelName(userID), data).Err()
	if err != nil {
		return fmt.Errorf("op: %s, %w", op, err)
	}
	return nil
}
func (b *EventBroker) Subscribe(ctx context.Context, userID uuid.UUID) (<-chan domain.ChatEvent, func() error, error) {
	const op = "redis.EventBroker.Subscribe"
	sub := b.client.Subscribe(ctx, channelName(userID))
	if _, err := sub.Receive(ctx); err != nil {
		_ = sub.Close()
		return nil, nil, fmt.Errorf("op: %s, %w", op, err)
	}
	events := make(chan domain.ChatEvent, subscriberBufSize)
	ch := sub.Channel()
	go func() {
		defer close(events)
		for msg := range ch {
			var event domain.ChatEvent
			if err := json.Unmarshal([]byte(msg.Payload), &event); err != nil {
				continue
			}

			select {
			case events <- event:
			case <-ctx.Done():
				return
			}
		}
	}()
	return events, sub.Close, nil
}
