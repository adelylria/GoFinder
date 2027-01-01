// Package usage recuerda qué programas se abren para poner primero los más usados.
package usage

import (
	"encoding/json"
	"errors"
	"math"
	"os"
	"path/filepath"
	"sync"
	"time"
)

const (
	// Cada uso vale la mitad después de este tiempo, así los programas que se
	// dejan de usar van bajando.
	halfLife = 30 * 24 * time.Hour
	// Por debajo de este valor un programa se olvida: un solo uso dura unos cinco meses.
	minScore = 0.03
)

// Store guarda los usos en un archivo del equipo.
type Store struct {
	path string
	now  func() time.Time

	mu      sync.Mutex
	entries map[string]entry
}

type entry struct {
	Score float64   `json:"score"`
	Last  time.Time `json:"last"`
}

// Load lee los usos guardados en path. Si el archivo no existe o está dañado,
// empieza de cero; el error solo sirve para informar.
func Load(path string) (*Store, error) {
	s := &Store{path: path, now: time.Now, entries: make(map[string]entry)}
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return s, nil
	}
	if err != nil {
		return s, err
	}
	if err := json.Unmarshal(data, &s.entries); err != nil || s.entries == nil {
		s.entries = make(map[string]entry)
		return s, err
	}
	return s, nil
}

// Score indica cuánto se ha usado un programa últimamente; 0 si nunca.
func (s *Store) Score(id string) float64 {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.entries[id].at(s.now())
}

// Record suma un uso y lo guarda.
func (s *Store) Record(id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	now := s.now()
	s.entries[id] = entry{Score: s.entries[id].at(now) + 1, Last: now}
	for other, e := range s.entries {
		if e.at(now) < minScore {
			delete(s.entries, other)
		}
	}
	return s.save()
}

func (e entry) at(now time.Time) float64 {
	age := max(now.Sub(e.Last), 0)
	return e.Score * math.Exp2(-float64(age)/float64(halfLife))
}

// save escribe en un archivo temporal y lo renombra, para no dejar el archivo a
// medias si GoFinder se cierra mientras guarda.
func (s *Store) save() error {
	data, err := json.MarshalIndent(s.entries, "", "  ")
	if err != nil {
		return err
	}
	dir := filepath.Dir(s.path)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(dir, "usage-*.tmp")
	if err != nil {
		return err
	}
	_, writeErr := tmp.Write(data)
	if err := errors.Join(writeErr, tmp.Close()); err != nil {
		_ = os.Remove(tmp.Name())
		return err
	}
	if err := os.Rename(tmp.Name(), s.path); err != nil {
		_ = os.Remove(tmp.Name())
		return err
	}
	return nil
}
