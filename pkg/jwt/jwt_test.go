package jwt_test

import (
	myJWT "mssgr/pkg/jwt"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestJWT(t *testing.T) {
	manager := myJWT.NewManager("test-secret", 15*time.Minute)
	userID := uuid.New()
	t.Run("GenerateAndParseAccessToken", func(t *testing.T) {
		token, err := manager.GenerateAccessToken(userID)
		require.NoError(t, err)
		gotUserID, err := manager.ParseAccessToken(token)
		require.NoError(t, err)
		assert.Equal(t, userID, gotUserID)
	})
	t.Run("ExpiredToken", func(t *testing.T) {
		expiredManager := myJWT.NewManager("test-secret", -time.Minute)
		token, err := expiredManager.GenerateAccessToken(uuid.New())
		require.NoError(t, err)

		_, err = expiredManager.ParseAccessToken(token)
		require.ErrorIs(t, err, jwt.ErrTokenExpired)
	})

	t.Run("OtherSecret", func(t *testing.T) {
		otherManager := myJWT.NewManager("other-secret", 15*time.Minute)
		userID := uuid.New()

		token, err := manager.GenerateAccessToken(userID)
		require.NoError(t, err)

		_, err = otherManager.ParseAccessToken(token)
		require.Error(t, err)
	})

	t.Run("AlgNone", func(t *testing.T) {
		claims := myJWT.Claims{
			UserID: uuid.New(),
			RegisteredClaims: jwt.RegisteredClaims{
				ExpiresAt: jwt.NewNumericDate(time.Now().Add(15 * time.Minute)),
			},
		}

		token, err := jwt.NewWithClaims(jwt.SigningMethodNone, claims).
			SignedString(jwt.UnsafeAllowNoneSignatureType)
		require.NoError(t, err)

		_, err = manager.ParseAccessToken(token)
		require.Error(t, err)
	})

}
