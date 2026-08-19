package syncserver

import (
	"fmt"

	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

func openDatabase(config Config) (*gorm.DB, error) {
	database, err := gorm.Open(postgres.Open(config.DatabaseURL), &gorm.Config{
		Logger:                 logger.Default.LogMode(logger.Warn),
		SkipDefaultTransaction: true,
		TranslateError:         true,
	})
	if err != nil {
		return nil, fmt.Errorf("open PostgreSQL sync database: %w", err)
	}
	if err := database.AutoMigrate(
		&userModel{},
		&accessKeyModel{},
		&serverConfigModel{},
		&libraryItemModel{},
		&bookChapterModel{},
		&progressModel{},
		&bookmarkModel{},
		&settingModel{},
	); err != nil {
		return nil, fmt.Errorf("migrate sync database: %w", err)
	}
	// 环境变量只负责首次种子；之后管理员在客户端修改的数据库值必须跨重启保留。
	if err := database.FirstOrCreate(&serverConfigModel{ID: 1}, serverConfigModel{
		ID: 1, RegistrationEnabled: config.InitialAllowRegistration, MaxUploadMB: config.InitialMaxUploadMB,
		MinSyncIntervalMinutes: 5, MaxSyncIntervalMinutes: 24 * 60,
	}).Error; err != nil {
		return nil, fmt.Errorf("seed sync server config: %w", err)
	}
	if sqlDatabase, err := database.DB(); err == nil {
		// 连接池上限避免私有小型部署因突发客户端重连耗尽 PostgreSQL 连接。
		sqlDatabase.SetMaxOpenConns(20)
		sqlDatabase.SetMaxIdleConns(5)
	}
	return database, nil
}

func loadServerConfig(database *gorm.DB) (serverConfigModel, error) {
	var config serverConfigModel
	if err := database.First(&config, "id = ?", 1).Error; err != nil {
		return serverConfigModel{}, err
	}
	return config, nil
}

func nextRevision(transaction *gorm.DB, userID string) (int64, error) {
	result := transaction.Model(&userModel{}).
		Where("id = ?", userID).
		UpdateColumn("sync_revision", gorm.Expr("sync_revision + 1"))
	if result.Error != nil {
		return 0, result.Error
	}
	if result.RowsAffected != 1 {
		return 0, fmt.Errorf("account not found")
	}
	var user userModel
	if err := transaction.Select("sync_revision").First(&user, "id = ?", userID).Error; err != nil {
		return 0, err
	}
	return user.SyncRevision, nil
}
