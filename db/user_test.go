package db_test

import (
	"blockexchange/types"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
)

func TestUserBio(t *testing.T) {
	repos := CreateTestDatabase(t)

	u := &types.User{
		Name: "test_" + uuid.NewString(),
		Type: types.UserTypeLocal,
	}
	assert.NoError(t, repos.UserRepo.CreateUser(u))

	stored, err := repos.UserRepo.GetUserByUID(u.UID)
	assert.NoError(t, err)
	assert.Equal(t, "", stored.Bio)

	assert.NoError(t, repos.UserRepo.UpdateBio(u.UID, "# Hello\nI build *castles*"))
	stored, err = repos.UserRepo.GetUserByUID(u.UID)
	assert.NoError(t, err)
	assert.Equal(t, "# Hello\nI build *castles*", stored.Bio)

	// clearing works, unlike UpdateUser with a zero value
	assert.NoError(t, repos.UserRepo.UpdateBio(u.UID, ""))
	stored, err = repos.UserRepo.GetUserByUID(u.UID)
	assert.NoError(t, err)
	assert.Equal(t, "", stored.Bio)
}

// empty arguments must not match an arbitrary row (gorm drops zero values of struct conditions)
func TestEmptyLookupsMatchNothing(t *testing.T) {
	repos := CreateTestDatabase(t)

	u := &types.User{Name: "test_" + uuid.NewString(), Type: types.UserTypeLocal}
	assert.NoError(t, repos.UserRepo.CreateUser(u))
	c := &types.Collection{UserUID: u.UID, Name: "test_" + uuid.NewString()}
	assert.NoError(t, repos.CollectionRepo.CreateCollection(c))

	user, err := repos.UserRepo.GetUserByName("")
	assert.NoError(t, err)
	assert.Nil(t, user)

	// uuid columns: an empty uid is a query error, but never a row
	user, _ = repos.UserRepo.GetUserByUID("")
	assert.Nil(t, user)

	collection, _ := repos.CollectionRepo.GetCollectionByUserUIDAndName("", c.Name)
	assert.Nil(t, collection)

	collection, err = repos.CollectionRepo.GetCollectionByUserUIDAndName(u.UID, c.Name)
	assert.NoError(t, err)
	assert.NotNil(t, collection)
}
