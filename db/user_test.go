package db_test

import (
	"blockexchange/types"
	"fmt"
	"math/rand"
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestUserBio(t *testing.T) {
	repos := CreateTestDatabase(t)

	u := &types.User{
		Name: fmt.Sprintf("test_%d", rand.Intn(100000)),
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
