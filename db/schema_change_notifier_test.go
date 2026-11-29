package db_test

import (
	"blockexchange/db"
	"blockexchange/testutils"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
)

func isClosed(ch <-chan struct{}) bool {
	select {
	case <-ch:
		return true
	default:
		return false
	}
}

func TestSchemaChangeNotifier(t *testing.T) {
	n := db.NewSchemaChangeNotifier()
	uid1, uid2, uid3 := uuid.NewString(), uuid.NewString(), uuid.NewString()

	ch1, cancel1 := n.Subscribe([]string{uid1, uid2})
	ch2, cancel2 := n.Subscribe([]string{uid2})
	assert.Equal(t, 2, n.Count())

	// other schema
	n.Notify(uid3)
	assert.False(t, isClosed(ch1))
	assert.False(t, isClosed(ch2))

	n.Notify(uid1)
	assert.True(t, isClosed(ch1))
	assert.False(t, isClosed(ch2))

	// repeated notifications don't close twice
	n.Notify(uid2)
	n.Notify(uid2)
	assert.True(t, isClosed(ch2))

	cancel1()
	cancel1()
	cancel2()
	assert.Equal(t, 0, n.Count())

	// cancelled subscriptions aren't woken up
	ch3, cancel3 := n.Subscribe([]string{uid1})
	cancel3()
	n.Notify(uid1)
	assert.False(t, isClosed(ch3))

	// wake all
	ch4, cancel4 := n.Subscribe([]string{uid3})
	defer cancel4()
	n.WakeAll()
	assert.True(t, isClosed(ch4))
}

// a committed UpdateWithNextMtime wakes up the waiters through postgres NOTIFY, a rolled back one doesn't
func TestSchemaChangeNotifierListen(t *testing.T) {
	repos := CreateTestDatabase(t)
	user := testutils.CreateUser(repos.UserRepo, t, nil)
	schema := testutils.CreateSchema(repos.SchemaRepo, t, user, nil)

	changed, cancel := repos.SchemaChanges.Subscribe([]string{schema.UID})
	defer cancel()

	// rolled back
	err := repos.SchemaPartRepo.UpdateWithNextMtime(schema.UID, func(repo *db.SchemaPartRepository, mtime int64) error {
		return assert.AnError
	})
	assert.ErrorIs(t, err, assert.AnError)
	select {
	case <-changed:
		t.Fatal("woken up by a rolled back change")
	case <-time.After(300 * time.Millisecond):
	}

	// committed
	err = repos.SchemaPartRepo.UpdateWithNextMtime(schema.UID, func(repo *db.SchemaPartRepository, mtime int64) error {
		part := createPart(schema, 0)
		part.Mtime = mtime
		return repo.CreateOrUpdateSchemaPart(part)
	})
	assert.NoError(t, err)
	select {
	case <-changed:
	case <-time.After(5 * time.Second):
		t.Fatal("not woken up by the change")
	}
}
