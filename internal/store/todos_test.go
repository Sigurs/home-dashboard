package store

import (
	"context"
	"encoding/json"
	"errors"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"
)

// Database tests for the todos table and the todo half of export/import.
// Same pattern as the rest of this package: a throwaway database per test,
// skipped without DATABASE_URL (run via ./build.sh test).

func newTodoDB(t *testing.T) (context.Context, *pgxpool.Pool) {
	t.Helper()
	ctx := context.Background()
	dbURL := newDatabase(t, ctx, testDatabaseURL(t))
	pool, err := Connect(ctx, dbURL)
	if err != nil {
		t.Fatalf("Connect: %v", err)
	}
	t.Cleanup(pool.Close)
	if err := Migrate(ctx, pool); err != nil {
		t.Fatalf("Migrate: %v", err)
	}
	return ctx, pool
}

func TestTodoCRUDAndValidation(t *testing.T) {
	ctx, pool := newTodoDB(t)

	// Create appends at the end of the list.
	first, err := CreateTodo(ctx, pool, "Buy milk", "high", "2030-01-15")
	if err != nil {
		t.Fatalf("CreateTodo: %v", err)
	}
	if first.Position != 0 || first.Priority != "high" || first.Done {
		t.Errorf("first todo = %+v, want position 0, high, not done", first)
	}
	if first.DueDate == nil || first.DueDate.Format("2006-01-02") != "2030-01-15" {
		t.Errorf("first todo due date = %v, want 2030-01-15", first.DueDate)
	}
	second, err := CreateTodo(ctx, pool, "Walk the dog", "", "")
	if err != nil {
		t.Fatalf("CreateTodo: %v", err)
	}
	if second.Position != 1 {
		t.Errorf("second todo position = %d, want 1 (append)", second.Position)
	}
	if second.Priority != "medium" {
		t.Errorf("empty priority = %q, want the medium default", second.Priority)
	}
	if second.DueDate != nil {
		t.Errorf("todo without a due date = %v, want nil", second.DueDate)
	}

	// Update changes title/priority/due date but not the done state or
	// position.
	if err := SetTodoDone(ctx, pool, first.ID, true); err != nil {
		t.Fatalf("SetTodoDone: %v", err)
	}
	if err := UpdateTodo(ctx, pool, first.ID, "Buy oat milk", "low", ""); err != nil {
		t.Fatalf("UpdateTodo: %v", err)
	}
	todos, err := ListTodos(ctx, pool)
	if err != nil {
		t.Fatalf("ListTodos: %v", err)
	}
	if len(todos) != 2 {
		t.Fatalf("ListTodos returned %d todos, want 2", len(todos))
	}
	if todos[0].Title != "Buy oat milk" || todos[0].Priority != "low" ||
		todos[0].DueDate != nil || !todos[0].Done || todos[0].Position != 0 {
		t.Errorf("updated todo = %+v", todos[0])
	}

	// The done toggle sets an explicit target both ways.
	if err := SetTodoDone(ctx, pool, first.ID, false); err != nil {
		t.Fatalf("SetTodoDone: %v", err)
	}
	todos, _ = ListTodos(ctx, pool)
	if todos[0].Done {
		t.Error("todo still done after SetTodoDone(false)")
	}

	// Delete removes the row.
	if err := DeleteTodo(ctx, pool, second.ID); err != nil {
		t.Fatalf("DeleteTodo: %v", err)
	}
	todos, _ = ListTodos(ctx, pool)
	if len(todos) != 1 {
		t.Errorf("after delete: %d todos, want 1", len(todos))
	}

	// Validation: every bad input is an ErrInvalidEntry and writes nothing.
	long := string(make([]rune, 101))
	bad := []struct{ title, priority, due string }{
		{"", "high", ""},
		{"   ", "high", ""},
		{long, "high", ""},
		{"Good", "urgent", ""},
		{"Good", "high", "not-a-date"},
		{"Good", "high", "2030-13-45"},
	}
	for i, b := range bad {
		if _, err := CreateTodo(ctx, pool, b.title, b.priority, b.due); !errors.Is(err, ErrInvalidEntry) {
			t.Errorf("bad case %d (%q): CreateTodo = %v, want ErrInvalidEntry", i, b.title, err)
		}
	}
	// The validator itself rejects an empty priority (create defaults it
	// to medium before validating, so this path needs the direct call).
	if err := validateTodo("Good", "", ""); !errors.Is(err, ErrInvalidEntry) {
		t.Errorf("validateTodo with empty priority = %v, want ErrInvalidEntry", err)
	}
	todos, _ = ListTodos(ctx, pool)
	if len(todos) != 1 {
		t.Errorf("validation wrote rows: %d todos, want 1", len(todos))
	}
}

