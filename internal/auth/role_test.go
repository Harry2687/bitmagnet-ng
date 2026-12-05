package auth

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestRoles(t *testing.T) {
	t.Parallel()

	t.Run("parses valid roles and rejects unknown ones", func(t *testing.T) {
		t.Parallel()

		r, err := ParseRole("admin")
		require.NoError(t, err)
		assert.Equal(t, RoleAdmin, r)
		assert.True(t, r.IsAdmin())
		assert.True(t, r.CanRead())

		r, err = ParseRole(" READ_ONLY ")
		require.NoError(t, err)
		assert.Equal(t, RoleReadOnly, r)
		assert.False(t, r.IsAdmin())
		assert.True(t, r.CanRead())

		assert.False(t, RoleAnonymous.CanRead())
		assert.False(t, RoleAnonymous.IsAdmin())

		_, err = ParseRole("superuser")
		require.ErrorIs(t, err, ErrInvalidInput)
	})

	t.Run("effective role clamps api key role by user role", func(t *testing.T) {
		t.Parallel()

		assert.Equal(t, RoleAdmin, EffectiveRole(RoleAdmin, RoleAdmin))
		assert.Equal(t, RoleReadOnly, EffectiveRole(RoleAdmin, RoleReadOnly))
		assert.Equal(t, RoleReadOnly, EffectiveRole(RoleReadOnly, RoleAdmin))
		assert.Equal(t, RoleReadOnly, EffectiveRole(RoleReadOnly, RoleReadOnly))
	})
}
