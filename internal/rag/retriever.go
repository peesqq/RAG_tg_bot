package rag

import (
	"context"
	"fmt"
	"log"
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
	top := store.TopK(emb[0], k, question)

	var ctxParts []string
	for _, s := range top {
		ctxParts = append(ctxParts, fmt.Sprintf("[source:%s]\n%s", s.Source, strings.TrimSpace(s.Text)))
	}
	contextBlock := strings.Join(ctxParts, "\n\n")
	prompt := fmt.Sprintf(`Ты консультант интернет-магазина.
Используй приведённый каталог, чтобы отвечать на вопросы о товарах. 
Если хотя бы одно слово из вопроса встречается в тексте каталога — считай, что товар есть и опиши его кратко: назначение, основные характеристики, цену и наличие. 
Не выдумывай и не фантазируй — опирайся только на текст каталога.
Если в каталоге вообще нет похожих слов, просто ответь, что нужного товара нет в наличии.

Каталог:
%s

Вопрос: %s

Ответь коротко и вежливо, как сотрудник службы поддержки интернет-магазина.`, contextBlock, question)

	msg := []openrouter.ChatMessage{
		{Role: "system", Content: "Ты лаконичный корпоративный ассистент. Отвечай точно и по делу, соблюдая приветсвенный этикет."},
		{Role: "user", Content: prompt},
	}

	log.Printf("context length=%d\n", len(contextBlock))

	return cl.Chat(ctx, chatModel, msg, temperature)
}
