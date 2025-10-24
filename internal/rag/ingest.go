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

	"github.com/chromedp/chromedp"
	"tg-rag-bot-openrouter/internal/openrouter"
)

// --- Основная функция инжеста ---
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
		if size > 1500 { // ограничим по размеру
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

func Hash(s string) string {
	h := sha1.Sum([]byte(s))
	return hex.EncodeToString(h[:8]) // короткий ID
}

// --- Инжест текста из io.Reader (файла) ---
func IngestReader(ctx context.Context, cl *openrouter.Client, model string, r io.Reader, source string, store *Store) error {
	scanner := bufio.NewScanner(r)
	var sb strings.Builder
	for scanner.Scan() {
		sb.WriteString(scanner.Text())
		sb.WriteByte('\n')
	}
	if err := scanner.Err(); err != nil {
		return err
	}

	text := sb.String()
	chunks := splitTextToChunks(text)
	fmt.Printf("разделено на %d чанков\n", len(chunks))

	vectors, err := cl.Embeddings(ctx, model, chunks)
	if err != nil {
		return err
	}
	for i, vec := range vectors {
		store.Add(Chunk{
			ID:     fmt.Sprintf("%s-%d", Hash(chunks[i]), i),
			Source: source,
			Text:   chunks[i],
			Vector: vec,
		})
	}
	return store.Save()
}

// --- Инжест страницы по URL ---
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

// --- Рендеринг страницы с автоскроллом ---
func renderFullPage(ctx context.Context, pageURL string) (string, error) {
	var html string

	allocatorCtx, _ := chromedp.NewExecAllocator(ctx,
		chromedp.ExecPath("/Applications/Google Chrome.app/Contents/MacOS/Google Chrome"),
		chromedp.Headless,
		chromedp.DisableGPU,
	)
	cctx, cancel := chromedp.NewContext(allocatorCtx)
	defer cancel()

	timeoutCtx, cancelTimeout := context.WithTimeout(cctx, 140*time.Second)
	defer cancelTimeout()

	err := chromedp.Run(timeoutCtx,
		chromedp.Navigate(pageURL),
		chromedp.WaitVisible("body", chromedp.ByQuery),
		chromedp.Sleep(5*time.Second),

		// Скроллим вниз для загрузки всех карточек
		chromedp.ActionFunc(func(ctx context.Context) error {
			for i := 0; i < 25; i++ {
				chromedp.Evaluate(`window.scrollBy(0, window.innerHeight);`, nil).Do(ctx)
				time.Sleep(1 * time.Second)
			}
			return nil
		}),

		chromedp.Sleep(3*time.Second),
		chromedp.OuterHTML("html", &html),
	)
	if err != nil {
		return "", err
	}

	return html, nil
}

// --- Утилиты ---

func ChunkText(s string, limit int) []string {
	s = strings.TrimSpace(s)
	if s == "" {
		return nil
	}
	r := []rune(s)
	out := make([]string, 0, (len(r)/limit)+1)
	for i := 0; i < len(r); i += limit {
		j := i + limit
		if j > len(r) {
			j = len(r)
		}
		out = append(out, string(r[i:j]))
	}
	return out
}

func compactSpaces(s string) string {
	s = strings.ReplaceAll(s, "\n", " ")
	s = strings.ReplaceAll(s, "\t", " ")
	for strings.Contains(s, "  ") {
		s = strings.ReplaceAll(s, "  ", " ")
	}
	return strings.TrimSpace(s)
}

func sha(s string) string {
	h := sha1.Sum([]byte(s))
	return fmt.Sprintf("%x", h[:])
}

// Для чтения локального файла

// Таймаут для контекста
func Ctx() (context.Context, context.CancelFunc) {
	return context.WithTimeout(context.Background(), 120*time.Second)
}
