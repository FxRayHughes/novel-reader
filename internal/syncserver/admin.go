package syncserver

import (
	"errors"
	"net/http"
	"strings"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

type adminConfigRequest struct {
	RegistrationEnabled    bool `json:"registrationEnabled"`
	MaxUploadMB            int  `json:"maxUploadMB"`
	MinSyncIntervalMinutes int  `json:"minSyncIntervalMinutes"`
	MaxSyncIntervalMinutes int  `json:"maxSyncIntervalMinutes"`
}

type createUserRequest struct {
	DisplayName string `json:"displayName"`
	IsAdmin     bool   `json:"isAdmin"`
	KeyLabel    string `json:"keyLabel"`
}

type updateUserRequest struct {
	DisplayName *string `json:"displayName"`
	IsAdmin     *bool   `json:"isAdmin"`
	Disabled    *bool   `json:"disabled"`
}

type createKeyRequest struct {
	Label string `json:"label"`
}

func (s *Server) handlePublicConfig(response http.ResponseWriter, request *http.Request) {
	config, err := loadServerConfig(s.db.WithContext(request.Context()))
	if err != nil {
		writeError(response, http.StatusInternalServerError, "config_failed", "unable to load server configuration")
		return
	}
	writeJSON(response, http.StatusOK, publicServerConfig(config))
}

func (s *Server) handleGetAdminConfig(response http.ResponseWriter, request *http.Request) {
	s.handlePublicConfig(response, request)
}

func (s *Server) handleUpdateAdminConfig(response http.ResponseWriter, request *http.Request) {
	var input adminConfigRequest
	if err := decodeJSON(response, request, &input); err != nil {
		writeError(response, http.StatusBadRequest, "invalid_json", "invalid request body")
		return
	}
	if err := validateAdminConfig(input); err != nil {
		writeError(response, http.StatusBadRequest, "invalid_config", err.Error())
		return
	}
	updates := map[string]any{
		"registration_enabled":      input.RegistrationEnabled,
		"max_upload_mb":             input.MaxUploadMB,
		"min_sync_interval_minutes": input.MinSyncIntervalMinutes,
		"max_sync_interval_minutes": input.MaxSyncIntervalMinutes,
	}
	if err := s.db.WithContext(request.Context()).Model(&serverConfigModel{}).Where("id = ?", 1).Updates(updates).Error; err != nil {
		writeError(response, http.StatusInternalServerError, "config_failed", "unable to update server configuration")
		return
	}
	s.handlePublicConfig(response, request)
}

func (s *Server) handleListAdminUsers(response http.ResponseWriter, request *http.Request) {
	var users []userModel
	if err := s.db.WithContext(request.Context()).Order("created_at ASC").Find(&users).Error; err != nil {
		writeError(response, http.StatusInternalServerError, "users_failed", "unable to load users")
		return
	}
	var keys []accessKeyModel
	if err := s.db.WithContext(request.Context()).Order("created_at ASC").Find(&keys).Error; err != nil {
		writeError(response, http.StatusInternalServerError, "users_failed", "unable to load user keys")
		return
	}
	keysByUser := make(map[string][]AdminKey)
	for _, key := range keys {
		keysByUser[key.UserID] = append(keysByUser[key.UserID], AdminKey{
			ID: key.ID, Label: key.Label, Disabled: key.Disabled,
			LastUsedAt: key.LastUsedAt, CreatedAt: key.CreatedAt,
		})
	}
	result := make([]AdminUser, 0, len(users))
	for _, user := range users {
		userKeys := keysByUser[user.ID]
		if userKeys == nil {
			userKeys = []AdminKey{}
		}
		result = append(result, AdminUser{
			ID: user.ID, DisplayName: user.DisplayName, IsAdmin: user.IsAdmin,
			Disabled: user.Disabled, CreatedAt: user.CreatedAt, Keys: userKeys,
		})
	}
	writeJSON(response, http.StatusOK, result)
}

func (s *Server) handleCreateAdminUser(response http.ResponseWriter, request *http.Request) {
	var input createUserRequest
	if err := decodeJSON(response, request, &input); err != nil {
		writeError(response, http.StatusBadRequest, "invalid_json", "invalid request body")
		return
	}
	displayName, label, err := validateUserAndKeyLabels(input.DisplayName, input.KeyLabel)
	if err != nil {
		writeError(response, http.StatusBadRequest, "invalid_user", err.Error())
		return
	}
	var issued IssuedKey
	err = s.db.WithContext(request.Context()).Transaction(func(transaction *gorm.DB) error {
		userID := mustRandomValue(18)
		user := userModel{
			ID: userID, LegacyEmail: userID + "@key.local", DisplayName: displayName,
			LegacyPasswordHash: "", IsAdmin: input.IsAdmin,
		}
		if err := transaction.Create(&user).Error; err != nil {
			return err
		}
		created, err := issueAccessKey(transaction, userID, label)
		issued = created
		return err
	})
	if err != nil {
		writeError(response, http.StatusInternalServerError, "create_user_failed", "unable to create user")
		return
	}
	writeJSON(response, http.StatusCreated, issued)
}

func (s *Server) handleUpdateAdminUser(response http.ResponseWriter, request *http.Request) {
	var input updateUserRequest
	if err := decodeJSON(response, request, &input); err != nil {
		writeError(response, http.StatusBadRequest, "invalid_json", "invalid request body")
		return
	}
	userID := request.PathValue("userID")
	err := s.db.WithContext(request.Context()).Transaction(func(transaction *gorm.DB) error {
		// 所有活跃管理员按固定顺序加锁，避免两个管理员并发互相降级后留下零管理员。
		var activeAdmins []userModel
		if err := transaction.Clauses(clause.Locking{Strength: "UPDATE"}).
			Where("is_admin = true AND disabled = false").Order("id ASC").Find(&activeAdmins).Error; err != nil {
			return err
		}
		var user userModel
		if err := transaction.First(&user, "id = ?", userID).Error; err != nil {
			return err
		}
		if input.DisplayName != nil {
			name := strings.TrimSpace(*input.DisplayName)
			if name == "" || len([]rune(name)) > 80 {
				return errors.New("displayName must contain 1 to 80 characters")
			}
			user.DisplayName = name
		}
		willBeAdmin := user.IsAdmin
		willBeDisabled := user.Disabled
		if input.IsAdmin != nil {
			willBeAdmin = *input.IsAdmin
		}
		if input.Disabled != nil {
			willBeDisabled = *input.Disabled
		}
		if user.IsAdmin && !user.Disabled && (!willBeAdmin || willBeDisabled) {
			if len(activeAdmins) == 1 {
				return errLastAdministrator
			}
		}
		user.IsAdmin = willBeAdmin
		user.Disabled = willBeDisabled
		return transaction.Save(&user).Error
	})
	if errors.Is(err, gorm.ErrRecordNotFound) {
		writeError(response, http.StatusNotFound, "user_not_found", "user was not found")
		return
	}
	if errors.Is(err, errLastAdministrator) {
		writeError(response, http.StatusConflict, "last_administrator", "the last active administrator cannot be disabled or demoted")
		return
	}
	if err != nil {
		writeError(response, http.StatusBadRequest, "update_user_failed", err.Error())
		return
	}
	response.WriteHeader(http.StatusNoContent)
}

func (s *Server) handleCreateAdminKey(response http.ResponseWriter, request *http.Request) {
	var input createKeyRequest
	if err := decodeJSON(response, request, &input); err != nil {
		writeError(response, http.StatusBadRequest, "invalid_json", "invalid request body")
		return
	}
	label := strings.TrimSpace(input.Label)
	if label == "" || len([]rune(label)) > 80 {
		writeError(response, http.StatusBadRequest, "invalid_key_label", "key label must contain 1 to 80 characters")
		return
	}
	userID := request.PathValue("userID")
	var count int64
	if err := s.db.WithContext(request.Context()).Model(&userModel{}).Where("id = ?", userID).Count(&count).Error; err != nil || count != 1 {
		writeError(response, http.StatusNotFound, "user_not_found", "user was not found")
		return
	}
	issued, err := issueAccessKey(s.db.WithContext(request.Context()), userID, label)
	if err != nil {
		writeError(response, http.StatusInternalServerError, "create_key_failed", "unable to create user key")
		return
	}
	writeJSON(response, http.StatusCreated, issued)
}

func (s *Server) handleRevokeAdminKey(response http.ResponseWriter, request *http.Request) {
	account := accountFromContext(request.Context())
	keyID := request.PathValue("keyID")
	if keyID == account.KeyID {
		writeError(response, http.StatusConflict, "current_key", "the key authenticating this request cannot revoke itself")
		return
	}
	result := s.db.WithContext(request.Context()).Model(&accessKeyModel{}).
		Where("id = ? AND user_id = ?", keyID, request.PathValue("userID")).Update("disabled", true)
	if result.Error != nil {
		writeError(response, http.StatusInternalServerError, "revoke_key_failed", "unable to revoke user key")
		return
	}
	if result.RowsAffected != 1 {
		writeError(response, http.StatusNotFound, "key_not_found", "user key was not found")
		return
	}
	response.WriteHeader(http.StatusNoContent)
}

func publicServerConfig(config serverConfigModel) PublicServerConfig {
	return PublicServerConfig{
		RegistrationEnabled: config.RegistrationEnabled, MaxUploadMB: config.MaxUploadMB,
		MinSyncIntervalMinutes: config.MinSyncIntervalMinutes,
		MaxSyncIntervalMinutes: config.MaxSyncIntervalMinutes,
	}
}

func validateAdminConfig(input adminConfigRequest) error {
	if input.MaxUploadMB < 1 || input.MaxUploadMB > 2048 {
		return errors.New("maxUploadMB must be between 1 and 2048")
	}
	if input.MinSyncIntervalMinutes < 1 || input.MinSyncIntervalMinutes > 24*60 {
		return errors.New("minSyncIntervalMinutes must be between 1 and 1440")
	}
	if input.MaxSyncIntervalMinutes < input.MinSyncIntervalMinutes || input.MaxSyncIntervalMinutes > 7*24*60 {
		return errors.New("maxSyncIntervalMinutes must be between the minimum and 10080")
	}
	return nil
}

func validateUserAndKeyLabels(displayName string, label string) (string, string, error) {
	displayName = strings.TrimSpace(displayName)
	label = strings.TrimSpace(label)
	if displayName == "" || len([]rune(displayName)) > 80 {
		return "", "", errors.New("displayName must contain 1 to 80 characters")
	}
	if label == "" {
		label = "primary"
	}
	if len([]rune(label)) > 80 {
		return "", "", errors.New("key label must contain at most 80 characters")
	}
	return displayName, label, nil
}

var errLastAdministrator = errors.New("last administrator")
