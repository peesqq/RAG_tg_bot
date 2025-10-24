package rag

import (
	"context"
	"fmt"
	"log"
	"strings"

	"tg-rag-bot-openrouter/internal/openrouter"
)

// ===== Новый код для истории =====
func formatHistory(hist []openrouter.ChatMessage) string {
	if len(hist) == 0 {
		return "История отсутствует."
	}
	var sb strings.Builder
	for _, h := range hist {
		role := "Пользователь"
		if h.Role == "assistant" {
			role = "Бот"
		}
		sb.WriteString(fmt.Sprintf("%s: %s\n", role, h.Content))
	}
	return sb.String()
}

// =================================

func RetrieveAndAnswer(
	ctx context.Context,
	cl *openrouter.Client,
	chatModel, embModel string,
	store *Store,
	history []openrouter.ChatMessage, // 👈 новая переменная
	question string,
	k int,
	temperature float32,
) (string, error) {
	if err := store.Load(); err != nil {
		return "", err
	}
	if len(store.Data) == 0 {
		return "База знаний пуста. Сначала выполните инжест данных.", nil
	}

	emb, err := cl.Embeddings(ctx, embModel, []string{question})
	if err != nil {
		return "", err
	}
	top := store.TopK(emb[0], k, question)

	var ctxParts []string
	for _, s := range top {
		ctxParts = append(ctxParts, fmt.Sprintf("[source:%s]\n%s", s.Source, strings.TrimSpace(s.Text)))
	}
	contextBlock := strings.Join(ctxParts, "\n\n")

	// 👇 заменили промпт
	prompt := fmt.Sprintf(`Ты консультант интернет-магазина техники. 
Используй историю диалога и приведённый каталог, чтобы понимать запрос клиента. 
Если из истории видно, что речь идёт о конкретном товаре — не уточняй это заново.
Если нужного товара нет в каталоге и истории, ответь, что его нет в наличии.

История:
%s

Каталог:
%s

Вопрос: %s

Ответь коротко и вежливо, и что бы сообщение выглядело красиво и лаконично.`,
		formatHistory(history), contextBlock, question)

	msg := []openrouter.ChatMessage{
		{Role: "system", Content: "Ты лаконичный корпоративный ассистент. Отвечай точно и по делу и так же что бы сообщения выглядели красиво."},
		{Role: "user", Content: prompt},
	}

	log.Printf("context length=%d\n", len(contextBlock))
	return cl.Chat(ctx, chatModel, msg, temperature)
}
