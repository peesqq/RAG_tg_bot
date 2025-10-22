package rag

import (
	"context"
	"crypto/sha1"
	"fmt"
	"io"
	"log"
	"net/http"
	"strings"
	"time"

	"github.com/PuerkitoBio/goquery"
	"tg-rag-bot-openrouter/internal/openrouter"
)

// naive chunking by runes
func ChunkText(s string, limit int) []string {
	s = strings.TrimSpace(s)
	if s == "" {
		return nil
	}
	runes := []rune(s)
	var out []string
	for i := 0; i < len(runes); i += limit {
		j := i + limit
		if j > len(runes) {
			j = len(runes)
		}
		out = append(out, string(runes[i:j]))
	}
	return out
}

func sha(s string) string {
	h := sha1.Sum([]byte(s))
	return fmt.Sprintf("%x", h[:])
}

func textFromURL(ctx context.Context, url string) (string, error) {
	req, _ := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 300 {
		return "", fmt.Errorf("http %d", resp.StatusCode)
	}

	doc, err := goquery.NewDocumentFromReader(resp.Body)
	if err != nil {
		return "", err
	}

	// убираем мусор
	doc.Find("script,noscript,style,iframe,svg").Each(func(_ int, s *goquery.Selection) { s.Remove() })

	text := strings.TrimSpace(doc.Find("body").Text())
	return text, nil
}

// IngestURL fetches one page, chunks, embeds and stores
//func IngestURL(ctx context.Context, cl *openrouter.Client, embModel, url string, store *Store) error {
//	text, err := textFromURL(ctx, url)
//	if err != nil {
//		return err
//	}
//	chunks := ChunkText(compactSpaces(text), 300)
//	if len(chunks) == 0 {
//		return fmt.Errorf("no text at %s", url)
//	}
//	embs, err := cl.Embeddings(ctx, embModel, chunks)
//	if err != nil {
//		return err
//	}
//	cs := make([]Chunk, 0, len(chunks))
//	for i, ch := range chunks {
//		cs = append(cs, Chunk{ID: sha(url) + fmt.Sprintf("-%d", i), Source: url, Text: ch, Vector: embs[i]})
//	}
//	store.Add(cs...)
//	return store.Save()
//}

func IngestURL(ctx context.Context, cl *openrouter.Client, embModel, startURL string, store *Store) error {
	visited := map[string]bool{}
	queue := []string{startURL}

	for len(queue) > 0 {
		url := queue[0]
		queue = queue[1:]
		if visited[url] {
			continue
		}
		visited[url] = true

		text, links, err := extractTextAndLinks(ctx, url)
		if err != nil {
			log.Println("skip:", url, err)
			continue
		}

		chunks := ChunkText(compactSpaces(text), 400)
		if len(chunks) == 0 {
			continue
		}

		embs, err := cl.Embeddings(ctx, embModel, chunks)
		if err != nil {
			log.Println("embedding failed for", url, err)
			continue
		}
		cs := make([]Chunk, 0, len(chunks))
		for i, ch := range chunks {
			cs = append(cs, Chunk{
				ID:     sha(url) + fmt.Sprintf("-%d", i),
				Source: url,
				Text:   ch,
				Vector: embs[i],
			})
		}
		store.Add(cs...)
		store.Save()

		// Добавляем внутренние ссылки
		for _, l := range links {
			if strings.HasPrefix(l, startURL) && !visited[l] {
				queue = append(queue, l)
			}
		}
	}
	return nil
}

// вспомогательная функция
func extractTextAndLinks(ctx context.Context, url string) (string, []string, error) {
	req, _ := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return "", nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 300 {
		return "", nil, fmt.Errorf("http %d", resp.StatusCode)
	}
	doc, err := goquery.NewDocumentFromReader(resp.Body)
	if err != nil {
		return "", nil, err
	}
	doc.Find("script,style,noscript,iframe").Remove()
	text := doc.Find("body").Text()
	var links []string
	doc.Find("a[href]").Each(func(_ int, s *goquery.Selection) {
		href, _ := s.Attr("href")
		if strings.HasPrefix(href, "http") {
			links = append(links, href)
		}
	})
	return text, links, nil
}

func IngestReader(ctx context.Context, cl *openrouter.Client, embModel string, r io.Reader, source string, store *Store) error {
	b, err := io.ReadAll(r)
	if err != nil {
		return err
	}
	chunks := ChunkText(compactSpaces(string(b)), 300)
	if len(chunks) == 0 {
		return fmt.Errorf("no text in %s", source)
	}
	embs, err := cl.Embeddings(ctx, embModel, chunks)
	if err != nil {
		return err
	}
	cs := make([]Chunk, 0, len(chunks))
	for i, ch := range chunks {
		cs = append(cs, Chunk{ID: sha(source) + fmt.Sprintf("-%d", i), Source: source, Text: ch, Vector: embs[i]})
	}
	store.Add(cs...)
	return store.Save()
}

func compactSpaces(s string) string {
	s = strings.ReplaceAll(s, "\n", " ")
	s = strings.ReplaceAll(s, "\t", " ")
	for strings.Contains(s, "  ") {
		s = strings.ReplaceAll(s, "  ", " ")
	}
	return strings.TrimSpace(s)
}

// --- Simple timeout helper
func Ctx() (context.Context, context.CancelFunc) {
	return context.WithTimeout(context.Background(), 60*time.Second)
}
