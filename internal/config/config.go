package config

import (
	"log"
	"os"
	"strconv"

	"github.com/joho/godotenv"
)

type Config struct {
	TelegramToken  string
	OpenRouterKey  string
	ChatModel      string
	EmbeddingModel string
	HTTPReferer    string
	XTitle         string
	MaxChunks      int
	Temperature    float32
}

func Load() Config {
	_ = godotenv.Load()
	maxChunks := 5
	if v := os.Getenv("MAX_CONTEXT_CHUNKS"); v != "" {
		if n, err := strconv.Atoi(v); err == nil {
			maxChunks = n
		}
	}
	temp := float32(0.2)
	if v := os.Getenv("TEMPERATURE"); v != "" {
		if f, err := strconv.ParseFloat(v, 32); err == nil {
			temp = float32(f)
		}
	}
	cfg := Config{
		TelegramToken:  os.Getenv("TELEGRAM_BOT_TOKEN"),
		OpenRouterKey:  os.Getenv("OPENROUTER_API_KEY"),
		ChatModel:      getenvDefault("OPENROUTER_MODEL", "tngtech/deepseek-r1t2-chimera:free"),
		EmbeddingModel: os.Getenv("EMBEDDING_MODEL"),
		HTTPReferer:    os.Getenv("HTTP_REFERER"),
		XTitle:         getenvDefault("X_TITLE", "Telegram RAG Bot"),
		MaxChunks:      maxChunks,
		Temperature:    temp,
	}
	if cfg.TelegramToken == "" {
		log.Println("warn: TELEGRAM_BOT_TOKEN is empty")
	}
	if cfg.OpenRouterKey == "" {
		log.Println("warn: OPENROUTER_API_KEY is empty")
	}
	if cfg.EmbeddingModel == "" {
		log.Println("warn: EMBEDING_MODEL is empty")
	}
	return cfg
}

func getenvDefault(k, def string) string {
	if v := os.Getenv(k); v != "" {
		return v
	}
	return def
}
