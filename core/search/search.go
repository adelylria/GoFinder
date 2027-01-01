// Package search ordena y filtra los programas según lo que escribe el usuario.
//
// Cada coincidencia recibe una puntuación según lo directa que es (nombre
// exacto, principio del nombre, principio de una palabra, iniciales...). Las
// erratas solo se tienen en cuenta cuando no hay ninguna coincidencia mejor.
package search

import (
	"cmp"
	"slices"
	"strings"
	"unicode"

	"golang.org/x/text/unicode/norm"
)

// Puntuaciones por tipo de coincidencia, de más a menos directa.
const (
	scoreExact      = 1000
	scorePrefix     = 900
	scoreWordStart  = 800
	scoreAllWords   = 700
	scoreInitials   = 600
	scoreSubstring  = 500
	scoreAllPartial = 450
	scoreTypo       = 300

	// Los alias (nombre del ejecutable, nombre en inglés...) valen algo menos
	// que el nombre visible: un alias exacto queda por debajo de un nombre que
	// empieza por el texto, pero por encima del resto.
	aliasPenalty = 150
	// Coste de cada palabra saltada al buscar por iniciales.
	skippedWordPenalty = 5
	// Un límite interno ("Shell" en "PowerShell") vale algo menos que una palabra.
	innerWordPenalty = 20
)

// Item es un programa que se puede buscar.
type Item struct {
	ID      string
	Name    string
	Aliases []string
	Weight  float64 // cuánto se usa; decide entre coincidencias igual de buenas
}

// Index guarda los programas ya preparados para buscar.
type Index struct {
	entries []entry
}

type entry struct {
	id      string
	weight  float64
	name    text
	aliases []text
}

// text es un nombre normalizado: sin tildes, en minúsculas y sin separadores.
type text struct {
	compact string
	words   []word
}

type word struct {
	start int  // posición dentro de compact
	inner bool // la palabra empieza por un cambio de mayúsculas, no por un separador
	value string
}

// New prepara los programas: primero los más usados y después por orden alfabético.
func New(items []Item) *Index {
	entries := make([]entry, 0, len(items))
	for _, item := range items {
		e := entry{id: item.ID, weight: item.Weight, name: newText(item.Name)}
		for _, alias := range item.Aliases {
			if t := newText(alias); t.compact != "" && t.compact != e.name.compact {
				e.aliases = append(e.aliases, t)
			}
		}
		entries = append(entries, e)
	}
	slices.SortStableFunc(entries, func(a, b entry) int {
		return cmp.Or(
			cmp.Compare(b.weight, a.weight),
			cmp.Compare(a.name.compact, b.name.compact),
			cmp.Compare(a.id, b.id),
		)
	})
	return &Index{entries: entries}
}

// Search devuelve los ID de los programas que encajan con query, del más al
// menos relevante. Sin texto devuelve todos, con los más usados primero.
func (ix *Index) Search(query string) []string {
	q := newText(query)
	if q.compact == "" {
		if strings.TrimSpace(query) != "" {
			return nil
		}
		ids := make([]string, len(ix.entries))
		for i, e := range ix.entries {
			ids[i] = e.id
		}
		return ids
	}

	terms := strings.FieldsFunc(fold(query), isSeparator)
	matches := ix.collect(func(e entry) int { return scoreEntry(e, q.compact, terms) })
	if len(matches) == 0 {
		matches = ix.collect(func(e entry) int { return scoreTypos(e.name, terms) })
	}

	ids := make([]string, len(matches))
	for i, m := range matches {
		ids[i] = m.id
	}
	return ids
}

type match struct {
	id     string
	score  int
	weight float64
	length int
}

func (ix *Index) collect(score func(entry) int) []match {
	var matches []match
	for _, e := range ix.entries {
		if s := score(e); s > 0 {
			matches = append(matches, match{id: e.id, score: s, weight: e.weight, length: len(e.name.compact)})
		}
	}
	// A igual puntuación manda el uso, y después el nombre más corto. El resto
	// conserva el orden alfabético.
	slices.SortStableFunc(matches, func(a, b match) int {
		return cmp.Or(
			cmp.Compare(b.score, a.score),
			cmp.Compare(b.weight, a.weight),
			cmp.Compare(a.length, b.length),
		)
	})
	return matches
}

func scoreEntry(e entry, compact string, terms []string) int {
	best := scoreText(e.name, compact, terms)
	if best == 0 {
		best = scorePartial(e.name.compact, compact, terms)
	}
	for _, alias := range e.aliases {
		if s := scoreText(alias, compact, terms); s > 0 {
			best = max(best, s-aliasPenalty)
		}
	}
	return best
}

// scoreText puntúa las coincidencias que empiezan en el principio de alguna palabra.
func scoreText(t text, compact string, terms []string) int {
	switch {
	case t.compact == compact:
		return scoreExact
	case strings.HasPrefix(t.compact, compact):
		return scorePrefix
	}

	best := 0
	for _, w := range t.words {
		if strings.HasPrefix(t.compact[w.start:], compact) {
			s := scoreWordStart
			if w.inner {
				s -= innerWordPenalty
			}
			best = max(best, s)
		}
	}
	if best > 0 {
		return best
	}
	if len(terms) > 1 && matchAllWords(t, terms) {
		return scoreAllWords
	}
	if skipped, ok := matchInitials(t, compact); ok {
		return max(scoreInitials-skipped*skippedWordPenalty, scoreSubstring+1)
	}
	return 0
}

func scorePartial(name, compact string, terms []string) int {
	if strings.Contains(name, compact) {
		return scoreSubstring
	}
	for _, term := range terms {
		if !strings.Contains(name, term) {
			return 0
		}
	}
	return scoreAllPartial
}

