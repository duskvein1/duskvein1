package main

import (
	"context"
	"errors"
	"fmt"
	"sort"
)

type execute func(context.Context, Task) error
type save func(map[string]bool) error

type outcome struct {
	task int
	err  error
}

func (g *Graph) run(ctx context.Context, done map[string]bool, persist save, runTask execute) error {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	remaining := make([]int, len(g.Tasks))
	var ready []int
	for id := range done {
		if _, ok := g.Index[id]; !ok || !done[id] {
			return fmt.Errorf("invalid checkpoint entry %q", id)
		}
	}
	for i, t := range g.Tasks {
		for _, dep := range t.Needs {
			if !done[dep] {
				if done[t.ID] {
					return fmt.Errorf("checkpoint missing prerequisite %q for %q", dep, t.ID)
				}
				remaining[i]++
			}
		}
		if remaining[i] == 0 && !done[t.ID] {
			ready = append(ready, i)
		}
	}
	results := make(chan outcome)
	free, active := g.Capacity, 0
	var failures []error
	var fatal error
	for {
		if ctx.Err() == nil {
			sort.Slice(ready, func(i, j int) bool {
				a, b := ready[i], ready[j]
				if g.Priority[a] == g.Priority[b] {
					return g.Tasks[a].ID < g.Tasks[b].ID
				}
				return g.Priority[a] > g.Priority[b]
			})
			waiting := ready[:0]
			for _, i := range ready {
				t := g.Tasks[i]
				if t.Slots > free {
					waiting = append(waiting, i)
					continue
				}
				free -= t.Slots
				active++
				go func(index int, task Task) {
					results <- outcome{index, runTask(ctx, task)}
				}(i, t)
			}
			ready = waiting
		}
		if active == 0 {
			break
		}
		result := <-results
		t := g.Tasks[result.task]
		free += t.Slots
		active--
		if result.err != nil {
			failures = append(failures, fmt.Errorf("%s: %w", t.ID, result.err))
			continue
		}
		if fatal != nil {
			continue
		}
		done[t.ID] = true
		if err := persist(done); err != nil {
			delete(done, t.ID)
			fatal = fmt.Errorf("save checkpoint: %w", err)
			cancel()
			continue
		}
		for _, child := range g.Children[result.task] {
			remaining[child]--
			if remaining[child] == 0 {
				ready = append(ready, child)
			}
		}
	}
	if fatal != nil {
		return fatal
	}
	if ctx.Err() != nil {
		return ctx.Err()
	}
	if len(failures) != 0 {
		return fmt.Errorf("completed %d/%d tasks: %w", len(done), len(g.Tasks), errors.Join(failures...))
	}
	return nil
}
