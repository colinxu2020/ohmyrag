package observability

import (
	"context"
	"math"
	"time"

	"go.uber.org/zap"

	"ragflow/internal/common"
)

type RetrievalStage string

const (
	Setup       RetrievalStage = "setup"
	Permissions RetrievalStage = "permissions"
	Metadata    RetrievalStage = "metadata"
	Preprocess  RetrievalStage = "preprocess"
	Models      RetrievalStage = "models"
	Embedding   RetrievalStage = "embedding"
	Search      RetrievalStage = "search"
	Scoring     RetrievalStage = "scoring"
	Rerank      RetrievalStage = "rerank"
	Postprocess RetrievalStage = "postprocess"
	Recheck     RetrievalStage = "recheck"
	Audit       RetrievalStage = "audit"
	Graph       RetrievalStage = "graph"
)

type RetrievalProfile struct {
	TotalMS float64       `json:"total_ms"`
	Stages  []StageTiming `json:"stages"`
}

type StageTiming struct {
	Name       RetrievalStage `json:"name"`
	DurationMS float64        `json:"duration_ms"`
	Visits     int            `json:"visits"`
}

type retrievalKey struct{}

// RetrievalTimer follows one sequential retrieval, including retries. Only the
// orchestrating goroutine changes stages. Parallel work inside a stage costs
// its elapsed wall time once, regardless of how many workers run.
type RetrievalTimer struct {
	start     time.Time
	current   int
	elapsedUS int64
	stages    []StageTiming
}

func StartRetrieval(ctx context.Context) (context.Context, *RetrievalTimer) {
	timer := &RetrievalTimer{start: time.Now(), stages: make([]StageTiming, 1, 13)}
	timer.stages[0] = StageTiming{Name: Setup, Visits: 1}
	return context.WithValue(ctx, retrievalKey{}, timer), timer
}

// RetrievalFrom returns nil outside a profiled request, e.g. during ingestion.
func RetrievalFrom(ctx context.Context) *RetrievalTimer {
	timer, _ := ctx.Value(retrievalKey{}).(*RetrievalTimer)
	return timer
}

// Enter ends the previous stage and starts a new interval. Repeated stages are
// accumulated in first-seen order, so retries never overwrite earlier work.
func (t *RetrievalTimer) Enter(stage RetrievalStage) {
	if t == nil {
		return
	}
	t.advance(time.Since(t.start), stage)
}

func (t *RetrievalTimer) advance(elapsed time.Duration, next RetrievalStage) {
	us := elapsed.Microseconds()
	t.stages[t.current].DurationMS += float64(us-t.elapsedUS) / 1000
	t.elapsedUS = us
	if next == "" {
		return
	}
	for i := range t.stages {
		if t.stages[i].Name == next {
			t.current = i
			t.stages[i].Visits++
			return
		}
	}
	t.current = len(t.stages)
	t.stages = append(t.stages, StageTiming{Name: next, Visits: 1})
}

// Finish emits only fixed stage names, counts and durations. In particular,
// failed searches must not put the query, documents or provider errors here.
func (t *RetrievalTimer) Finish(ctx context.Context, source string, success bool) *RetrievalProfile {
	t.advance(time.Since(t.start), "")
	for i := range t.stages {
		stage := &t.stages[i]
		if stage.Visits > 1 {
			stage.DurationMS = math.Round(stage.DurationMS*1000) / 1000
		}
	}
	report := &RetrievalProfile{TotalMS: float64(t.elapsedUS) / 1000, Stages: t.stages}
	common.InfoCtx(ctx, "Retrieval profile", zap.String("source", source),
		zap.Bool("success", success), zap.String("last_stage", string(t.stages[t.current].Name)),
		zap.Float64("total_ms", report.TotalMS), zap.Any("stages", report.Stages))
	return report
}
