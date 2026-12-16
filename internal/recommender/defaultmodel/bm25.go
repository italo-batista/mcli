package defaultmodel

import (
	"math"
	"strings"
	"unicode"
)

// BM25 parameters (standard Okapi values).
const (
	bm25K1 = 1.2
	bm25B  = 0.75
)

// BM25 is a small in-memory Okapi BM25 index over short documents (catalog commands,
// templates and their descriptions). It is pure lexical retrieval: no embeddings and
// no generative model.
type BM25 struct {
	docs   []bm25Doc
	ids    map[string]int
	df     map[string]int
	avgLen float64
}

type bm25Doc struct {
	id  string
	tf  map[string]int
	len int
}

// NewBM25 returns an empty index.
func NewBM25() *BM25 { return &BM25{ids: map[string]int{}, df: map[string]int{}} }

// Tokens lower-cases text and splits it on anything that is not a letter or digit.
// Template slots such as {pod} yield their name ("pod").
func Tokens(text string) []string {
	return strings.FieldsFunc(strings.ToLower(text), func(r rune) bool {
		return !unicode.IsLetter(r) && !unicode.IsDigit(r)
	})
}

// Add indexes text under id; adding the same id again appends to that document.
func (x *BM25) Add(id, text string) {
	toks := Tokens(text)
	i, ok := x.ids[id]
	if !ok {
		i = len(x.docs)
		x.ids[id] = i
		x.docs = append(x.docs, bm25Doc{id: id, tf: map[string]int{}})
	}
	d := &x.docs[i]
	for _, t := range toks {
		if d.tf[t] == 0 {
			x.df[t]++
		}
		d.tf[t]++
	}
	d.len += len(toks)
	var total int
	for _, d := range x.docs {
		total += d.len
	}
	x.avgLen = float64(total) / float64(len(x.docs))
}

// Len returns the number of documents.
func (x *BM25) Len() int { return len(x.docs) }

// Score returns the BM25 score of document id for query (0 for unknown ids or empty
// queries).
func (x *BM25) Score(id, query string) float64 {
	i, ok := x.ids[id]
	if !ok {
		return 0
	}
	return x.score(&x.docs[i], Tokens(query))
}

func (x *BM25) score(d *bm25Doc, q []string) float64 {
	n := float64(len(x.docs))
	var s float64
	for _, t := range q {
		f := float64(d.tf[t])
		if f == 0 {
			continue
		}
		df := float64(x.df[t])
		idf := math.Log(1 + (n-df+0.5)/(df+0.5))
		norm := f * (bm25K1 + 1) / (f + bm25K1*(1-bm25B+bm25B*float64(d.len)/x.avgLen))
		s += idf * norm
	}
	return s
}

// Hit is a search result.
type Hit struct {
	ID    string
	Score float64
}

// Search ranks every document with a positive score for query, best first.
func (x *BM25) Search(query string, limit int) []Hit {
	q := Tokens(query)
	if len(q) == 0 {
		return nil
	}
	var out []Hit
	for i := range x.docs {
		if s := x.score(&x.docs[i], q); s > 0 {
			out = append(out, Hit{ID: x.docs[i].id, Score: s})
		}
	}
	sortHits(out)
	if limit > 0 && len(out) > limit {
		out = out[:limit]
	}
	return out
}

func sortHits(h []Hit) {
	for i := 1; i < len(h); i++ { // insertion sort: tiny inputs, stable
		for j := i; j > 0 && (h[j].Score > h[j-1].Score); j-- {
			h[j], h[j-1] = h[j-1], h[j]
		}
	}
}
