// 打开、关闭、迁移数据库
package db

import (
	"fmt"

	"github.com/jttt-17/feedsystem/backend/internal/account"
	"github.com/jttt-17/feedsystem/backend/internal/config"
	"github.com/jttt-17/feedsystem/backend/internal/message"
	"github.com/jttt-17/feedsystem/backend/internal/social"
	"github.com/jttt-17/feedsystem/backend/internal/video"
	"github.com/jttt-17/feedsystem/backend/internal/worker"
	"gorm.io/driver/mysql"
	"gorm.io/gorm"
)

func NewDB(dbcfg config.DatabaseConfig) (*gorm.DB, error) {
	dsn := fmt.Sprintf("%s:%s@tcp(%s:%d)/%s?charset=utf8mb4&parseTime=True&loc=Local",
		dbcfg.User, dbcfg.Password, dbcfg.Host, dbcfg.Port, dbcfg.DBName)

	db, err := gorm.Open(mysql.Open(dsn), &gorm.Config{})
	if err != nil {
		return nil, err
	}

	return db, nil
}

func AutoMigrate(db *gorm.DB) error {
	return db.AutoMigrate(
		&account.Account{}, &video.Video{}, &video.Like{}, &video.Comment{},
		&social.Social{}, &video.OutboxMsg{}, &video.Tag{}, &video.VideoTag{},
		&message.Message{}, &worker.Notification{},
	)
}

func CloseDB(db *gorm.DB) error {
	sqlDB, err := db.DB()
	if err != nil {
		return err
	}
	return sqlDB.Close()
}
