package database

import (
	"log"
	"time"

	"gorm.io/gorm"
)

func StartRefreshTokenCleanup(db *gorm.DB) {
	go func() {
		ticker := time.NewTicker(15 * time.Minute)
		defer ticker.Stop()
		for range ticker.C {
			if err := db.Exec("DELETE FROM refresh_tokens WHERE expires_at <= NOW()").Error; err != nil {
				log.Printf("refresh token cleanup failed: %v", err)
			}
		}
	}()
}
