// Package events is a small in-process publish and subscribe hub, used to push live updates over server-sent events.
package events

import "sync"

// Event is one message for subscribers.
type Event struct {
	Topic string
	Name  string
	Data  any
}

// Hub fans events out to subscribers. Slow subscribers lose events instead of blocking the publisher.
type Hub struct {
	mu          sync.Mutex
	subscribers map[string]map[chan Event]struct{}
	versions    map[string]uint64
}

// NewHub creates an empty hub.
func NewHub() *Hub {
	return &Hub{subscribers: map[string]map[chan Event]struct{}{}, versions: map[string]uint64{}}
}

// Subscribe listens to a topic. Call the returned function to stop.
func (hub *Hub) Subscribe(topic string) (<-chan Event, func()) {
	channel := make(chan Event, 16)
	hub.mu.Lock()
	if hub.subscribers[topic] == nil {
		hub.subscribers[topic] = map[chan Event]struct{}{}
	}
	hub.subscribers[topic][channel] = struct{}{}
	hub.mu.Unlock()

	return channel, func() {
		hub.mu.Lock()
		delete(hub.subscribers[topic], channel)
		hub.mu.Unlock()
	}
}

// Version counts the events published on a topic. It goes up before any subscriber hears the event, so a cache keyed by it can
// never be served after the change it was built before.
func (hub *Hub) Version(topic string) uint64 {
	hub.mu.Lock()
	defer hub.mu.Unlock()

	return hub.versions[topic]
}

// Publish sends an event to every subscriber of its topic.
func (hub *Hub) Publish(event Event) {
	hub.mu.Lock()
	defer hub.mu.Unlock()
	hub.versions[event.Topic]++
	for channel := range hub.subscribers[event.Topic] {
		select {
		case channel <- event:
		default: // a full buffer means the client is behind; it will refetch on the next event
		}
	}
}
