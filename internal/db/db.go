package db

import (
	"log"
	"time"

	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
)

var DB *gorm.DB

// Message — одно сообщение из истории
type Message struct {
	ID        uint   `gorm:"primaryKey"`
	UserID    int64  `gorm:"index"`
	Role      string // "user" или "assistant"
	Content   string
	CreatedAt time.Time
}

// Init открывает базу и создаёт таблицу
func Init() {
	var err error
	DB, err = gorm.Open(sqlite.Open("./data/bot.db"), &gorm.Config{})
	if err != nil {
		log.Fatal("❌ Не удалось открыть базу данных:", err)
	}
	if err := DB.AutoMigrate(&Message{}); err != nil {
		log.Fatal("❌ Ошибка миграции:", err)
	}
	log.Println("✅ База данных инициализирована")
}

// SaveMessage сохраняет сообщение
func SaveMessage(userID int64, role, content string) {
	if err := DB.Create(&Message{
		UserID:  userID,
		Role:    role,
		Content: content,
	}).Error; err != nil {
		log.Println("DB Save error:", err)
	}
}

// GetHistory возвращает последние N сообщений
func GetHistory(userID int64, limit int) []Message {
	var msgs []Message
	DB.Where("user_id = ?", userID).
		Order("id desc").
		Limit(limit).
		Find(&msgs)

	for i, j := 0, len(msgs)-1; i < j; i, j = i+1, j-1 {
		msgs[i], msgs[j] = msgs[j], msgs[i]
	}
	return msgs
}

// Метрики
func CountUniqueUsers() int64 {
	var count int64
	DB.Model(&Message{}).Distinct("user_id").Count(&count)
	return count
}

func CountMessages() int64 {
	var count int64
	DB.Model(&Message{}).Count(&count)
	return count
}

func AvgDialogLength() float64 {
	var results []struct {
		UserID int64
		Count  int64
	}
	DB.Model(&Message{}).
		Select("user_id, COUNT(*) as count").
		Group("user_id").
		Scan(&results)

	var sum, n int64
	for _, r := range results {
		sum += r.Count
		n++
	}
	if n == 0 {
		return 0
	}
	return float64(sum) / float64(n)
}
