package sequencer

import (
	"context"
	"errors"
	"testing"
	"time"

	"gitlab.com/Khushii_260206/darkpool-backend/internal/domain"
	"gitlab.com/Khushii_260206/darkpool-backend/internal/matching"
)

type detailedExecutorFunc func(context.Context, *domain.Order, matching.ExecutionMetadata) (matching.ProcessResult, error)

func (f detailedExecutorFunc) SubmitDetailed(ctx context.Context, incoming *domain.Order, execution matching.ExecutionMetadata) (matching.ProcessResult, error) {
	return f(ctx, incoming, execution)
}

func TestExecuteDetailed(t *testing.T) {
	seq, err := New(7, 0)
	if err != nil {
		t.Fatal(err)
	}
	ctx, at := context.Background(), time.Unix(1, 0)
	exec := detailedExecutorFunc(func(_ context.Context, _ *domain.Order, execution matching.ExecutionMetadata) (matching.ProcessResult, error) {
		return matching.ProcessResult{Adjustments: []matching.Adjustment{{ReleasedUnits: execution.Sequence}}}, nil
	})

	result, sequence, err := seq.ExecuteDetailed(ctx, exec, nil, at, 0, 0, nil)
	if err != nil || sequence != 8 || len(result.Adjustments) != 1 || result.Adjustments[0].ReleasedUnits != 8 {
		t.Fatalf("ExecuteDetailed() = %+v, %d, %v", result, sequence, err)
	}
	if _, _, err := seq.ExecuteDetailed(ctx, nil, nil, at, 0, 0, nil); !errors.Is(err, ErrNilExecutor) {
		t.Fatalf("nil executor error = %v", err)
	}
	if _, _, err := seq.ExecuteDetailed(ctx, exec, nil, time.Time{}, 0, 0, nil); !errors.Is(err, ErrInvalidExecutedAt) {
		t.Fatalf("zero time error = %v", err)
	}
	var missing *Sequencer
	if _, _, err := missing.ExecuteDetailed(ctx, exec, nil, at, 0, 0, nil); !errors.Is(err, ErrNilSequencer) {
		t.Fatalf("nil sequencer error = %v", err)
	}
	if seq.LastSequence() != 8 {
		t.Fatalf("last sequence = %d", seq.LastSequence())
	}
}
