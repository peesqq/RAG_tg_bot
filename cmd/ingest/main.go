package main

import (
	"flag"
	"fmt"
	"log"
	"os"

	"tg-rag-bot-openrouter/internal/config"
	"tg-rag-bot-openrouter/internal/openrouter"
	"tg-rag-bot-openrouter/internal/rag"
)

func main() {
	cfg := config.Load()
	store := rag.NewStore("./store/embeddings.json")
	_ = store.Load()

	url := flag.String("url", "", "URL страницы для инжеста")
	file := flag.String("file", "", "путь к локальному файлу для инжеста")
	depth := flag.Int("depth", 1, "глубина обхода сайта")
	flag.Parse()

	cl := openrouter.New(cfg.OpenRouterKey, cfg.HTTPReferer, cfg.XTitle)
	ctx, cancel := rag.Ctx()
	defer cancel()

	if *url == "" && *file == "" {
		log.Fatal("нужно указать --url или --file")
	}

	if *url != "" {
		fmt.Println(cfg.EmbeddingModel)
		if err := rag.IngestURL(ctx, cl, cfg.EmbeddingModel, *url, store, *depth); err != nil {
			log.Fatal(err)
		}
		log.Println("OK: инжест URL завершён")
		return
	}

	if *file != "" {
		f, err := os.Open(*file)
		if err != nil {
			log.Fatal(err)
		}
		defer f.Close()
		if err := rag.IngestReader(ctx, cl, cfg.EmbeddingModel, f, *file, store); err != nil {
			log.Fatal(err)
		}
		log.Println("OK: инжест файла завершён")
		return
	}
}
