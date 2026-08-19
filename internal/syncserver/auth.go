package syncserver

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"net/http"
	"strings"
	"time"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

type registrationRequest struct {
	DisplayName string `json:"displayName"`
}

type registrationResponse struct {
	Account Account `json:"account"`
	UserKey string  `json:"userKey"`
}

// handleRegister 在管理员开放申请时直接签发永久用户密钥。
// 事务锁住固定配置行，使并发首次申请中只有一个用户能原子成为管理员。
func (s *Server) handleRegister(response http.ResponseWriter, request *http.Request) {
	var input registrationRequest
	if err := decodeJSON(response, request, &input); err != nil {
		writeError(response, http.StatusBadRequest, "invalid_json", "invalid request body")
		return
	}
	displayName := strings.TrimSpace(input.DisplayName)
	if displayName == "" || len([]rune(displayName)) > 80 {
		writeError(response, http.StatusBadRequest, "invalid_display_name", "displayName must contain 1 to 80 characters")
		return
	}

	var result registrationResponse
	err := s.db.WithContext(request.Context()).Transaction(func(transaction *gorm.DB) error {
		var serverConfig serverConfigModel
		if err := transaction.Clauses(clause.Locking{Strength: "UPDATE"}).First(&serverConfig, "id = ?", 1).Error; err != nil {
			return err
		}
		if !serverConfig.RegistrationEnabled {
			return errRegistrationDisabled
		}
		var adminCount int64
		if err := transaction.Model(&userModel{}).Where("is_admin = true AND disabled = false").Count(&adminCount).Error; err != nil {
			return err
		}
		userID := mustRandomValue(18)
		user := userModel{
			ID: userID, LegacyEmail: userID + "@key.local", DisplayName: displayName,
			LegacyPasswordHash: "", IsAdmin: adminCount == 0,
		}
		if err := transaction.Create(&user).Error; err != nil {
			return err
		}
		issued, err := issueAccessKey(transaction, user.ID, "primary")
		if err != nil {
			return err
		}
		result = registrationResponse{Account: publicAccount(user), UserKey: issued.UserKey}
		return nil
	})
	if errors.Is(err, errRegistrationDisabled) {
		writeError(response, http.StatusForbidden, "registration_disabled", "registration is disabled")
		return
	}
	if err != nil {
		s.logger.Error("register key account", "error", err)
		writeError(response, http.StatusInternalServerError, "registration_failed", "unable to create key account")
		return
	}
	writeJSON(response, http.StatusCreated, result)
}

func (s *Server) requireAccount(next http.Handler) http.Handler {
	return http.HandlerFunc(func(response http.ResponseWriter, request *http.Request) {
		userKey := bearerToken(request.Header.Get("Authorization"))
		if userKey == "" {
			writeError(response, http.StatusUnauthorized, "authentication_required", "a user key is required")
			return
		}
		type keyAccountRow struct {
			KeyID        string
			UserID       string
			IsAdmin      bool
			KeyDisabled  bool
			UserDisabled bool
			LastUsedAt   int64
		}
		var row keyAccountRow
		err := s.db.WithContext(request.Context()).Table(accessKeyTableName+" AS access_keys").
			Select("access_keys.id AS key_id, access_keys.user_id, access_keys.disabled AS key_disabled, access_keys.last_used_at, users.is_admin, users.disabled AS user_disabled").
			Joins("JOIN "+userTableName+" AS users ON users.id = access_keys.user_id").
			Where("access_keys.key_hash = ?", hashUserKey(userKey)).Take(&row).Error
		if err != nil || row.KeyDisabled || row.UserDisabled {
			writeError(response, http.StatusUnauthorized, "invalid_user_key", "user key is invalid or disabled")
			return
		}
		if row.LastUsedAt < time.Now().Add(-time.Hour).UnixMilli() {
			// 每小时最多写一次使用时间，避免高频阅读同步把鉴权表变成写热点。
			_ = s.db.WithContext(request.Context()).Model(&accessKeyModel{}).Where("id = ?", row.KeyID).
				UpdateColumn("last_used_at", unixMilliNow()).Error
		}
		ctx := context.WithValue(request.Context(), accountContextKey, authenticatedAccount{
			UserID: row.UserID, KeyID: row.KeyID, IsAdmin: row.IsAdmin,
		})
		next.ServeHTTP(response, request.WithContext(ctx))
	})
}

func (s *Server) requireAdmin(next http.Handler) http.Handler {
	return s.requireAccount(http.HandlerFunc(func(response http.ResponseWriter, request *http.Request) {
		if !accountFromContext(request.Context()).IsAdmin {
			writeError(response, http.StatusForbidden, "admin_required", "administrator key is required")
			return
		}
		next.ServeHTTP(response, request)
	}))
}

func (s *Server) handleMe(response http.ResponseWriter, request *http.Request) {
	account := accountFromContext(request.Context())
	var user userModel
	if err := s.db.WithContext(request.Context()).First(&user, "id = ? AND disabled = false", account.UserID).Error; err != nil {
		writeError(response, http.StatusUnauthorized, "account_missing", "account no longer exists")
		return
	}
	writeJSON(response, http.StatusOK, publicAccount(user))
}

func publicAccount(user userModel) Account {
	return Account{ID: user.ID, DisplayName: user.DisplayName, IsAdmin: user.IsAdmin, Revision: user.SyncRevision}
}

func issueAccessKey(database *gorm.DB, userID string, label string) (IssuedKey, error) {
	randomPart, err := randomValue(32)
	if err != nil {
		return IssuedKey{}, err
	}
	userKey := "nrk_" + randomPart
	keyID := mustRandomValue(12)
	if err := database.Create(&accessKeyModel{
		ID: keyID, UserID: userID, KeyHash: hashUserKey(userKey), Label: label,
	}).Error; err != nil {
		return IssuedKey{}, err
	}
	return IssuedKey{UserID: userID, KeyID: keyID, UserKey: userKey}, nil
}

func randomValue(byteCount int) (string, error) {
	buffer := make([]byte, byteCount)
	if _, err := rand.Read(buffer); err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(buffer), nil
}

func mustRandomValue(byteCount int) string {
	value, err := randomValue(byteCount)
	if err != nil {
		panic(err)
	}
	return value
}

func hashUserKey(userKey string) string {
	digest := sha256.Sum256([]byte(userKey))
	return hex.EncodeToString(digest[:])
}

var errRegistrationDisabled = errors.New("registration disabled")
