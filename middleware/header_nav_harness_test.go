package middleware

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/model"
	"github.com/gin-gonic/gin"
	"github.com/golang-jwt/jwt/v5"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestHeaderNavPricingAuthAllowsHarnessCatalogReadAndBlocksAnonymous(t *testing.T) {
	gin.SetMode(gin.TestMode)
	db := setupHarnessJWTTestDB(t)
	require.NoError(t, db.Create(&model.Token{
		Id:     5,
		UserId: 1,
		Key:    "internalservicekey000000000000000000000000",
		Name:   "harness-platform-service",
		Status: common.TokenStatusEnabled,
	}).Error)

	signer := newHarnessTestSigner(t, "gw-test-20261220")
	otherSigner := newHarnessTestSigner(t, "gw-test-20261220")
	jwks := newHarnessTestJWKS(t, signer.jwks())
	setupHarnessJWTOptions(t, jwks.server.URL, `{"harness-gateway":5}`)

	setHeaderNavOption := func(raw string) {
		common.OptionMapRWMutex.Lock()
		common.OptionMap["HeaderNavModules"] = raw
		common.OptionMapRWMutex.Unlock()
	}

	router := gin.New()
	router.GET("/api/pricing", HeaderNavModuleAuth("pricing"), func(c *gin.Context) {
		c.JSON(http.StatusOK, gin.H{"success": true})
	})

	now := time.Now()
	validCatalogJWT := signer.token(t, jwt.MapClaims{
		"iss":   "harness",
		"aud":   "new-api",
		"sub":   "harness-gateway",
		"scope": "gateway.catalog.read",
		"jti":   "11111111-2222-3333-4444-555555555555",
		"iat":   now.Unix(),
		"nbf":   now.Unix(),
		"exp":   now.Add(5 * time.Minute).Unix(),
	})
	chatOnlyJWT := signer.token(t, jwt.MapClaims{
		"iss":   "harness",
		"aud":   "new-api",
		"sub":   "harness-gateway",
		"scope": "gateway.chat",
		"jti":   "11111111-2222-3333-4444-666666666666",
		"iat":   now.Unix(),
		"nbf":   now.Unix(),
		"exp":   now.Add(5 * time.Minute).Unix(),
	})
	forgedJWT := otherSigner.token(t, jwt.MapClaims{
		"iss":   "harness",
		"aud":   "new-api",
		"sub":   "harness-gateway",
		"scope": "gateway.catalog.read",
		"jti":   "11111111-2222-3333-4444-777777777777",
		"iat":   now.Unix(),
		"nbf":   now.Unix(),
		"exp":   now.Add(5 * time.Minute).Unix(),
	})

	setHeaderNavOption(`{"pricing":{"enabled":true,"requireAuth":true}}`)

	// 1. Anonymous request is blocked with 401
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/api/pricing", nil)
	router.ServeHTTP(rec, req)
	assert.Equal(t, http.StatusUnauthorized, rec.Code)

	// 2. Verified Harness RS256 JWT with gateway.catalog.read passes with 200
	rec = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodGet, "/api/pricing", nil)
	req.Header.Set("Authorization", "Bearer "+validCatalogJWT)
	router.ServeHTTP(rec, req)
	assert.Equal(t, http.StatusOK, rec.Code)

	// 3. Verified Harness RS256 JWT lacking gateway.catalog.read is rejected with 403
	rec = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodGet, "/api/pricing", nil)
	req.Header.Set("Authorization", "Bearer "+chatOnlyJWT)
	router.ServeHTTP(rec, req)
	assert.Equal(t, http.StatusForbidden, rec.Code)

	// 4. Forged RS256 JWT is rejected with 401
	rec = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodGet, "/api/pricing", nil)
	req.Header.Set("Authorization", "Bearer "+forgedJWT)
	router.ServeHTTP(rec, req)
	assert.Equal(t, http.StatusUnauthorized, rec.Code)

	// 5. Even when public pricing square is disabled (enabled=false), verified Harness catalog sync still passes
	setHeaderNavOption(`{"pricing":{"enabled":false,"requireAuth":true}}`)
	rec = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodGet, "/api/pricing", nil)
	router.ServeHTTP(rec, req)
	assert.Equal(t, http.StatusForbidden, rec.Code)

	rec = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodGet, "/api/pricing", nil)
	req.Header.Set("Authorization", "Bearer "+validCatalogJWT)
	router.ServeHTTP(rec, req)
	assert.Equal(t, http.StatusOK, rec.Code)
}
