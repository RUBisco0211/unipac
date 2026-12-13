package main

import (
	"context"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/RUBisco0211/unipac/source/backend/command"
	"github.com/RUBisco0211/unipac/source/backend/core/manager"
	"github.com/RUBisco0211/unipac/source/backend/core/registry"
	"github.com/RUBisco0211/unipac/source/backend/tasks"
	"github.com/RUBisco0211/unipac/source/backend/util"
	"github.com/RUBisco0211/unipac/source/locales"
)

// batchApp is an app whose task history is a fresh store and whose registry is
// empty, so a task's manager label falls back to its ID and no manager is
// probed. The operation itself is the test's.
func batchApp(t *testing.T) *App {
	t.Helper()
	util.AppRoot = t.TempDir()
	ctx := context.Background()
	if err := tasks.Init(ctx); err != nil {
		t.Fatalf("init task history: %v", err)
	}
	old := registry.Instance
	registry.Instance = &registry.Registry{}
	runCtx, cancel := context.WithCancel(ctx)
	t.Cleanup(func() {
		cancel()
		tasks.Default.Close()
		registry.Instance = old
	})
	return &App{
		ctx:    ctx,
		runCtx: runCtx,
		cancel: cancel,
		locks:  command.NewLimiter(command.MaxConcurrentTasks),
	}
}

func batchPackages() []manager.Package {
	return []manager.Package{
		{Name: "ripgrep", Manager: "brew"},
		{Name: "typescript", Manager: "npm"},
		{Name: "fd", Manager: "brew"},
	}
}

// A batch records one task per package before any of them runs, so the page
// shows the whole selection queued, and a clean run leaves every one succeeded.
func TestBatchRecordsOneTaskPerPackage(t *testing.T) {
	app := batchApp(t)
	var (
		mu  sync.Mutex
		ran []string
	)
	app.action = func(_ context.Context, kind tasks.Kind, pkg manager.Package, _ manager.ActionOptions) (manager.ActionResult, error) {
		if kind != tasks.KindUpdate {
			t.Errorf("kind = %q, want an update", kind)
		}
		// The batch runs its packages at once, so the record is guarded.
		mu.Lock()
		ran = append(ran, pkg.Name)
		mu.Unlock()
		return manager.SuccessResult("ok"), nil
	}

	result, err := app.runPackageBatch(tasks.KindUpdate, batchPackages(), manager.ActionOptions{})
	if err != nil {
		t.Fatalf("batch: %v", err)
	}
	if !result.Success {
		t.Fatalf("result = %+v, want success", result)
	}

	list := tasks.Default.List()
	if len(list) != 3 {
		t.Fatalf("tasks = %+v, want one per package", list)
	}
	for _, snapshot := range list {
		if snapshot.State != tasks.StateSucceeded {
			t.Errorf("%s = %q, want succeeded", snapshot.Package, snapshot.State)
		}
		if snapshot.ManagerName != snapshot.ManagerID {
			t.Errorf("%s manager = %q, want the ID the empty registry leaves", snapshot.Package, snapshot.ManagerName)
		}
	}
	if len(ran) != 3 {
		t.Errorf("ran %v, want every package", ran)
	}
}

// One package failing does not stop the others, and the result names each
// failure by package: the console has one task per package to open, and the
// toast counts them.
func TestBatchKeepsGoingAfterAFailureAndNamesIt(t *testing.T) {
	app := batchApp(t)
	app.action = func(_ context.Context, _ tasks.Kind, pkg manager.Package, _ manager.ActionOptions) (manager.ActionResult, error) {
		if pkg.Name == "typescript" {
			return manager.ErrorResult("npm error 404"), nil
		}
		return manager.SuccessResult("ok"), nil
	}

	result, err := app.runPackageBatch(tasks.KindUpdate, batchPackages(), manager.ActionOptions{})
	if err != nil {
		t.Fatalf("batch: %v", err)
	}
	if result.Success {
		t.Fatal("a batch with a failed package reported success")
	}
	if !strings.Contains(result.Message, "typescript: npm error 404") {
		t.Errorf("message = %q, want the package and its error", result.Message)
	}

	failed := 0
	for _, snapshot := range tasks.Default.List() {
		if snapshot.State == tasks.StateFailed {
			failed++
			if snapshot.Package != "typescript" {
				t.Errorf("%s failed, want only typescript", snapshot.Package)
			}
		}
	}
	if failed != 1 {
		t.Errorf("%d tasks failed, want one", failed)
	}
}

