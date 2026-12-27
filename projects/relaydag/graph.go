package main

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"sort"
	"strings"
)

type Task struct {
	ID       string   `json:"id"`
	Needs    []string `json:"needs,omitempty"`
	Slots    int      `json:"slots"`
	Cost     int      `json:"cost"`
	Timeout  int      `json:"timeout_seconds,omitempty"`
	Command  []string `json:"command"`
}

type Plan struct {
	Capacity int    `json:"capacity"`
	Tasks    []Task `json:"tasks"`
}

type Graph struct {
	Plan
	Index    map[string]int
	Children [][]int
	Priority []int64
}

func compile(p Plan) (*Graph, error) {
	if p.Capacity < 1 || len(p.Tasks) == 0 {
		return nil, fmt.Errorf("capacity and task count must be positive")
	}
	n := len(p.Tasks)
	g := &Graph{Plan: p, Index: make(map[string]int, n), Children: make([][]int, n), Priority: make([]int64, n)}
	degree := make([]int, n)
	for i, t := range p.Tasks {
		if strings.TrimSpace(t.ID) == "" || len(t.Command) == 0 || t.Command[0] == "" ||
			t.Slots < 1 || t.Slots > p.Capacity || t.Cost < 1 || t.Cost > 1_000_000 || t.Timeout < 0 || t.Timeout > 86400 {
			return nil, fmt.Errorf("invalid task at index %d (%q): check id, command, slots, cost and timeout", i, t.ID)
		}
		if _, ok := g.Index[t.ID]; ok {
			return nil, fmt.Errorf("duplicate task %q", t.ID)
		}
		g.Index[t.ID] = i
	}
	var queue []int
	for i, t := range p.Tasks {
		seen := make(map[int]bool)
		for _, id := range t.Needs {
			parent, ok := g.Index[id]
			if !ok || seen[parent] {
				return nil, fmt.Errorf("%q: missing or repeated dependency %q", t.ID, id)
			}
			seen[parent] = true
			g.Children[parent] = append(g.Children[parent], i)
			degree[i]++
		}
		if degree[i] == 0 {
			queue = append(queue, i)
		}
	}
	for head := 0; head < len(queue); head++ {
		for _, child := range g.Children[queue[head]] {
			degree[child]--
			if degree[child] == 0 {
				queue = append(queue, child)
			}
		}
	}
	if len(queue) != n {
		var unresolved []string
		for i, d := range degree {
			if d > 0 {
				unresolved = append(unresolved, p.Tasks[i].ID)
			}
		}
		sort.Strings(unresolved)
		return nil, fmt.Errorf("dependency cycle; unresolved: %s", strings.Join(unresolved, ", "))
	}
	for i := n - 1; i >= 0; i-- {
		task := queue[i]
		var longest int64
		for _, child := range g.Children[task] {
			longest = max(longest, g.Priority[child])
		}
		g.Priority[task] = longest + int64(p.Tasks[task].Cost)
	}
	return g, nil
}

// Bind checkpoints to the command definitions and the directory where they run.
func (g *Graph) fingerprint(dir string) string {
	data, _ := json.Marshal(struct {
		Dir string
		Plan Plan
	}{dir, g.Plan})
	return fmt.Sprintf("%x", sha256.Sum256(data))
}
