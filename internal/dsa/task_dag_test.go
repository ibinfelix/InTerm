package dsa

import (
	"errors"
	"reflect"
	"testing"
)

func TestTaskDAGDiamondAndExecutionLevels(t *testing.T) {
	dag := NewTaskDAG()
	err := dag.LoadTasks([]TaskNode{
		{Label: "clean", Command: "rm -rf dist"},
		{Label: "lint", Command: "eslint .", DependsOn: []string{"clean"}},
		{Label: "compile", Command: "tsc", DependsOn: []string{"clean"}},
		{Label: "package", Command: "vite build", DependsOn: []string{"lint", "compile"}, DependsOrder: "parallel"},
		{Label: "unrelated", Command: "echo hi"},
	})
	if err != nil {
		t.Fatalf("LoadTasks failed: %v", err)
	}

	order, err := dag.TopologicalSort()
	if err != nil {
		t.Fatalf("TopologicalSort failed: %v", err)
	}
	if len(order) != 5 {
		t.Fatalf("expected 5 tasks in sort order, got %v", order)
	}

	// Verify prerequisites always precede dependents
	pos := make(map[string]int, len(order))
	for i, lbl := range order {
		pos[lbl] = i
	}
	if !(pos["clean"] < pos["lint"] && pos["clean"] < pos["compile"] && pos["lint"] < pos["package"] && pos["compile"] < pos["package"]) {
		t.Fatalf("invalid topological ordering: %v", order)
	}

	// Subgraph ExecutionLevels for "package" should exclude "unrelated" and group lint+compile into wave 1
	levels, err := dag.ExecutionLevels("package")
	if err != nil {
		t.Fatalf("ExecutionLevels failed: %v", err)
	}
	wantLevels := [][]string{
		{"clean"},
		{"compile", "lint"},
		{"package"},
	}
	if !reflect.DeepEqual(levels, wantLevels) {
		t.Fatalf("ExecutionLevels got %v want %v", levels, wantLevels)
	}

	stats := dag.Stats()
	if stats.TaskCount != 5 || stats.EdgeCount != 4 || stats.CycleStatus != CycleStatusOK || stats.TotalCycleChecks < 2 {
		t.Fatalf("unexpected DAG stats: %+v", stats)
	}
}

func TestTaskDAGCycleDetection(t *testing.T) {
	dag := NewTaskDAG()
	err := dag.LoadTasks([]TaskNode{
		{Label: "build", DependsOn: []string{"test"}},
		{Label: "test", DependsOn: []string{"lint"}},
		{Label: "lint", DependsOn: []string{"build"}},
	})
	if err == nil {
		t.Fatal("expected cycle error from LoadTasks, got nil")
	}

	var cycleErr *CycleError
	if !errors.As(err, &cycleErr) {
		t.Fatalf("expected *CycleError, got %T: %v", err, err)
	}
	if len(cycleErr.Cycle) < 4 || cycleErr.Cycle[0] != cycleErr.Cycle[len(cycleErr.Cycle)-1] {
		t.Fatalf("expected closed cycle path, got %v", cycleErr.Cycle)
	}

	stats := dag.Stats()
	if stats.CycleStatus != CycleStatusDetected || len(stats.CyclePath) < 4 {
		t.Fatalf("expected CycleStatusDetected with path, got %+v", stats)
	}

	// Self-loop detection
	selfDAG := NewTaskDAG()
	_ = selfDAG.AddTask(TaskNode{Label: "self"})
	_ = selfDAG.AddDependency("self", "self")
	if _, err := selfDAG.TopologicalSort(); err == nil {
		t.Fatal("expected self-loop cycle error")
	}
}

func TestTaskDAGMissingDependencyError(t *testing.T) {
	dag := NewTaskDAG()
	err := dag.LoadTasks([]TaskNode{
		{Label: "build", DependsOn: []string{"does-not-exist"}},
	})
	if !errors.Is(err, ErrTaskNotFound) {
		t.Fatalf("expected ErrTaskNotFound, got %v", err)
	}
}
