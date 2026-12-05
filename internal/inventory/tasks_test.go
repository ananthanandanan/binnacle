package inventory

import (
	"reflect"
	"testing"
	"time"

	"github.com/ananthanandanan/binnacle/internal/logs"
)

func TestSortTasks(t *testing.T) {
	at := func(m int) time.Time { return time.Date(2026, 1, 1, 12, m, 0, 0, time.UTC) }
	in := []Task{
		{ID: "old-run", Status: "RUNNING", Started: at(1)},
		{ID: "stop-old", Status: "STOPPED", Stopped: at(2)},
		{ID: "new-run", Status: "PENDING", Started: at(5)},
		{ID: "stop-new", Status: "STOPPED", Stopped: at(9)},
	}
	var got []string
	for _, tk := range SortTasks(in) {
		got = append(got, tk.ID)
	}
	want := []string{"new-run", "old-run", "stop-new", "stop-old"}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got %v, want %v", got, want)
	}

	var many []Task
	for i := range maxStopped + 5 {
		many = append(many, Task{Status: "STOPPED", Stopped: at(i)})
	}
	if n := len(SortTasks(many)); n != maxStopped {
		t.Errorf("kept %d stopped tasks, want %d", n, maxStopped)
	}
}

func TestTaskLogs(t *testing.T) {
	in := []logs.Source{
		{Group: "/ecs/ledger-api", StreamPrefix: "ecs/app/", Container: "app"},
		{Group: "/firelens", StreamPrefix: "fluent-", Container: "app"},
		{Group: "/aws/apprunner/x"},
	}
	got := TaskLogs(in, "1a2b3c")
	want := []logs.Source{{Group: "/ecs/ledger-api", StreamPrefix: "ecs/app/1a2b3c", Container: "app"}}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got %+v, want %+v", got, want)
	}
}
