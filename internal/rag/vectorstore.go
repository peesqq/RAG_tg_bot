package rag

import (
	"encoding/json"
	"errors"
	"math"
	"os"
	"path/filepath"
	"strings"
	"sync"
)

type Chunk struct {
	ID     string    `json:"id"`
	Source string    `json:"source"`
	Text   string    `json:"text"`
	Vector []float32 `json:"vector"`
}

type Store struct {
	mu   sync.RWMutex
	path string
	Data []Chunk `json:"data"`
}

func NewStore(path string) *Store {
	return &Store{path: path}
}

func (s *Store) Load() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	b, err := os.ReadFile(s.path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			s.Data = []Chunk{}
			return nil
		}
		return err
	}

	var wrapper struct {
		Data []Chunk `json:"data"`
	}
	if err := json.Unmarshal(b, &wrapper); err == nil && len(wrapper.Data) > 0 {
		s.Data = wrapper.Data
		return nil
	}
	return json.Unmarshal(b, &s.Data)
}

func (s *Store) Save() error {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if err := os.MkdirAll(filepath.Dir(s.path), 0o755); err != nil {
		return err
	}
	b, _ := json.MarshalIndent(struct {
		Data []Chunk `json:"data"`
	}{s.Data}, "", "  ")
	return os.WriteFile(s.path, b, 0o644)
}

func (s *Store) Add(chunks ...Chunk) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.Data = append(s.Data, chunks...)
}

type Scored struct {
	Chunk
	Score float32
}

func cosine(a, b []float32) float32 {
	var dot, na, nb float64
	n := int(math.Min(float64(len(a)), float64(len(b))))
	for i := 0; i < n; i++ {
		dot += float64(a[i]) * float64(b[i])
		na += float64(a[i]) * float64(a[i])
		nb += float64(b[i]) * float64(b[i])
	}
	if na == 0 || nb == 0 {
		return 0
	}
	return float32(dot / (math.Sqrt(na) * math.Sqrt(nb)))
}

func (s *Store) TopK(query []float32, k int, question string) []Scored {
	s.mu.RLock()
	defer s.mu.RUnlock()
	res := make([]Scored, 0, len(s.Data))
	for _, c := range s.Data {
		res = append(res, Scored{Chunk: c, Score: cosine(query, c.Vector)})
	}
	if k > len(res) {
		k = len(res)
	}
	for i := 0; i < k; i++ {
		max := i
		for j := i + 1; j < len(res); j++ {
			if res[j].Score > res[max].Score {
				max = j
			}
		}
		res[i], res[max] = res[max], res[i]
	}

	top := res[:k]

	// --- fallback по ключевым словам ---
	lowers := strings.ToLower(question)
	found := false
	for _, c := range top {
		if strings.Contains(strings.ToLower(c.Text), lowers) {
			found = true
			break
		}
	}
	if !found {
		for _, c := range s.Data {
			if strings.Contains(strings.ToLower(c.Text), lowers) {
				top = append([]Scored{{Chunk: c, Score: 1.0}}, top...)
				break
			}
		}
	}
	return top
}
