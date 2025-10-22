# Telegram RAG Bot (Go + OpenRouter)

Минимальный рабочий бот Telegram на Go с RAG. Инжестит сайт или локальные файлы, хранит эмбеддинги в JSON, отвечает на вопросы с опорой на найденный контекст. Использует OpenRouter API (OpenAI-совместимо).

## Быстрый старт

1. Установите Go 1.22+
2. Скопируйте `.env.example` в `.env` и заполните значения.
3. Инжест данных:
   - Из URL: `go run ./cmd/ingest --url https://example.com --depth 1`
   - Из файла: `go run ./cmd/ingest --file ./data/sample.txt`
4. Запуск бота: `go run ./cmd/bot`

Бот читает `./store/embeddings.json`. Если база пуста, он ответит, что данных нет.

## Переменные окружения (.env)

```
TELEGRAM_BOT_TOKEN=токен_тг_бота
OPENROUTER_API_KEY=апи_ключ
OPENROUTER_MODEL=tngtech/deepseek-r1t2-chimera:free
EMBEDDING_MODEL=all-minilm
EMBEDDING_PROVIDER=ollama
HTTP_REFERER=https://openrouter.ai
X_TITLE=LocalRAGBot
MAX_CONTEXT_CHUNKS=5
TEMPERATURE=0.2
```

## Структура
```
cmd/bot/main.go           # запуск Telegram-бота
cmd/ingest/main.go        # однократный инжест сайта/файла
internal/config/config.go
internal/openrouter/client.go
internal/rag/vectorstore.go
internal/rag/ingest.go
internal/rag/retriever.go
data/sample.txt
store/embeddings.json     # создастся после инжеста
```

## Пример запроса
- Пользователь: "Какие услуги вы предоставляете?"
- Бот: извлечет топ-куски из базы, подставит как контекст и сгенерирует ответ.