func TestTodoReorder(t *testing.T) {
	ctx, pool := newTodoDB(t)

	a, _ := CreateTodo(ctx, pool, "A", "high", "")
	b, _ := CreateTodo(ctx, pool, "B", "medium", "")
	c, _ := CreateTodo(ctx, pool, "C", "low", "")

	// Reorder renumbers positions from the given ids, starting at 0.
	if err := ReorderTodos(ctx, pool, []int64{c.ID, a.ID, b.ID}); err != nil {
		t.Fatalf("ReorderTodos: %v", err)
	}
	todos, _ := ListTodos(ctx, pool)
	if len(todos) != 3 || todos[0].Title != "C" || todos[1].Title != "A" || todos[2].Title != "B" {
		t.Errorf("after reorder: %+v, want C, A, B", todos)
	}
	for i, td := range todos {
		if td.Position != i {
			t.Errorf("todo %q position = %d, want %d", td.Title, td.Position, i)
		}
	}

	// A reorder naming an unknown id changes nothing (atomic).
	if err := ReorderTodos(ctx, pool, []int64{a.ID, 99999}); !errors.Is(err, ErrInvalidEntry) {
		t.Fatalf("ReorderTodos with unknown id = %v, want ErrInvalidEntry", err)
	}
	todos2, _ := ListTodos(ctx, pool)
	if len(todos2) != 3 || todos2[0].Title != "C" {
		t.Errorf("failed reorder changed data: %+v", todos2)
	}
}

