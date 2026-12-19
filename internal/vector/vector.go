// Package vector turns text into vectors and finds the closest ones: what rolly's meaning-based
// search is built on (ADR-005).
//
// A vector ("embedding") is a list of numbers a small model makes from a piece of text. Texts that
// mean similar things get similar numbers, which is how rolly can find "people who do bookkeeping
// for property firms" when nobody's record uses those words.
//
// An Embedder is the one small interface an engine has to meet. Local is the built-in engine: it
// asks a model server on this computer (Ollama, LM Studio, llama.cpp). rolly keeps each vector as one
// byte per number, in its own database, and never keeps the text a vector was made from.
//
// Adapted from sully's internal/embed (MIT): the client, the packing of a vector into bytes, the
// search, and the labels some models want in front of a text.
package vector

import (
	"container/heap"
	"context"
	"errors"
	"math"
	"sort"
)

// Errors callers can test for with errors.Is.
var (
	// ErrNotSetUp means no engine has been chosen. Nothing was sent anywhere.
	ErrNotSetUp = errors.New("meaning-based search is not set up")
	// ErrNotLocal means the address is not on this computer. Nothing was sent.
	ErrNotLocal = errors.New("the model's address is not on this computer")
	// ErrServerDown means nothing answered at the address.
	ErrServerDown = errors.New("the model server did not answer")
	// ErrModelMissing means the server answered but does not have the model.
	ErrModelMissing = errors.New("the model is not installed")
)

// Embedder makes vectors from text. An engine is one implementation of it.
type Embedder interface {
	// Scheme names how the vectors are made: the engine, the model and the labels put in front of a
	// text. Vectors made under different schemes are never compared.
	Scheme() string
	// Describe says what the engine is, for a person: "the model nomic-embed-text at http://…".
	Describe() string
	// Documents returns one vector for each text that is to be found later, in the same order.
	Documents(ctx context.Context, texts []string) ([][]float32, error)
	// Query returns the vector for something a person is looking for.
	Query(ctx context.Context, text string) ([]float32, error)
}

// Quantize turns a model's vector into what rolly stores: one signed byte per number. The vector is
// first scaled to length 1, then each number is multiplied by 127, rounded and kept within
// -127..127. norm is the length of the result, which rounding leaves a little off 127; a score needs
// it. A vector of zeros, or one that is not made of numbers, gives zeros and norm 0.
func Quantize(v []float32) (q []int8, norm float64) {
	q = make([]int8, len(v))
	var sum float64
	for _, x := range v {
		sum += float64(x) * float64(x)
	}
	if sum == 0 || math.IsNaN(sum) || math.IsInf(sum, 0) {
		return q, 0
	}
	scale := 127 / math.Sqrt(sum)
	var squares int64
	for i, x := range v {
		r := math.Round(float64(x) * scale)
		r = max(-127, min(127, r))
		q[i] = int8(r)
		squares += int64(r) * int64(r)
	}
	return q, math.Sqrt(float64(squares))
}

// Bytes is a packed vector as it is stored: one byte per number.
func Bytes(q []int8) []byte {
	out := make([]byte, len(q))
	for i, x := range q {
		out[i] = byte(x) //nolint:gosec // a stored byte is an int8 by definition
	}
	return out
}

// Unpack reads a stored vector back.
func Unpack(b []byte) []int8 {
	out := make([]int8, len(b))
	for i, x := range b {
		out[i] = int8(x) //nolint:gosec // as above
	}
	return out
}

// Score is how alike two packed vectors are, given their lengths from Quantize: 1 for the same
// meaning, 0 for unrelated, -1 for opposite. Vectors of different sizes, or a zero vector, give 0.
func Score(q []int8, qnorm float64, stored []byte, norm float64) float64 {
	if len(q) != len(stored) || len(q) == 0 || qnorm == 0 || norm == 0 {
		return 0
	}
	return float64(dot(q, stored)) / (qnorm * norm)
}

// dot is the dot product of a packed vector and a stored one. Each product is at most 127*127, so
// even thousands of numbers stay far inside an int32. Four running sums let the processor work on
// four numbers at once.
func dot(q []int8, b []byte) int32 {
	b = b[:len(q)]
	var s0, s1, s2, s3 int32
	i := 0
	for ; i+4 <= len(q); i += 4 {
		s0 += int32(q[i]) * int32(int8(b[i]))     //nolint:gosec // a stored byte is an int8 by definition
		s1 += int32(q[i+1]) * int32(int8(b[i+1])) //nolint:gosec // as above
		s2 += int32(q[i+2]) * int32(int8(b[i+2])) //nolint:gosec // as above
		s3 += int32(q[i+3]) * int32(int8(b[i+3])) //nolint:gosec // as above
	}
	for ; i < len(q); i++ {
		s0 += int32(q[i]) * int32(int8(b[i])) //nolint:gosec // as above
	}
	return s0 + s1 + s2 + s3
}

// Hit is one thing found: its id and how alike it is to what was asked for.
type Hit struct {
	ID    string  `json:"id"`
	Score float64 `json:"score"`
}

// Best keeps the closest few of the hits it is shown. It holds only that many in memory, however
// many it sees.
type Best struct {
	limit int
	top   hitHeap
}

// NewBest returns a Best that keeps limit hits.
func NewBest(limit int) *Best { return &Best{limit: limit, top: make(hitHeap, 0, max(limit, 0)+1)} }

// Add offers one hit.
func (b *Best) Add(h Hit) {
	switch {
	case b.limit <= 0:
	case len(b.top) < b.limit:
		heap.Push(&b.top, h)
	case better(h, b.top[0]):
		b.top[0] = h
		heap.Fix(&b.top, 0)
	}
}

// Hits returns what was kept, best first.
func (b *Best) Hits() []Hit {
	out := append([]Hit(nil), b.top...)
	sort.Slice(out, func(i, j int) bool { return better(out[i], out[j]) })
	return out
}

// better orders hits: the higher score first, and for equal scores the lower id, so an answer never
// depends on the order rows happen to be read in.
func better(a, b Hit) bool {
	if a.Score != b.Score {
		return a.Score > b.Score
	}
	return a.ID < b.ID
}

// hitHeap keeps the worst of the best hits on top, ready to be replaced.
type hitHeap []Hit

func (h hitHeap) Len() int           { return len(h) }
func (h hitHeap) Less(i, j int) bool { return better(h[j], h[i]) }
func (h hitHeap) Swap(i, j int)      { h[i], h[j] = h[j], h[i] }
func (h *hitHeap) Push(x any)        { *h = append(*h, x.(Hit)) }
func (h *hitHeap) Pop() any {
	old := *h
	n := len(old)
	x := old[n-1]
	*h = old[:n-1]
	return x
}