// matchAllWords indica si cada término empieza una palabra distinta, en
// cualquier orden.
func matchAllWords(t text, terms []string) bool {
	// Los términos más largos eligen primero para que uno corto no les quite
	// la única palabra que les sirve.
	terms = slices.Clone(terms)
	slices.SortStableFunc(terms, func(a, b string) int { return cmp.Compare(len(b), len(a)) })

	used := make([]bool, len(t.words))
	for _, term := range terms {
		i := -1
		for j, w := range t.words {
			if !used[j] && strings.HasPrefix(t.compact[w.start:], term) {
				i = j
				break
			}
		}
		if i < 0 {
			return false
		}
		used[i] = true
	}
	return true
}

// matchInitials indica si compact se puede formar con principios de palabras en
// orden ("vscode" -> Visual Studio Code) y cuántas palabras se salta entre medias.
func matchInitials(t text, compact string) (skipped int, ok bool) {
	// costs[i] es el menor número de saltos para cubrir los primeros i bytes.
	costs := make([]int, len(compact)+1)
	for i := 1; i < len(costs); i++ {
		costs[i] = unreachable
	}
	for _, w := range t.words {
		costs = addWord(costs, compact, w.value)
	}
	skipped = costs[len(compact)]
	return skipped, skipped < unreachable
}

const unreachable = 1 << 20

// addWord actualiza costs con una palabra más, que se puede saltar o usar.
func addWord(costs []int, compact, word string) []int {
	next := slices.Clone(costs)
	for i := 1; i < len(compact); i++ {
		next[i]++ // antes de empezar y después de terminar, saltar es gratis
	}
	for i, cost := range costs {
		for n := 1; n <= commonPrefix(compact[i:], word); n++ {
			next[i+n] = min(next[i+n], cost)
		}
	}
	return next
}

func commonPrefix(a, b string) int {
	n := 0
	for n < len(a) && n < len(b) && a[n] == b[n] {
		n++
	}
	return n
}

// scoreTypos acepta pequeñas erratas: cada término debe parecerse al principio
// de alguna palabra.
func scoreTypos(t text, terms []string) int {
	total := 0
	for _, term := range terms {
		best := -1
		for _, w := range t.words {
			if d := prefixDistance(term, w.value); d <= allowedTypos(term) && (best < 0 || d < best) {
				best = d
			}
		}
		if best < 0 {
			return 0
		}
		total += best
	}
	return max(scoreTypo-total, 1)
}

func allowedTypos(term string) int {
	switch n := len([]rune(term)); {
	case n < 4:
		return 0
	case n < 7:
		return 1
	default:
		return 2
	}
}

// prefixDistance es la menor distancia de edición entre term y cualquier
// principio de word. Intercambiar dos letras seguidas cuenta como una errata.
func prefixDistance(term, word string) int {
	a, b := []rune(term), []rune(word)
	var prev2 []int
	prev := make([]int, len(b)+1)
	for j := range prev {
		prev[j] = j
	}
	for i := 1; i <= len(a); i++ {
		row := make([]int, len(b)+1)
		row[0] = i
		for j := 1; j <= len(b); j++ {
			cost := 1
			if a[i-1] == b[j-1] {
				cost = 0
			}
			row[j] = min(prev[j]+1, row[j-1]+1, prev[j-1]+cost)
			if i > 1 && j > 1 && a[i-1] == b[j-2] && a[i-2] == b[j-1] {
				row[j] = min(row[j], prev2[j-2]+1)
			}
		}
		prev2, prev = prev, row
	}
	return slices.Min(prev)
}

// Key devuelve la forma normalizada de un nombre. Dos nombres con la misma
// clave son iguales para la búsqueda.
func Key(name string) string {
	return newText(name).compact
}

func newText(s string) text {
	var (
		t       text
		compact strings.Builder
		runes   = []rune(stripMarks(s))
	)
	for i, r := range runes {
		if isSeparator(r) {
			continue
		}
		if outer, inner := startsWord(runes, i); outer || inner {
			t.words = append(t.words, word{start: compact.Len(), inner: !outer})
		}
		compact.WriteRune(unicode.ToLower(r))
	}
	t.compact = compact.String()
	for i := range t.words {
		end := len(t.compact)
		if i+1 < len(t.words) {
			end = t.words[i+1].start
		}
		t.words[i].value = t.compact[t.words[i].start:end]
	}
	return t
}

// startsWord indica si en la posición i empieza una palabra: tras un separador
// (outer) o por un cambio de mayúsculas como en "PowerShell" o "EALauncher" (inner).
func startsWord(runes []rune, i int) (outer, inner bool) {
	if i == 0 || isSeparator(runes[i-1]) {
		return true, false
	}
	if !unicode.IsUpper(runes[i]) {
		return false, false
	}
	return false, !unicode.IsUpper(runes[i-1]) || (i+1 < len(runes) && unicode.IsLower(runes[i+1]))
}

func isSeparator(r rune) bool {
	return !unicode.IsLetter(r) && !unicode.IsDigit(r)
}

func fold(s string) string {
	return strings.ToLower(stripMarks(s))
}

// stripMarks quita tildes y símbolos de marca, y deja las letras equivalentes.
func stripMarks(s string) string {
	s = strings.NewReplacer("™", "", "®", "", "©", "", "µ", "u", "μ", "u").Replace(s)
	return strings.Map(func(r rune) rune {
		if unicode.Is(unicode.Mn, r) {
			return -1
		}
		return r
	}, norm.NFKD.String(s))
}
