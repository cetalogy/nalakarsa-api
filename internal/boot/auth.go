package boot

import (
	"crypto/subtle"
	"net/http"
	"os"
	"strings"

	"github.com/gin-gonic/gin"
	"nalakarsa/internal/servicebus"
)

func InternalAuth(envNames ...string) gin.HandlerFunc {
	tokens := make([]string, len(envNames))
	for i, name := range envNames {
		tokens[i] = os.Getenv(name)
	}
	return func(c *gin.Context) {
		token := bearerToken(c)
		for _, allowed := range tokens {
			if matchesToken(token, allowed) {
				c.Next()
				return
			}
		}
		c.AbortWithStatus(http.StatusUnauthorized)
	}
}

func EventAuth(tokenEnvByPrefix map[string]string) gin.HandlerFunc {
	tokens := make(map[string]string, len(tokenEnvByPrefix))
	for prefix, envName := range tokenEnvByPrefix {
		tokens[prefix] = os.Getenv(envName)
	}
	return func(c *gin.Context) {
		prefix, _, _ := strings.Cut(servicebus.EventKind(c), ".")
		if !matchesToken(bearerToken(c), tokens[prefix]) {
			c.AbortWithStatus(http.StatusUnauthorized)
			return
		}
		c.Next()
	}
}

func bearerToken(c *gin.Context) string {
	scheme, token, _ := strings.Cut(c.GetHeader("Authorization"), " ")
	if !strings.EqualFold(scheme, "Bearer") {
		return ""
	}
	return token
}

func matchesToken(received, expected string) bool {
	return expected != "" && subtle.ConstantTimeCompare([]byte(received), []byte(expected)) == 1
}
