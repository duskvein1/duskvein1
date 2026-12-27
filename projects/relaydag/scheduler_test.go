package main

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func job(id string, slots, cost int, deps ...string) Task {
	return Task{ID: id, Needs: deps, Slots: slots, Cost: cost, Command: []string{"true"}}
}

func graph(t *testing.T, cap int, tasks ...Task) *Graph {
	t.Helper()
	g, err := compile(Plan{cap, tasks})
	if err != nil {
		t.Fatal(err)
	}
	return g
}

func TestInvalidPlans(t *testing.T) {
	for _, tasks := range [][]Task{
		{job("a", 1, 1, "b"), job("b", 1, 1, "a")},
		{job("a", 1, 1, "missing")},
		{job("a", 3, 1)},
		{job("a", 1, 1), job("a", 1, 1)},
		{job("a", 1, 1), job("b", 1, 1, "a", "a")},
	} {
		if _, err := compile(Plan{2, tasks}); err == nil {
			t.Fatalf("accepted %v", tasks)
		}
	}
}

func TestCriticalPathBackfillsAndJoins(t *testing.T) {
	g := graph(t, 3, job("build", 2, 8), job("wide", 2, 6), job("small", 1, 1), job("join", 1, 1, "build", "wide", "small"))
	started := make(chan string, 4)
	gate := map[string]chan struct{}{}
	for _, task := range g.Tasks {
		gate[task.ID] = make(chan struct{})
	}
	ctx, cancel := context.WithTimeout(context.Background(), 4*time.Second)
	defer cancel()
	finished := make(chan error, 1)
	go func() {
		finished <- g.run(ctx, map[string]bool{}, func(map[string]bool) error { return nil }, func(ctx context.Context, task Task) error {
			started <- task.ID
			select {
			case <-gate[task.ID]:
				return nil
			case <-ctx.Done():
				return ctx.Err()
			}
		})
	}()
	next := func() string {
		t.Helper()
		select {
		case id := <-started:
			return id
		case <-ctx.Done():
			t.Fatal("scheduler stalled")
			return ""
		}
	}
	pair := map[string]bool{next(): true}
	pair[next()] = true
	if !pair["small"] || !pair["build"] {
		t.Fatal("unexpected initial tasks", pair)
	}
	close(gate["build"])
	if id := next(); id != "wide" {
		t.Fatal(id)
	}
	close(gate["small"])
	close(gate["wide"])
	if id := next(); id != "join" {
		t.Fatal(id)
	}
	close(gate["join"])
	if err := <-finished; err != nil {
		t.Fatal(err)
	}
}

func TestDownstreamCostChangesFirstChoice(t *testing.T) {
	g := graph(t, 1, job("tiny", 1, 1), job("heavy", 1, 8), job("tail", 1, 9, "tiny"))
	var order []string
	err := g.run(context.Background(), map[string]bool{}, func(map[string]bool) error { return nil }, func(_ context.Context, task Task) error {
		order = append(order, task.ID)
		return nil
	})
	if err != nil || strings.Join(order, ",") != "tiny,tail,heavy" {
		t.Fatal(order, err)
	}
}

func TestFailureResumeAndBinding(t *testing.T) {
	g := graph(t, 2, job("good", 1, 1), job("bad", 1, 1), job("child", 1, 1, "bad"))
	path := filepath.Join(t.TempDir(), "state")
	key := g.fingerprint("/demo")
	persist := func(d map[string]bool) error { return writeState(path, key, d) }
	err := g.run(context.Background(), map[string]bool{}, persist, func(_ context.Context, task Task) error {
		if task.ID == "bad" {
			return errors.New("injected failure")
		}
		return nil
	})
	if err == nil {
		t.Fatal("missing failure")
	}
	done, err := readState(path, key)
	if err != nil || len(done) != 1 || !done["good"] {
		t.Fatal(done, err)
	}
	var order []string
	err = g.run(context.Background(), done, persist, func(_ context.Context, task Task) error {
		order = append(order, task.ID)
		return nil
	})
	if err != nil || strings.Join(order, ",") != "bad,child" {
		t.Fatal(order, err)
	}
	if _, err := readState(path, g.fingerprint("/other")); err == nil {
		t.Fatal("accepted unrelated checkpoint")
	}
}

func TestPersistFailureStopsDependents(t *testing.T) {
	g := graph(t, 1, job("parent", 1, 1), job("child", 1, 1, "parent"))
	calls := 0
	err := g.run(context.Background(), map[string]bool{}, func(map[string]bool) error { return os.ErrPermission }, func(context.Context, Task) error {
		calls++
		return nil
	})
	if !errors.Is(err, os.ErrPermission) || calls != 1 {
		t.Fatal(calls, err)
	}
}

func TestLockExcludesSecondRunner(t *testing.T) {
	path := filepath.Join(t.TempDir(), "state")
	first, err := lockState(path)
	if err != nil {
		t.Fatal(err)
	}
	defer first.Close()
	if f, err := lockState(path); err == nil {
		f.Close()
		t.Fatal("acquired a competing lock")
	}
}
