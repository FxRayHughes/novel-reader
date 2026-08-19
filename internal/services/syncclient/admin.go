package syncclient

import (
	"context"
	"errors"
	"net/http"
	"net/url"

	"novelreader/internal/storage"
)

// GetAdminState 加载运行时配置和全部用户密钥元数据；服务端仍会再次校验管理员身份。
func (s *Service) GetAdminState(ctx context.Context) (AdminState, error) {
	profile, err := s.adminProfile(ctx)
	if err != nil {
		return AdminState{}, err
	}
	var state AdminState
	if err := s.doJSON(ctx, http.MethodGet, profile.ServerURL+"/v1/admin/config", profile.UserKey, nil, &state.Config); err != nil {
		return AdminState{}, err
	}
	if err := s.doJSON(ctx, http.MethodGet, profile.ServerURL+"/v1/admin/users", profile.UserKey, nil, &state.Users); err != nil {
		return AdminState{}, err
	}
	return state, nil
}

// UpdateServerConfig 修改无需重启即可安全生效的服务端配置。
func (s *Service) UpdateServerConfig(ctx context.Context, config PublicServerConfig) (AdminState, error) {
	profile, err := s.adminProfile(ctx)
	if err != nil {
		return AdminState{}, err
	}
	var updated PublicServerConfig
	if err := s.doJSON(ctx, http.MethodPut, profile.ServerURL+"/v1/admin/config", profile.UserKey, config, &updated); err != nil {
		return AdminState{}, err
	}
	// 缓存动态约束，保证后台调度与界面立即遵守管理员刚保存的值。
	if err := s.db().WithContext(ctx).Model(&storage.SyncProfile{}).Where("id = ?", 1).Updates(map[string]any{
		"registration_enabled": updated.RegistrationEnabled, "max_upload_mb": updated.MaxUploadMB,
		"min_sync_interval_minutes": updated.MinSyncIntervalMinutes, "max_sync_interval_minutes": updated.MaxSyncIntervalMinutes,
		"interval_minutes": clampInterval(profile.IntervalMinutes, updated),
	}).Error; err != nil {
		return AdminState{}, err
	}
	return s.GetAdminState(ctx)
}

// CreateUser 由管理员创建账户并签发首枚密钥；明文只在本次返回中可见。
func (s *Service) CreateUser(ctx context.Context, displayName string, isAdmin bool, keyLabel string) (IssuedKey, error) {
	profile, err := s.adminProfile(ctx)
	if err != nil {
		return IssuedKey{}, err
	}
	input := map[string]any{"displayName": displayName, "isAdmin": isAdmin, "keyLabel": keyLabel}
	var issued IssuedKey
	err = s.doJSON(ctx, http.MethodPost, profile.ServerURL+"/v1/admin/users", profile.UserKey, input, &issued)
	return issued, err
}

// UpdateUser 更新用户显示名、管理员身份和禁用状态；最后一个管理员由服务端保护。
func (s *Service) UpdateUser(ctx context.Context, userID string, displayName string, isAdmin bool, disabled bool) error {
	profile, err := s.adminProfile(ctx)
	if err != nil {
		return err
	}
	input := map[string]any{"displayName": displayName, "isAdmin": isAdmin, "disabled": disabled}
	endpoint := profile.ServerURL + "/v1/admin/users/" + url.PathEscape(userID)
	return s.doJSON(ctx, http.MethodPatch, endpoint, profile.UserKey, input, nil)
}

// CreateKey 为同一用户增加设备密钥，所有密钥继续共享相同书架、配置和 revision。
func (s *Service) CreateKey(ctx context.Context, userID string, label string) (IssuedKey, error) {
	profile, err := s.adminProfile(ctx)
	if err != nil {
		return IssuedKey{}, err
	}
	endpoint := profile.ServerURL + "/v1/admin/users/" + url.PathEscape(userID) + "/keys"
	var issued IssuedKey
	err = s.doJSON(ctx, http.MethodPost, endpoint, profile.UserKey, map[string]string{"label": label}, &issued)
	return issued, err
}

// RevokeKey 禁用指定密钥；当前正在鉴权的管理员密钥不能自我撤销。
func (s *Service) RevokeKey(ctx context.Context, userID string, keyID string) error {
	profile, err := s.adminProfile(ctx)
	if err != nil {
		return err
	}
	endpoint := profile.ServerURL + "/v1/admin/users/" + url.PathEscape(userID) + "/keys/" + url.PathEscape(keyID)
	return s.doJSON(ctx, http.MethodDelete, endpoint, profile.UserKey, nil, nil)
}

func (s *Service) adminProfile(ctx context.Context) (storageProfile, error) {
	profile, err := s.loadProfile(ctx)
	if err != nil {
		return storageProfile{}, err
	}
	if profile.UserKey == "" || !profile.IsAdmin {
		return storageProfile{}, errors.New("administrator connection is required")
	}
	return storageProfile{ServerURL: profile.ServerURL, UserKey: profile.UserKey, IntervalMinutes: profile.IntervalMinutes}, nil
}

// storageProfile 是管理员请求所需凭据的最小内部视图，防止辅助方法误用完整持久化模型。
type storageProfile struct {
	ServerURL       string
	UserKey         string
	IntervalMinutes int
}
