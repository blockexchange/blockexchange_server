package db

import (
	"database/sql"
	"encoding/json"
	"time"

	"github.com/lib/pq"
	"github.com/sirupsen/logrus"
)

// postgres NOTIFY channel for irc messages, json encoded lines as payload
const IRCRelayChannel = "bx_irc"

// IRCRelay forwards irc messages from the nodes without irc connection to the worker node (postgres LISTEN/NOTIFY).
//
// Delivery is best-effort: messages published while the worker isn't listening are lost.
type IRCRelay struct {
	db  *sql.DB
	dsn string
}

func NewIRCRelay(db *sql.DB, dsn string) *IRCRelay {
	return &IRCRelay{db: db, dsn: dsn}
}

// Publish sends the lines to the listening node (payload limit of postgres: ~8000 bytes)
func (r *IRCRelay) Publish(lines []string) error {
	payload, err := json.Marshal(lines)
	if err != nil {
		return err
	}
	_, err = r.db.Exec("select pg_notify($1, $2)", IRCRelayChannel, string(payload))
	return err
}

// Listen calls fn with the published lines, on a dedicated connection, runs until the process exits
func (r *IRCRelay) Listen(fn func(lines []string)) error {
	listener := pq.NewListener(r.dsn, time.Second, 30*time.Second, func(ev pq.ListenerEventType, err error) {
		if err != nil {
			logrus.WithError(err).WithField("event", ev).Warn("irc relay listener")
		}
	})
	err := listener.Listen(IRCRelayChannel)
	if err != nil {
		listener.Close()
		return err
	}

	go func() {
		for notification := range listener.Notify {
			if notification == nil {
				// reconnected, messages in between are lost
				continue
			}
			lines := []string{}
			err := json.Unmarshal([]byte(notification.Extra), &lines)
			if err != nil {
				logrus.WithError(err).Warn("invalid irc relay payload")
				continue
			}
			fn(lines)
		}
	}()
	return nil
}
