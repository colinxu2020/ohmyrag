package observability

import (
	"slices"
	"testing"
	"time"
)

func TestRetrievalIntervals(t *testing.T) {
	ctx, timer := StartRetrieval(t.Context())
	timer.advance(time.Millisecond, Embedding)
	timer.advance(6*time.Millisecond, Search)
	timer.advance(9*time.Millisecond, Search)
	timer.advance(13*time.Millisecond, Postprocess)
	timer.advance(15*time.Millisecond, "")
	want := []StageTiming{
		{Setup, 1, 1},
		{Embedding, 5, 1},
		{Search, 7, 2},
		{Postprocess, 2, 1},
	}
	if !slices.Equal(timer.stages, want) || timer.elapsedUS != 15000 {
		t.Fatalf("intervals = %+v, total = %d µs", timer.stages, timer.elapsedUS)
	}
	if RetrievalFrom(ctx) != timer || RetrievalFrom(t.Context()) != nil {
		t.Fatal("profile escaped its request")
	}
}
