package db_test

import (
	"blockexchange/types"
	"fmt"
	"math/rand"
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestSchemaWasmState(t *testing.T) {
	repos := CreateTestDatabase(t)

	createUser := func() *types.User {
		u := &types.User{Name: fmt.Sprintf("test_%d", rand.Intn(100000)), Type: types.UserTypeLocal}
		assert.NoError(t, repos.UserRepo.CreateUser(u))
		return u
	}
	owner := createUser()
	admin := createUser()
	s := &types.Schema{UserUID: owner.UID, Name: fmt.Sprintf("test_%d", rand.Intn(100000))}
	assert.NoError(t, repos.SchemaRepo.CreateSchema(s))

	state, err := repos.SchemaWasmStateRepo.Get(s.UID, owner.UID)
	assert.NoError(t, err)
	assert.Nil(t, state)

	player := &types.WasmPlayerState{
		Position:  &types.Vector3{X: 1.5, Y: 2, Z: -3},
		Yaw:       1,
		Inventory: map[string][]string{"main": {"default:stone 10", ""}},
	}
	assert.NoError(t, repos.SchemaWasmStateRepo.Set(&types.SchemaWasmState{SchemaUID: s.UID, UserUID: owner.UID, State: player}))
	state, err = repos.SchemaWasmStateRepo.Get(s.UID, owner.UID)
	assert.NoError(t, err)
	assert.Equal(t, player, state.State)
	assert.Greater(t, state.Updated, int64(0))

	// per user
	state, err = repos.SchemaWasmStateRepo.Get(s.UID, admin.UID)
	assert.NoError(t, err)
	assert.Nil(t, state)
	admin_player := &types.WasmPlayerState{Pitch: 0.5}
	assert.NoError(t, repos.SchemaWasmStateRepo.Set(&types.SchemaWasmState{SchemaUID: s.UID, UserUID: admin.UID, State: admin_player}))

	// replace
	player2 := &types.WasmPlayerState{WieldIndex: 2}
	assert.NoError(t, repos.SchemaWasmStateRepo.Set(&types.SchemaWasmState{SchemaUID: s.UID, UserUID: owner.UID, State: player2}))
	state, err = repos.SchemaWasmStateRepo.Get(s.UID, owner.UID)
	assert.NoError(t, err)
	assert.Equal(t, player2, state.State)
	state, err = repos.SchemaWasmStateRepo.Get(s.UID, admin.UID)
	assert.NoError(t, err)
	assert.Equal(t, admin_player, state.State)

	// delete, only the own one
	assert.NoError(t, repos.SchemaWasmStateRepo.Delete(s.UID, owner.UID))
	state, err = repos.SchemaWasmStateRepo.Get(s.UID, owner.UID)
	assert.NoError(t, err)
	assert.Nil(t, state)
	state, err = repos.SchemaWasmStateRepo.Get(s.UID, admin.UID)
	assert.NoError(t, err)
	assert.NotNil(t, state)

	// removed with the schema
	assert.NoError(t, repos.SchemaRepo.DeleteSchema(s.UID))
	state, err = repos.SchemaWasmStateRepo.Get(s.UID, admin.UID)
	assert.NoError(t, err)
	assert.Nil(t, state)
}
