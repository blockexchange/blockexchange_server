package db_test

import (
	"blockexchange/types"
	"fmt"
	"math/rand"
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestSchemaViewCamera(t *testing.T) {
	repos := CreateTestDatabase(t)

	u := &types.User{
		Name: fmt.Sprintf("test_%d", rand.Intn(100000)),
		Type: types.UserTypeLocal,
	}
	assert.NoError(t, repos.UserRepo.CreateUser(u))
	s := &types.Schema{UserUID: u.UID, Name: fmt.Sprintf("test_%d", rand.Intn(100000))}
	assert.NoError(t, repos.SchemaRepo.CreateSchema(s))

	stored, err := repos.SchemaRepo.GetSchemaByUID(s.UID)
	assert.NoError(t, err)
	assert.Nil(t, stored.ViewCamera)

	camera := &types.SchemaViewCamera{
		Position: types.Vector3{X: 1.5, Y: 2, Z: -3},
		Target:   types.Vector3{X: 4, Y: 5, Z: 6.25},
	}
	assert.NoError(t, repos.SchemaRepo.UpdateViewCamera(s.UID, camera))
	stored, err = repos.SchemaRepo.GetSchemaByUID(s.UID)
	assert.NoError(t, err)
	assert.Equal(t, camera, stored.ViewCamera)
	mtime := stored.Mtime

	// the search (raw sql, not gorm) returns it too
	search := func() *types.SchemaViewCamera {
		list, err := repos.SchemaSearchRepo.Search(&types.SchemaSearchRequest{SchemaUID: &s.UID})
		assert.NoError(t, err)
		assert.Len(t, list, 1)
		return list[0].Schema.ViewCamera
	}
	assert.Equal(t, camera, search())

	// other updates keep the camera
	stored.Description = "changed"
	assert.NoError(t, repos.SchemaRepo.UpdateSchema(stored))
	stored, err = repos.SchemaRepo.GetSchemaByUID(s.UID)
	assert.NoError(t, err)
	assert.Equal(t, camera, stored.ViewCamera)
	assert.Equal(t, "changed", stored.Description)
	assert.Equal(t, mtime, stored.Mtime)

	// clear
	assert.NoError(t, repos.SchemaRepo.UpdateViewCamera(s.UID, nil))
	stored, err = repos.SchemaRepo.GetSchemaByUID(s.UID)
	assert.NoError(t, err)
	assert.Nil(t, stored.ViewCamera)
	assert.Nil(t, search())
}
