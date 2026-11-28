package jobs

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"testing"
)

var quiet = slog.New(slog.NewTextHandler(io.Discard, nil))

func TestRunKeepsOrderAndGoesOnAfterAFailure(t *testing.T) {
	var ran []string
	task := func(name string, err error) Task {
		return Task{Name: name, Run: func(context.Context) error { ran = append(ran, name); return err }}
	}
	results, failed := Run(context.Background(), quiet, []Task{
		task("first", nil), task("second", errors.New("boom")), task("third", ErrPartly), task("fourth", nil),
	})
	if !failed || len(ran) != 4 || ran[3] != "fourth" {
		t.Fatalf("failed %v, ran %v", failed, ran)
	}
	want := []bool{false, true, true, false}
	for i, r := range results {
		if r.Name != ran[i] || r.Failed != want[i] {
			t.Errorf("result %d = %+v", i, r)
		}
	}
	if _, failed := Run(context.Background(), quiet, []Task{task("ok", nil)}); failed {
		t.Error("a run with no failing task is not failed")
	}
}

func TestRunStoppingIsNotAFailure(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	_, failed := Run(ctx, quiet, []Task{{Name: "cut short", Run: func(ctx context.Context) error { return ctx.Err() }}})
	if failed {
		t.Error("an error after ctx ended must not fail the run")
	}
}
