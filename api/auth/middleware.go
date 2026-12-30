package auth

import (
	"gnt-cc/config"
	"gnt-cc/middleware"
	"net/http"
	"time"

	jwt "github.com/appleboy/gin-jwt/v2"
	"github.com/gin-gonic/gin"
	log "github.com/sirupsen/logrus"
)

const identityKey = "id"

type Credentials struct {
	Username string `form:"username" json:"username" binding:"required"`
	Password string `form:"password" json:"password" binding:"required"`
}

func GetMiddleware() (ginJWTMiddleware *jwt.GinJWTMiddleware) {
	ginJWTMiddleware, err := jwt.New(&jwt.GinJWTMiddleware{
		Realm:       "gnt-cc",
		Key:         []byte(config.Get().JwtSigningKey),
		Timeout:     config.Get().JwtExpire,
		MaxRefresh:  time.Hour,
		IdentityKey: identityKey,
		PayloadFunc: func(data interface{}) jwt.MapClaims {
			if v, ok := data.(*User); ok {
				return jwt.MapClaims{
					identityKey: v.Username,
				}
			}
			return jwt.MapClaims{}
		},
		IdentityHandler: func(c *gin.Context) interface{} {
			claims := jwt.ExtractClaims(c)
			return &User{
				Username: claims["id"].(string),
			}
		},
		Authenticator: func(c *gin.Context) (interface{}, error) {
			var loginVals Credentials
			if err := c.ShouldBind(&loginVals); err != nil {
				return "", jwt.ErrMissingLoginValues
			}
			userID := loginVals.Username
			password := loginVals.Password

			if validateUser(userID, password) {
				// LoginHandler never sets JWT_PAYLOAD, so the access
				// log cannot read the identity from claims for this
				// request; hand it over directly
				c.Set("login-username", userID)
				log.WithFields(log.Fields{
					"user":    userID,
					"ip":      c.ClientIP(),
					"auth":    config.Get().AuthenticationMethod,
					"request": middleware.RequestIDFrom(c),
				}).Info("login successful")
				return &User{
					Username: userID,
				}, nil
			}
			// the Unauthorized handler skips /login (it fires for every
			// failed login attempt), so log the failure here instead;
			// backend-specific detail already comes from user.go
			log.WithFields(log.Fields{
				"user":    userID,
				"ip":      c.ClientIP(),
				"auth":    config.Get().AuthenticationMethod,
				"request": middleware.RequestIDFrom(c),
			}).Warn("login failed")
			return nil, jwt.ErrFailedAuthentication
		},
		Authorizator: func(data interface{}, c *gin.Context) bool {
			// for now we just validate if the data is valid User struct
			if _, ok := data.(*User); ok {
				return true
			}

			return false
		},
		Unauthorized: func(c *gin.Context, code int, message string) {
			// bad or expired token on an authenticated route; the gin
			// access log shows the request, this names the reason.
			// Failed logins are skipped: auth failure is already
			// warned about with the username in user.go.
			if c.Request.URL.Path != "/api/v1/login" {
				log.WithFields(log.Fields{
					"ip":      c.ClientIP(),
					"request": middleware.RequestIDFrom(c),
					"route":   c.Request.Method + " " + c.Request.URL.Path,
				}).Warn("unauthorized request")
			}
			c.JSON(code, gin.H{
				"code":    code,
				"message": message,
			})
		},

		SendCookie:     true,
		CookieHTTPOnly: true,
		SecureCookie:   true,
		CookieName:     "jwt",
		TokenLookup:    "cookie:jwt",
		CookieSameSite: http.SameSiteLaxMode,

		TimeFunc: time.Now,
	})

	if err != nil {
		log.Errorf("Error initializing JWT middleware: %s", err)
	}

	return
}
