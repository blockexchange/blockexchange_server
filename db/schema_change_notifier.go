package db

import (
	"sync"
	"time"

	"github.com/lib/pq"
	"github.com/sirupsen/logrus"
)

// postgres NOTIFY channel with the uid of the changed schema as payload, sent by UpdateWithNextMtime
const SchemaChangeChannel = "bx_schema_mtime"

// SchemaChangeNotifier wakes up the waiters on schema mtime changes (long polling of the schema mtimes).
//
// The changes arrive with postgres LISTEN/NOTIFY, so changes committed by other server instances wake up the
// waiters too. A notification is only delivered when the transaction is committed: a woken-up waiter always
// sees the new mtime and schemaparts.
type SchemaChangeNotifier struct {
	lock    sync.Mutex
	waiters map[string]map[*schemaChangeWaiter]bool
	count   int
}

type schemaChangeWaiter struct {
	ch        chan struct{}
	once      sync.Once
	cancelled bool
}

func (w *schemaChangeWaiter) wake() {
	w.once.Do(func() { close(w.ch) })
}

func NewSchemaChangeNotifier() *SchemaChangeNotifier {
	return &SchemaChangeNotifier{
		waiters: map[string]map[*schemaChangeWaiter]bool{},
	}
}

// Subscribe returns a channel that is closed on the next change of one of the given schemas (or on WakeAll).
// The cancel function has to be called when done waiting.
// Subscribe before reading the current mtimes, a change in between would get lost otherwise.
func (n *SchemaChangeNotifier) Subscribe(uids []string) (<-chan struct{}, func()) {
	w := &schemaChangeWaiter{ch: make(chan struct{})}

	n.lock.Lock()
	for _, uid := range uids {
		set := n.waiters[uid]
		if set == nil {
			set = map[*schemaChangeWaiter]bool{}
			n.waiters[uid] = set
		}
		set[w] = true
	}
	n.count++
	n.lock.Unlock()

	cancel := func() {
		n.lock.Lock()
		defer n.lock.Unlock()
		if w.cancelled {
			return
		}
		w.cancelled = true
		for _, uid := range uids {
			set := n.waiters[uid]
			delete(set, w)
			if len(set) == 0 {
				delete(n.waiters, uid)
			}
		}
		n.count--
	}

	return w.ch, cancel
}

// Count returns the number of active subscriptions
func (n *SchemaChangeNotifier) Count() int {
	n.lock.Lock()
	defer n.lock.Unlock()
	return n.count
}

// Notify wakes up the waiters of the given schema
func (n *SchemaChangeNotifier) Notify(uid string) {
	n.lock.Lock()
	defer n.lock.Unlock()
	for w := range n.waiters[uid] {
		w.wake()
	}
}

// WakeAll wakes up all waiters (notifications possibly missed or shutdown), they re-check the mtimes
func (n *SchemaChangeNotifier) WakeAll() {
	n.lock.Lock()
	defer n.lock.Unlock()
	for _, set := range n.waiters {
		for w := range set {
			w.wake()
		}
	}
}

// Listen dispatches the postgres notifications of the schema changes to the waiters, runs until the process exits
func (n *SchemaChangeNotifier) Listen(dsn string) error {
	listener := pq.NewListener(dsn, time.Second, 30*time.Second, func(ev pq.ListenerEventType, err error) {
		if err != nil {
			logrus.WithError(err).WithField("event", ev).Warn("schema change listener")
		}
	})
	err := listener.Listen(SchemaChangeChannel)
	if err != nil {
		listener.Close()
		return err
	}

	go func() {
		for notification := range listener.Notify {
			if notification == nil {
				// reconnected: notifications may have been lost
				n.WakeAll()
				continue
			}
			n.Notify(notification.Extra)
		}
	}()
	return nil
}