func TestTodoExportImport(t *testing.T) {
	ctx, pool := newTodoDB(t)

	// Empty database: the export always carries the todos key, empty.
	data, err := Export(ctx, pool)
	if err != nil {
		t.Fatalf("Export: %v", err)
	}
	if data.Todos == nil {
		t.Fatal("export has no todos pointer")
	}
	if len(*data.Todos) != 0 {
		t.Errorf("empty database exported %d todos, want 0", len(*data.Todos))
	}

	// With todos: the shape carries title/due date/priority/done.
	if _, err := CreateTodo(ctx, pool, "Buy milk", "high", "2030-01-15"); err != nil {
		t.Fatal(err)
	}
	done, err := CreateTodo(ctx, pool, "Old chore", "low", "")
	if err != nil {
		t.Fatal(err)
	}
	if err := SetTodoDone(ctx, pool, done.ID, true); err != nil {
		t.Fatal(err)
	}
	data, err = Export(ctx, pool)
	if err != nil {
		t.Fatalf("Export: %v", err)
	}
	if len(*data.Todos) != 2 {
		t.Fatalf("export has %d todos, want 2", len(*data.Todos))
	}
	if et := (*data.Todos)[0]; et.Title != "Buy milk" || et.DueDate != "2030-01-15" ||
		et.Priority != "high" || et.Done {
		t.Errorf("exported todo = %+v", et)
	}
	if et := (*data.Todos)[1]; et.DueDate != "" || !et.Done {
		t.Errorf("exported todo without due date = %+v", et)
	}

	// Round trip: wipe, import the export back, re-export — identical.
	if _, err := pool.Exec(ctx, `DELETE FROM todos`); err != nil {
		t.Fatal(err)
	}
	if err := Import(ctx, pool, data); err != nil {
		t.Fatalf("Import: %v", err)
	}
	again, err := Export(ctx, pool)
	if err != nil {
		t.Fatalf("re-Export: %v", err)
	}
	firstJSON, _ := json.Marshal(data)
	secondJSON, _ := json.Marshal(again)
	if string(firstJSON) != string(secondJSON) {
		t.Errorf("round trip changed data:\n%s\n%s", firstJSON, secondJSON)
	}

	// An import JSON without the todos key (a pre-todos export) replaces
	// the links but leaves the stored todos untouched.
	if _, err := CreateShortLink(ctx, pool, "Placeholder", "https://placeholder.example.com", ""); err != nil {
		t.Fatal(err)
	}
	legacy, err := DecodeExport([]byte(`{"shortlinks":[{"title":"Legacy","url":"https://legacy.example.com"}],"groups":[]}`))
	if err != nil {
		t.Fatal(err)
	}
	if legacy.Todos != nil {
		t.Fatal("legacy JSON decoded a non-nil todos pointer")
	}
	if err := Import(ctx, pool, legacy); err != nil {
		t.Fatalf("legacy Import: %v", err)
	}
	todos, _ := ListTodos(ctx, pool)
	if len(todos) != 2 {
		t.Errorf("legacy import touched todos: %d, want 2", len(todos))
	}
	links, _ := ListShortLinks(ctx, pool)
	if len(links) != 1 || links[0].Title != "Legacy" {
		t.Errorf("legacy import did not replace links: %+v", links)
	}

	// An empty todos array clears them.
	cleared, err := DecodeExport([]byte(`{"shortlinks":[],"groups":[],"todos":[]}`))
	if err != nil {
		t.Fatal(err)
	}
	if cleared.Todos == nil || len(*cleared.Todos) != 0 {
		t.Fatal("empty todos array did not decode to an empty list")
	}
	if err := Import(ctx, pool, cleared); err != nil {
		t.Fatalf("clearing Import: %v", err)
	}
	todos, _ = ListTodos(ctx, pool)
	if len(todos) != 0 {
		t.Errorf("empty todos array did not clear: %d left", len(todos))
	}

	// An invalid todo rejects the whole import, atomically: the previous
	// data (links and todos alike) is untouched.
	if _, err := CreateTodo(ctx, pool, "Keep me", "medium", ""); err != nil {
		t.Fatal(err)
	}
	if _, err := CreateShortLink(ctx, pool, "Keep link", "https://keep.example.com", ""); err != nil {
		t.Fatal(err)
	}
	badImport, err := DecodeExport([]byte(
		`{"shortlinks":[],"groups":[],"todos":[{"title":"Bad","priority":"urgent","done":false}]}`))
	if err != nil {
		t.Fatal(err)
	}
	if err := Import(ctx, pool, badImport); !errors.Is(err, ErrInvalidEntry) {
		t.Fatalf("invalid todo import = %v, want ErrInvalidEntry", err)
	}
	todos, _ = ListTodos(ctx, pool)
	if len(todos) != 1 || todos[0].Title != "Keep me" {
		t.Errorf("invalid import changed todos: %+v", todos)
	}
	links, _ = ListShortLinks(ctx, pool)
	if len(links) != 1 || links[0].Title != "Keep link" {
		t.Errorf("invalid import changed links: %+v", links)
	}

	// A malformed due date is rejected the same way.
	badDate, err := DecodeExport([]byte(
		`{"shortlinks":[],"groups":[],"todos":[{"title":"Bad","priority":"high","due_date":"yesterday","done":false}]}`))
	if err != nil {
		t.Fatal(err)
	}
	if err := Import(ctx, pool, badDate); !errors.Is(err, ErrInvalidEntry) {
		t.Fatalf("bad due date import = %v, want ErrInvalidEntry", err)
	}
}
