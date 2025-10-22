package main

import (
	"log"
	"os"

	telegram "github.com/go-telegram-bot-api/telegram-bot-api/v5"

	"tg-rag-bot-openrouter/internal/config"
	"tg-rag-bot-openrouter/internal/openrouter"
	"tg-rag-bot-openrouter/internal/rag"
)

func main() {
	cfg := config.Load()
	if cfg.TelegramToken == "" {
		log.Fatal("TELEGRAM_BOT_TOKEN пуст")
	}
	if cfg.OpenRouterKey == "" {
		log.Fatal("OPENROUTER_API_KEY пуст")
	}
	bot, err := telegram.NewBotAPI(cfg.TelegramToken)
	if err != nil {
		log.Fatal(err)
	}
	bot.Debug = false
	log.Printf("Authorized on account %s", bot.Self.UserName)

	u := telegram.NewUpdate(0)
	u.Timeout = 30
	updates := bot.GetUpdatesChan(u)

	store := rag.NewStore("./store/embeddings.json")
	cl := openrouter.New(cfg.OpenRouterKey, cfg.HTTPReferer, cfg.XTitle)

	for update := range updates {
		if update.Message == nil {
			continue
		}
		if update.Message.IsCommand() {
			switch update.Message.Command() {
			case "start":
				reply := "Задайте вопрос о компании." //todo написать что за бот такое что бы пользователю было понятно что это такое
				msg := telegram.NewMessage(update.Message.Chat.ID, reply)
				bot.Send(msg)
			default:
				msg := telegram.NewMessage(update.Message.Chat.ID, "Неизвестная команда.")
				bot.Send(msg)
			}
			continue
		}
		q := update.Message.Text
		ctx, cancel := rag.Ctx()
		ans, err := rag.RetrieveAndAnswer(ctx, cl, cfg.ChatModel, cfg.EmbeddingModel, store, q, cfg.MaxChunks, cfg.Temperature)
		cancel()
		if err != nil {
			log.Println("error:", err)
			ans = "Ошибка обработки запроса. Проверьте логи сервера."
		}
		msg := telegram.NewMessage(update.Message.Chat.ID, ans)
		msg.ParseMode = "Markdown"
		if _, err := bot.Send(msg); err != nil {
			log.Println("send error:", err)
		}
	}
	_ = os.Stderr.Sync()
}
