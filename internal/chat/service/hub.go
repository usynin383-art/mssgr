package service

import (
	"mssgr/internal/chat/domain"
	"sync"

	"github.com/google/uuid"
)

const streamBufSize = 64

type Hub struct {
	mu      sync.RWMutex
	streams map[uuid.UUID]map[uuid.UUID]chan domain.ChatEvent
}

func NewHub() *Hub {
	streams := make(map[uuid.UUID]map[uuid.UUID]chan domain.ChatEvent)
	return &Hub{streams: streams}
}

func (h *Hub) Register(userID uuid.UUID) (uuid.UUID, <-chan domain.ChatEvent) {
	streamID := uuid.New()
	ch := make(chan domain.ChatEvent, streamBufSize)

	h.mu.Lock()
	if h.streams[userID] == nil {
		h.streams[userID] = make(map[uuid.UUID]chan domain.ChatEvent)
	}
	h.streams[userID][streamID] = ch
	h.mu.Unlock()

	return streamID, ch
}

func (h *Hub) Unregister(userID, streamID uuid.UUID) {

	h.mu.Lock()
	defer h.mu.Unlock()
	userStreams, ok := h.streams[userID]
	if !ok {
		return
	}
	ch, ok := userStreams[streamID]
	if !ok {
		return
	}
	close(ch)
	delete(userStreams, streamID)
	if len(userStreams) == 0 {
		delete(h.streams, userID)
	}
}

func (h *Hub) Publish(userID uuid.UUID, event domain.ChatEvent) {

	h.mu.RLock()
	defer h.mu.RUnlock()
	userStreams, ok := h.streams[userID]
	if !ok {
		return
	}
	for _, ch := range userStreams {
		select {
		case ch <- event:
		default:
			continue
		}
	}
}
