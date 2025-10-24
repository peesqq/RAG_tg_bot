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

// разбиение текста на адекватные чанки (~1.5к символов)
func splitTextToChunks(text string) []string {
	lines := strings.Split(text, "\n")
	var chunks []string
	var buf []string
	size := 0
	for _, line := range lines {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		buf = append(buf, line)
		size += len(line)
		if size > 1500 {
			chunks = append(chunks, strings.Join(buf, "\n"))
			buf = nil
			size = 0
		}
	}
	if len(buf) > 0 {
		chunks = append(chunks, strings.Join(buf, "\n"))
	}
	return chunks
}

// быстрый хэш для ID чанка
func hashText(s string) string {
	h := sha1.Sum([]byte(s))
	return hex.EncodeToString(h[:8])
}

// инжест локального файла
func IngestReader(ctx context.Context, cl *openrouter.Client, model string, r io.Reader, source string, store *Store) error {
	// прогрев модели (важно для Ollama, чтобы не словить EOF на первом вызове)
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
	fmt.Printf("разделено на %d чанков\n", len(chunks))

	for i, ch := range chunks {
		vec, err := embedWithRetry(ctx, cl, model, ch)
		if err != nil {
			return err
		}
		store.Add(Chunk{
			ID:     fmt.Sprintf("%s-%d", hashText(ch), i),
			Source: source,
			Text:   ch,
			Vector: vec,
		})
		// микро-пауза чтобы не уронить Ollama
		time.Sleep(300 * time.Millisecond)
	}

	return store.Save()
}

// обёртка поверх cl.Embeddings с ретраем
func embedWithRetry(ctx context.Context, cl *openrouter.Client, model string, ch string) ([]float32, error) {
	// первая попытка
	vecs, err := cl.Embeddings(ctx, model, []string{ch})
	if err == nil && len(vecs) == 1 {
		return vecs[0], nil
	}

	// подождать и попробовать ещё раз
	time.Sleep(1500 * time.Millisecond)
	vecs, err = cl.Embeddings(ctx, model, []string{ch})
	if err != nil {
		return nil, err
	}
	if len(vecs) != 1 {
		return nil, fmt.Errorf("unexpected embeddings len: %d", len(vecs))
	}
	return vecs[0], nil
}

// одностраничный инжест URL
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

// таймаут контекста
func Ctx() (context.Context, context.CancelFunc) {
	return context.WithTimeout(context.Background(), 120*time.Second)
}
