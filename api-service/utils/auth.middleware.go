package utils

import (
	redis "api-service/config"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"strconv"
	"sync"

	"net/http"
	"strings"
	"time"

	"github.com/golang-jwt/jwt/v4"
)

var secretKey = []byte("ihuegrbnor7nou3hu3uh3uh3")

type UserDTO struct {
	ID        int    `json:"id"`
	FirstName string `json:"fname"`
	LastName  string `json:"lname"`
	Username  string `json:"username"`
	Password  string `json:"password"`
	RoleID    int    `json:"roleId"`
	CompanyID int    `json:"companyId"`
	Sex       string `json:"sex"`
	Phone     string `json:"phone"`
	Status    string `json:"status"`
	Token     string `json:"token"`
}

func AuthMiddlewareWithWhiteList(whitelist map[string]bool) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if _, ok := whitelist[r.URL.Path]; ok {
				next.ServeHTTP(w, r)
				return
			}
			authHeader := r.Header.Get("Authorization")

			if authHeader == "" {
				RespondWithError(w, http.StatusUnauthorized, "Authorization header is missing")
				return
			}
			tokenString := strings.TrimPrefix(authHeader, "Bearer ")
			//WarnLog(tokenString, "Token String")
			token, err := jwt.Parse(tokenString, func(token *jwt.Token) (interface{}, error) {
				// Validate the signing method
				if _, ok := token.Method.(*jwt.SigningMethodHMAC); !ok {
					ErrorLog("Unexpected signing method", "Error")
					return nil, fmt.Errorf("unexpected signing method: %v", token.Header["alg"])

				}
				return []byte(secretKey), nil
			})
			if err != nil {
				ErrorLog("Error parsing token", err.Error())

				RespondWithError(w, http.StatusUnauthorized, "Invalid token format")
				return
			}

			if !token.Valid {

				RespondWithError(w, http.StatusUnauthorized, "Invalid token")
				return
			}

			claims, ok := token.Claims.(jwt.MapClaims)
			if !ok {
				RespondWithError(w, http.StatusUnauthorized, "Invalid token claims")
				return
			}
			userID := int(claims["id"].(float64))
			userData, err := redis.Get(fmt.Sprintf("user:%d", userID))

			if err != nil {
				RespondWithError(w, http.StatusUnauthorized, "Token expired or not found")
				return
			}
			var user UserDTO
			if err := json.Unmarshal([]byte(userData), &user); err != nil {
				// Handle error if unable to decode JSON
				RespondWithError(w, http.StatusInternalServerError, "Failed to decode user data")
				return
			}
			// check request token & redis token
			if tokenString != user.Token {
				RespondWithError(w, http.StatusUnauthorized, "Your Account login on other device ")
				return
			}
			key := fmt.Sprintf("user:%d", userID)
			expiration := time.Minute * 30
			if err := redis.UpdateExpiration(key, expiration); err != nil {
				RespondWithError(w, http.StatusInternalServerError, "Failed to refresh token expiration")
				return
			}

			next.ServeHTTP(w, r)
		})
	}
}
func decryptToken(tokenString string) (*UserDTO, error) {
	// Parse the JWT token
	token, err := jwt.Parse(tokenString, func(token *jwt.Token) (interface{}, error) {
		// Check the signing method
		if _, ok := token.Method.(*jwt.SigningMethodHMAC); !ok {
			return nil, fmt.Errorf("unexpected signing method: %v", token.Header["alg"])
		}
		// Return the secret key to validate the token
		return secretKey, nil
	})
	if err != nil {
		return nil, err
	}

	// Check if the token is valid
	if !token.Valid {
		return nil, errors.New("invalid token")
	}

	// Extract claims from the token
	claims, ok := token.Claims.(jwt.MapClaims)
	if !ok {
		return nil, errors.New("invalid token claims")
	}

	// Extract user information from claims
	userID := int(claims["sub"].(float64)) // Assuming 'sub' claim contains the user ID
	username := claims["username"].(string)
	// Extract other user information as needed

	// Create and return the user object
	user := &UserDTO{
		ID:       userID,
		Username: username,
		// Set other user properties here
	}
	return user, nil
}

type RolePermissions struct {
	Permissions []string `json:"permissions"`
	Roles       []string `json:"roles"`
}

var (
	ctx             = context.Background()
	permissionCache = make(map[string]RolePermissions)
	cacheMutex      sync.RWMutex
	cacheTTL        = 10 * time.Minute // Cache time-to-live
)

func HasPermission(requiredPermission string) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			roleIdStr := r.Header.Get("Roleid") // Assuming role ID is passed in the header
			if roleIdStr == "" {
				RespondWithError(w, http.StatusUnauthorized, "Request Unauthorized")
				return
			}

			// Check in-memory cache first
			cacheMutex.RLock()
			rolePermissions, found := permissionCache[roleIdStr]
			cacheMutex.RUnlock()

			// Convert role ID from string to int
			roleId, err := strconv.Atoi(roleIdStr)
			if err != nil {
				RespondWithError(w, http.StatusUnauthorized, "Unauthorized, Invalid Role ID")
				return
			}

			// If not found in cache, fetch from Redis
			if !found {
				// Fetch user permissions from Redis
				permissions, err := redis.Get(fmt.Sprintf("role:%d", roleId))
				if err != nil {
					RespondWithError(w, http.StatusInternalServerError, "Unauthorized, Error fetching permissions")
					return
				}

				// Unmarshal permissions JSON into RolePermissions struct
				if err := json.Unmarshal([]byte(permissions), &rolePermissions); err != nil {
					log.Printf("Error unmarshalling permissions: %v", err)
					RespondWithError(w, http.StatusInternalServerError, "Unauthorized, Internal Server Error")
					return
				}

				// Cache the permissions
				cacheMutex.Lock()
				permissionCache[roleIdStr] = rolePermissions
				cacheMutex.Unlock()

				// Start a goroutine to remove the entry after TTL
				go func(roleIdStr string) {
					time.Sleep(cacheTTL)
					cacheMutex.Lock()
					delete(permissionCache, roleIdStr)
					cacheMutex.Unlock()
				}(roleIdStr)
			}

			// Check if user has the required permission
			hasPermission := false
			for _, perm := range rolePermissions.Permissions {
				if perm == requiredPermission {
					hasPermission = true
					break
				}
			}

			if !hasPermission {
				RespondWithError(w, http.StatusForbidden, "Unauthorized, Forbidden")
				return
			}

			next.ServeHTTP(w, r)
		})
	}
}
