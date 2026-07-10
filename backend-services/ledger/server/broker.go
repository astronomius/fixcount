package server

import (
	"context"
	"strconv"
	"sync"
	"sync/atomic"

	pb "github.com/mydungeon/self-accounting-microservices/proto/accounting/v1"
	"google.golang.org/protobuf/proto"
)

// Subscription represents an active streaming channel bound to a client stream.
type Subscription struct {
	ID       string                // Unique registration ID
	OrgID    string                // Bound organization ID (empty represents global replication listener)
	Ch       chan *pb.JournalEntry // Buffered channel emitting new entries
	Overflow chan struct{}         // Channel triggered when buffer overflows
}

// StreamBroker manages active client channels and coordinates the replication broadcasts.
type StreamBroker interface {
	// Subscribe registers a new subscriber channel. The returned function cancels the subscription.
	Subscribe(ctx context.Context, orgID string) (*Subscription, func())

	// Publish broadcasts the journal entry to all registered matching subscriptions.
	Publish(entry *pb.JournalEntry)
}

// MemoryStreamBroker implements a thread-safe, in-memory StreamBroker.
type MemoryStreamBroker struct {
	mu          sync.RWMutex
	subscribers map[string]*Subscription
	nextID      uint64
}

// NewMemoryStreamBroker creates a new instance of MemoryStreamBroker.
func NewMemoryStreamBroker() *MemoryStreamBroker {
	return &MemoryStreamBroker{
		subscribers: make(map[string]*Subscription),
	}
}

func (b *MemoryStreamBroker) Subscribe(ctx context.Context, orgID string) (*Subscription, func()) {
	b.mu.Lock()
	defer b.mu.Unlock()

	idVal := atomic.AddUint64(&b.nextID, 1)
	id := strconv.FormatUint(idVal, 10)

	sub := &Subscription{
		ID:       id,
		OrgID:    orgID,
		Ch:       make(chan *pb.JournalEntry, 100), // Buffered channel to prevent blocking publisher
		Overflow: make(chan struct{}, 1),           // Buffered channel to prevent blocking on overflow trigger
	}
	b.subscribers[id] = sub

	cancel := func() {
		b.mu.Lock()
		defer b.mu.Unlock()
		if _, exists := b.subscribers[id]; exists {
			delete(b.subscribers, id)
			close(sub.Ch)
			close(sub.Overflow)
		}
	}

	return sub, cancel
}

func (b *MemoryStreamBroker) Publish(entry *pb.JournalEntry) {
	b.mu.RLock()
	defer b.mu.RUnlock()

	for _, sub := range b.subscribers {
		// Broadcast if OrgID matches or if subscription OrgID is empty (global listener)
		if sub.OrgID == "" || sub.OrgID == entry.OrgId {
			clonedEntry := proto.Clone(entry).(*pb.JournalEntry)
			select {
			case sub.Ch <- clonedEntry:
			default:
				// Buffer full or slow consumer, trigger overflow
				select {
				case sub.Overflow <- struct{}{}:
				default:
				}
			}
		}
	}
}
