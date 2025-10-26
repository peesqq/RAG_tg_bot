package rag

import (
	"bufio"
	"context"
	"crypto/sha1"
	"encoding/hex"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"tg-rag-bot-openrouter/internal/openrouter"
)

// ====== CONFIG ======
const (
	maxChunkLen = 600             // безопасный предел для Ollama (в символах)
	batchSize   = 2               // маленькие батчи, чтобы не ронять Ollama
	retryDelay  = 2 * time.Second // пауза между ретраями эмбеддинга
)

// ========================================
// Умное деление текста на чанки по смыслу
// ========================================
func splitTextToChunks(text string) []string {
	text = strings.ReplaceAll(text, "\t", " ")
	text = strings.ReplaceAll(text, "  ", " ")
	text = strings.ReplaceAll(text, "\n\n", "\n")

	runes := []rune(text)
	var chunks []string
	for len(runes) > 0 {
		if len(runes) <= maxChunkLen {
			chunks = append(chunks, string(runes))
			break
		}
		cut := maxChunkLen
		// стараемся резать на границе фраз
		for cut < len(runes) && runes[cut] != '.' && runes[cut] != ',' && runes[cut] != '\n' && runes[cut] != ' ' {
			cut++
		}
		chunks = append(chunks, strings.TrimSpace(string(runes[:cut])))
		runes = runes[cut:]
	}
	return chunks
}

// быстрый хэш для ID чанка
func hashText(s string) string {
	h := sha1.Sum([]byte(s))
	return hex.EncodeToString(h[:8])
}

// ========================================
// Основная функция инжеста
// ========================================
func IngestReader(ctx context.Context, cl *openrouter.Client, model string, r io.Reader, source string, store *Store) error {
	// прогрев Ollama (чтобы не словить EOF на первом батче)
	cl.WarmupOllama(ctx, model)
	time.Sleep(2 * time.Second)

	sc := bufio.NewScanner(r)
	var sb strings.Builder
	for sc.Scan() {
		sb.WriteString(sc.Text())
		sb.WriteByte('\n')
	}
	if err := sc.Err(); err != nil {
		return err
	}

	text := sb.String()
	chunks := splitTextToChunks(text)
	fmt.Printf("🔹 Разделено на %d чанков\n", len(chunks))

	for i := 0; i < len(chunks); i += batchSize {
		end := i + batchSize
		if end > len(chunks) {
			end = len(chunks)
		}
		batch := chunks[i:end]

		// прогрев перед батчем (в реале можно убрать если стабильно)
		cl.WarmupOllama(ctx, model)
		time.Sleep(1 * time.Second)

		vecs, err := embedBatchWithRetry(ctx, cl, model, batch)
		if err != nil {
			return err
		}

		for j, vec := range vecs {
			store.Add(Chunk{
				ID:     fmt.Sprintf("%s-%d", hashText(batch[j]), i+j),
				Source: source,
				Text:   batch[j],
				Vector: vec,
			})
		}

		// микропаузa между батчами чтобы не перегреть ollama
		time.Sleep(400 * time.Millisecond)
	}

	return store.Save()
}

// ========================================
// Ретраи и батч-обработка эмбеддингов
// ========================================
func embedBatchWithRetry(ctx context.Context, cl *openrouter.Client, model string, batch []string) ([][]float32, error) {
	for attempt := 1; attempt <= 3; attempt++ {
		fmt.Printf("→ embedding batch (size=%d) attempt=%d\n", len(batch), attempt)

		vecs, err := cl.Embeddings(ctx, model, batch)
		if err == nil {
			fmt.Printf("✔ embedding ok attempt=%d\n", attempt)
			return vecs, nil
		}

		fmt.Printf("⚠️ Ошибка эмбеддинга (попытка %d): %v\n", attempt, err)
		time.Sleep(retryDelay)
	}
	return nil, fmt.Errorf("embedding failed after 3 retries")
}

// ========================================
// Одностраничный ingest URL
// ========================================
func IngestURL(ctx context.Context, cl *openrouter.Client, model, url string, store *Store, depth int) error {
	fmt.Println("start single-page ingest:", url)
	resp, err := http.Get(url)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 400 {
		return fmt.Errorf("bad status: %d", resp.StatusCode)
	}
	return IngestReader(ctx, cl, model, resp.Body, url, store)
}

// ========================================
// Таймаут контекста
// ========================================
func Ctx() (context.Context, context.CancelFunc) {
	return context.WithTimeout(context.Background(), 180*time.Second)
}
