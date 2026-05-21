package repository

import (
	"llm_demo/entity"
	"sync"
)

type InMemorySessionRepo struct {
	store sync.Map // Safe for concurrent requests
}

func NewInMemorySessionRepo() *InMemorySessionRepo {
	return &InMemorySessionRepo{}
}

func (r *InMemorySessionRepo) GetHistory(sessionID string) []entity.ChatMessage {
	if val, ok := r.store.Load(sessionID); ok {
		return val.([]entity.ChatMessage)
	}
	return []entity.ChatMessage{}
}

func (r *InMemorySessionRepo) AddMessage(sessionID string, msg entity.ChatMessage) {
	history := r.GetHistory(sessionID)
	history = append(history, msg)
	r.store.Store(sessionID, history)
}

func (r *InMemorySessionRepo) ClearSession(sessionID string) {
	r.store.Delete(sessionID)
}