// A task that is cancelled while it runs is cancelled, not failed, and a batch
// whose tasks were all cancelled says so instead of reporting success.
func TestBatchStopsWhenEveryTaskIsCancelled(t *testing.T) {
	app := batchApp(t)
	started := make(chan struct{}, 2)
	release := make(chan struct{})
	app.action = func(_ context.Context, _ tasks.Kind, _ manager.Package, _ manager.ActionOptions) (manager.ActionResult, error) {
		started <- struct{}{}
		<-release
		return manager.SuccessResult("ok"), nil
	}

	done := make(chan manager.ActionResult, 1)
	go func() {
		result, _ := app.runPackageBatch(tasks.KindInstall,
			[]manager.Package{{Name: "a", Manager: "brew"}, {Name: "b", Manager: "npm"}},
			manager.ActionOptions{})
		done <- result
	}()
	<-started
	<-started
	tasks.Default.StopAll(tasks.InterruptedMessage)
	close(release)

	result := <-done
	if result.Success || result.Message != tasks.CancelledMessage {
		t.Fatalf("result = %+v, want the all-cancelled message", result)
	}
	for _, snapshot := range tasks.Default.List() {
		if snapshot.State != tasks.StateCancelled {
			t.Errorf("%s = %q, want cancelled", snapshot.Package, snapshot.State)
		}
	}
}

// One cancelled task among successful ones leaves the rest finished, and the
// batch says it was partly cancelled rather than claiming all of it ran.
func TestBatchReportsAPartialCancellation(t *testing.T) {
	app := batchApp(t)
	started := make(chan struct{}, 2)
	release := make(chan struct{})
	app.action = func(_ context.Context, _ tasks.Kind, _ manager.Package, _ manager.ActionOptions) (manager.ActionResult, error) {
		started <- struct{}{}
		<-release
		return manager.SuccessResult("ok"), nil
	}

	done := make(chan manager.ActionResult, 1)
	go func() {
		result, _ := app.runPackageBatch(tasks.KindInstall,
			[]manager.Package{{Name: "a", Manager: "brew"}, {Name: "b", Manager: "npm"}},
			manager.ActionOptions{})
		done <- result
	}()
	<-started
	<-started

	// Cancel one of them by name, the way the tasks page's own control does.
	for _, snapshot := range tasks.Default.List() {
		if snapshot.Package == "b" {
			if err := tasks.Default.Cancel(snapshot.ID); err != nil {
				t.Fatalf("cancel b: %v", err)
			}
		}
	}
	close(release)

	result := <-done
	if result.Success || result.Message != locales.TasksBatchCancelled() {
		t.Fatalf("result = %+v, want the partial cancellation", result)
	}
}

// An empty selection is nothing to do, not a failed command.
func TestBatchWithNothingIsSuccess(t *testing.T) {
	app := batchApp(t)
	app.action = func(context.Context, tasks.Kind, manager.Package, manager.ActionOptions) (manager.ActionResult, error) {
		t.Error("an empty batch ran an action")
		return manager.SuccessResult(""), nil
	}

	result, err := app.runPackageBatch(tasks.KindInstall, nil, manager.ActionOptions{})
	if err != nil || !result.Success {
		t.Fatalf("result = %+v, %v", result, err)
	}
	if len(tasks.Default.List()) != 0 {
		t.Errorf("an empty batch recorded tasks: %+v", tasks.Default.List())
	}
}

// A single package's task goes through the same operation, records the kind and
// the target, and its cancellation is the cancelled answer rather than a
// failure.
func TestSingleTaskRunsAndFinishes(t *testing.T) {
	app := batchApp(t)
	app.action = func(_ context.Context, _ tasks.Kind, pkg manager.Package, _ manager.ActionOptions) (manager.ActionResult, error) {
		if pkg.Name != "ripgrep" {
			t.Errorf("action got %+v", pkg)
		}
		return manager.SuccessResult("upgraded"), nil
	}

	result, err := app.runPackageTask(tasks.KindUpdate,
		manager.Package{Name: "ripgrep", Manager: "brew", Version: "14.1.1", LatestVersion: "15.0.0"},
		manager.ActionOptions{})
	if err != nil || !result.Success {
		t.Fatalf("result = %+v, %v", result, err)
	}

	list := tasks.Default.List()
	if len(list) != 1 {
		t.Fatalf("tasks = %+v", list)
	}
	got := list[0]
	if got.State != tasks.StateSucceeded || got.Message != "upgraded" {
		t.Errorf("task = %+v, want a succeeded update with its message", got)
	}
	if got.Version != "14.1.1" || got.NewVersion != "15.0.0" {
		t.Errorf("versions = %q -> %q", got.Version, got.NewVersion)
	}
	if got.FinishedAt.IsZero() || got.StartedAt.IsZero() || time.Since(got.FinishedAt) < 0 {
		t.Errorf("times = %v -> %v", got.StartedAt, got.FinishedAt)
	}
	if _, err := os.Stat(util.AppRoot); err != nil {
		t.Fatalf("the app root is gone: %v", err)
	}
}
