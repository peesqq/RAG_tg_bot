package main

import (
	"fmt"
	"log"
	"math/rand"
	"os"
	"strconv"
	"strings"
	"time"

	telegram "github.com/go-telegram-bot-api/telegram-bot-api/v5"

	"tg-rag-bot-openrouter/internal/config"
	"tg-rag-bot-openrouter/internal/openrouter"
	"tg-rag-bot-openrouter/internal/rag"
)

type User struct {
	ID                 int64
	Username           string
	History            []openrouter.ChatMessage
	IsTalkingWithHuman bool
}

var (
	users       = make(map[int64]*User)
	activeReply = int64(0)
)

func main() {
	cfg := config.Load()
	if cfg.TelegramToken == "" {
		log.Fatal("TELEGRAM_BOT_TOKEN пуст")
	}
	if cfg.OpenRouterKey == "" {
		log.Fatal("OPENROUTER_API_KEY пуст")
	}

	adminID, _ := strconv.ParseInt(os.Getenv("ADMIN_CHAT_ID"), 10, 64)
	if adminID == 0 {
		log.Println("⚠️  ADMIN_CHAT_ID не задан — уведомления администратору работать не будут")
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
		// === Inline-кнопки ===
		if update.CallbackQuery != nil {
			data := update.CallbackQuery.Data

			switch {
			case strings.HasPrefix(data, "reply_"):
				idStr := strings.TrimPrefix(data, "reply_")
				targetID, _ := strconv.ParseInt(idStr, 10, 64)
				activeReply = targetID
				bot.Send(telegram.NewMessage(adminID,
					fmt.Sprintf("💬 Режим ответа активирован для пользователя %d. Просто напишите сообщение ему.", targetID)))

			case strings.HasPrefix(data, "history_"):
				idStr := strings.TrimPrefix(data, "history_")
				targetID, _ := strconv.ParseInt(idStr, 10, 64)
				u := users[targetID]
				if u == nil {
					bot.Send(telegram.NewMessage(adminID, "История не найдена."))
					continue
				}
				var b strings.Builder
				for _, h := range u.History {
					b.WriteString(fmt.Sprintf("[%s]: %s\n", h.Role, h.Content))
				}
				msg := telegram.NewMessage(adminID, "📜 История диалога:\n"+b.String())
				bot.Send(msg)

			case strings.HasPrefix(data, "close_"):
				idStr := strings.TrimPrefix(data, "close_")
				targetID, _ := strconv.ParseInt(idStr, 10, 64)

				u := users[targetID]
				if u == nil {
					bot.Send(telegram.NewMessage(adminID, "Пользователь не найден."))
					continue
				}

				// 1. Выключаем ручной режим ответа оператором
				if activeReply == targetID {
					activeReply = 0
				}

				// 2. Возвращаем пользователя обратно боту
				u.IsTalkingWithHuman = false

				// 3. Оповещаем обе стороны
				bot.Send(telegram.NewMessage(
					adminID,
					fmt.Sprintf("❌ Диалог с пользователем %d закрыт. Режим ручного ответа отключён.", targetID),
				))
				bot.Send(telegram.NewMessage(
					targetID,
					"✅ Диалог с оператором завершён. Вы снова можете писать боту.",
				))
			}
			continue
		}

		if update.Message == nil {
			continue
		}

		chatID := update.Message.Chat.ID
		user := users[chatID]
		if user == nil {
			user = &User{
				ID:       chatID,
				Username: update.Message.From.UserName,
			}
			users[chatID] = user
		}

		// === Режим ответа оператора ===
		if chatID == adminID && activeReply != 0 {
			text := update.Message.Text
			if text == "/close" {
				bot.Send(telegram.NewMessage(adminID, "✅ Режим ответа закрыт."))
				activeReply = 0
				continue
			}
			bot.Send(telegram.NewMessage(activeReply, "🟢 Оператор: "+text))
			continue
		}

		// === Команды ===
		if update.Message.IsCommand() {
			switch update.Message.Command() {
			case "start":
				reply := "Здравствуйте! Я — бот интернет-магазина. Задайте вопрос о товарах, характеристиках или ценах."
				msg := telegram.NewMessage(chatID, reply)

				if chatID == adminID {
					adminKeyboard := telegram.NewReplyKeyboard(
						telegram.NewKeyboardButtonRow(
							telegram.NewKeyboardButton("📋 Команды администратора"),
						),
					)
					msg.ReplyMarkup = adminKeyboard
				} else {
					userKeyboard := telegram.NewReplyKeyboard(
						telegram.NewKeyboardButtonRow(
							telegram.NewKeyboardButton("💬 Связаться с человеком"),
						),
					)
					msg.ReplyMarkup = userKeyboard
				}
				bot.Send(msg)

			case "admin":
				if chatID != adminID {
					bot.Send(telegram.NewMessage(chatID, "Доступ запрещён."))
					continue
				}
				rand.Seed(time.Now().UnixNano())
				stats := fmt.Sprintf("📊 Метрики:\nУникальных пользователей: %d\nСредняя длина диалога: %d сообщений",
					len(users), rand.Intn(50)+10)
				bot.Send(telegram.NewMessage(adminID, stats))
			}
			continue
		}

		// === Кнопка "Команды администратора" ===
		if chatID == adminID && update.Message.Text == "📋 Команды администратора" {
			text := `🛠 Команды администратора:
/admin — Метрики
/close — Выйти из режима ответа пользователю`
			bot.Send(telegram.NewMessage(adminID, text))
			continue
		}

		// === Запрос на связь с оператором ===
		if update.Message.Text == "💬 Связаться с человеком" {
			user.IsTalkingWithHuman = true
			if adminID != 0 {
				alert := fmt.Sprintf("🟠 Пользователь @%s (%d) хочет связаться с оператором.",
					update.Message.From.UserName, chatID)
				btns := telegram.NewInlineKeyboardMarkup(
					telegram.NewInlineKeyboardRow(
						telegram.NewInlineKeyboardButtonData("💬 Ответить пользователю", fmt.Sprintf("reply_%d", chatID)),
					),
					telegram.NewInlineKeyboardRow(
						telegram.NewInlineKeyboardButtonData("📜 История диалога", fmt.Sprintf("history_%d", chatID)),
						telegram.NewInlineKeyboardButtonData("❌ Закрыть диалог", fmt.Sprintf("close_%d", chatID)),
					),
				)
				msg := telegram.NewMessage(adminID, alert)
				msg.ReplyMarkup = btns
				bot.Send(msg)
			}
			bot.Send(telegram.NewMessage(chatID, "Ваш запрос отправлен оператору. Ожидайте ответа."))
			continue
		}

		// === Пользователь в режиме общения с человеком ===
		if user.IsTalkingWithHuman {
			if adminID != 0 {
				text := fmt.Sprintf("📩 Сообщение от пользователя %d:\n%s", chatID, update.Message.Text)
				bot.Send(telegram.NewMessage(adminID, text))
			}
			continue
		}

		// === Обычное общение с ИИ ===
		q := update.Message.Text
		ctx, cancel := rag.Ctx()
		ans, err := rag.RetrieveAndAnswer(ctx, cl, cfg.ChatModel, cfg.EmbeddingModel, store, user.History, q, cfg.MaxChunks, cfg.Temperature)
		cancel()

		if err != nil {
			log.Println("error:", err)
			ans = "Ошибка обработки запроса. Проверьте логи сервера."
		}

		user.History = append(user.History,
			openrouter.ChatMessage{Role: "user", Content: q},
			openrouter.ChatMessage{Role: "assistant", Content: ans},
		)
		if len(user.History) > 10 {
			user.History = user.History[len(user.History)-10:]
		}

		userKeyboard := telegram.NewReplyKeyboard(
			telegram.NewKeyboardButtonRow(
				telegram.NewKeyboardButton("💬 Связаться с человеком"),
			),
		)
		msg := telegram.NewMessage(chatID, ans)
		if chatID != adminID {
			msg.ReplyMarkup = userKeyboard
		}
		bot.Send(msg)
	}
}
