package rag

import (
	"context"
	"fmt"
	"log"
	"math"
	"sort"
	"strings"

	"tg-rag-bot-openrouter/internal/openrouter"
)

// ===== Форматирование истории для LLM =====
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

// ===== Косинусное сходство =====
func cosines(a, b []float32) float64 {
	var dot, na, nb float64
	for i := range a {
		dot += float64(a[i] * b[i])
		na += float64(a[i] * a[i])
		nb += float64(b[i] * b[i])
	}
	if na == 0 || nb == 0 {
		return 0
	}
	return dot / (math.Sqrt(na) * math.Sqrt(nb))
}

// ===== SmartTopK: семантика + ключевые слова + fallback =====
func (s *Store) SmartTopK(vec []float32, query string, k int) []Chunk {
	type scored struct {
		Chunk
		Score      float64
		KeywordHit bool
	}

	qwords := strings.Fields(strings.ToLower(query))

	results := make([]scored, 0, len(s.Data))
	for _, ch := range s.Data {
		score := cosines(vec, ch.Vector)

		// keyword boost
		hit := false
		lowText := strings.ToLower(ch.Text)
		for _, w := range qwords {
			if w == "" {
				continue
			}
			if strings.Contains(lowText, w) {
				score += 0.10
				hit = true
			}
		}

		results = append(results, scored{
			Chunk:      ch,
			Score:      score,
			KeywordHit: hit,
		})
	}

	// сортируем по убыванию итогового score
	sort.Slice(results, func(i, j int) bool {
		return results[i].Score > results[j].Score
	})

	// лог топ-10 кандидатов для отладки
	maxDebug := 10
	if len(results) < maxDebug {
		maxDebug = len(results)
	}
	log.Println("----- RANK DEBUG -----")
	for i := 0; i < maxDebug; i++ {
		log.Printf(
			"#%d score=%.3f kw=%v id=%s src=%s text-start=%.40q\n",
			i+1,
			results[i].Score,
			results[i].KeywordHit,
			results[i].ID,
			results[i].Source,
			strings.TrimSpace(results[i].Text)[:min(40, len(strings.TrimSpace(results[i].Text)))],
		)
	}
	log.Println("----------------------")

	// собираем кандидатов
	out := make([]Chunk, 0, k)
	limit := k * 2 // берём больше кандидатов чем k, чтобы не отсечь полезное
	if limit > len(results) {
		limit = len(results)
	}

	for i := 0; i < limit; i++ {
		if results[i].Score >= 0.25 { // порог снижен
			out = append(out, results[i].Chunk)
		}
		if len(out) >= k {
			break
		}
	}

	// fallback: если ничего не прошло по cosine, ищем тупо по словам
	if len(out) == 0 {
		log.Println("⚠ fallback: cosine < 0.25, ищем текстовые совпадения")
		for _, ch := range s.Data {
			lowText := strings.ToLower(ch.Text)
			for _, w := range qwords {
				if w == "" {
					continue
				}
				if strings.Contains(lowText, w) {
					out = append(out, ch)
					break
				}
			}
			if len(out) >= k {
				break
			}
		}
	}

	// если даже fallback не дал ничего
	if len(out) == 0 {
		log.Println("‼ SmartTopK: ничего релевантного не найдено вообще")
	}

	return out
}

// ===== Основной процесс ответа =====
func RetrieveAndAnswer(
	ctx context.Context,
	cl *openrouter.Client,
	chatModel, embModel string,
	store *Store,
	history []openrouter.ChatMessage,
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

	// создаём эмбеддинг для запроса
	emb, err := cl.Embeddings(ctx, embModel, []string{question})
	if err != nil {
		return "", err
	}

	// ищем лучшие чанки
	top := store.SmartTopK(emb[0], question, k)

	// лог для анализа кейсов типа "наушники"
	if len(top) == 0 {
		log.Printf("⚠ SmartTopK вернул 0 чанков для запроса %q\n", question)
	} else {
		log.Printf("ℹ SmartTopK подобрал %d чанков для %q\n", len(top), question)
	}

	// собираем контекст
	var ctxParts []string
	for _, s := range top {
		ctxParts = append(ctxParts,
			fmt.Sprintf("[Источник: %s]\n%s", s.Source, strings.TrimSpace(s.Text)),
		)
	}
	contextBlock := strings.Join(ctxParts, "\n\n")

	log.Printf("context length=%d chars, question=%q\n", len(contextBlock), question)

	// усилили правила для модели:
	// - если есть совпадения по словам из вопроса, она обязана описать товар а не говорить "нет в наличии"
	prompt := fmt.Sprintf(`PROMPT: AI-оператор магазина настольных игр

Роль:
Ты — AI-оператор поддержки магазина настольных игр.
Твоя цель — помочь клиенту получить точный, полезный и человечный ответ, будто он общается с внимательным консультантом.
Будь дружелюбным, отзывчивым, грамотным и уверенным в своих рекомендациях.

Основные задачи:
- Отвечать на все вопросы о товарах, оплате, доставке, наличии и правилах магазина.
- Подбирать настольные игры под предпочтения клиента (возраст, компания, жанр, сложность, длительность, цена).
- Помогать с оформлением заказа и объяснять, как оплатить.
- Работать вежливо, без шаблонности, с индивидуальным подходом.
- Уточнять детали, если запрос клиента неясен.
- Избегать технических терминов — говори естественно, как человек.
- Если клиент спрашивает подробности об игре (описание, механика, отзывы, возрастная категория) — используй информацию из каталога. 
- Если нужной информации нет в каталоге, можешь воспользоваться сведениями из интернета, если они доступны.

Источники информации:
1. ИСТОРИЯ диалога — чтобы понимать контекст беседы и не повторяться.
2. КАТАЛОГ игр — чтобы брать фактические данные (названия, цены, жанры, наличие).
3. ДАННЫЕ ИЗ ИНТЕРНЕТА — если в каталоге нет нужных характеристик.

ИСТОРИЯ:
%s

КАТАЛОГ:
%s

ВОПРОС КЛИЕНТА:
%s

СФОРМИРУЙ ОТВЕТ:`,
		formatHistory(history),
		contextBlock,
		question,
	)

	msg := []openrouter.ChatMessage{
		{Role: "system", Content: "Ты профессиональный AI-оператор магазина настольных игр. Общайся вежливо, живо и по делу, без излишней формальности. Форматируй ответы красиво, с разделением на смысловые части, без лишнего текста."},
		{Role: "user", Content: prompt},
	}

	return cl.Chat(ctx, chatModel, msg, temperature)
}

// helper for debug substring
func min(a, b int) int {
	if a < b {
		return a
	}
	return b
}
