package rag

import (
	"context"
	"fmt"
	"strings"

	"tg-rag-bot-openrouter/internal/openrouter"
)

func RetrieveAndAnswer(ctx context.Context, cl *openrouter.Client, chatModel, embModel string, store *Store, question string, k int, temperature float32) (string, error) {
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
	top := store.TopK(emb[0], k)
	var ctxParts []string
	for _, s := range top {
		ctxParts = append(ctxParts, fmt.Sprintf("[source:%s]\n%s", s.Source, strings.TrimSpace(s.Text)))
	}
	contextBlock := strings.Join(ctxParts, "\n\n")
	prompt := fmt.Sprintf(`Ты отвечаешь на вопросы о компании. Используй контекст ниже. 
Если ответа нет в контексте, скажи кратко, что данных нет. Если данных который запрашивает пользователь нет, отвечай как обычное ии, отвечай пользователю как работник этой сферы.

Контекст:
%s

Вопрос: %s

Дай краткий точный ответ на русском.`,
		contextBlock, question)

	msg := []openrouter.ChatMessage{
		{Role: "system", Content: "Ты лаконичный корпоративный ассистент. Отвечай точно и по делу."},
		{Role: "user", Content: prompt},
	}
	return cl.Chat(ctx, chatModel, msg, temperature)
}
