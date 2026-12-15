// Todo queries (owner request: the todos panel). Same pattern as the rest
// of this package: plain functions over a *pgxpool.Pool, no repository
// struct. The position column carries the manual drag order, exactly like
// the links tables.
package store

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

// Todo is one entry of the todos panel.
type Todo struct {
	ID       int64      `json:"id"`
	Title    string     `json:"title"`
	DueDate  *time.Time `json:"due_date,omitempty"`
	Priority string     `json:"priority"`
	Done     bool       `json:"done"`
	Position int        `json:"position"`
}

// TodoPriorities are the only accepted priority values (checked in the
// database and here, so no path can write a bad row).
var todoPriorities = map[string]bool{"high": true, "medium": true, "low": true}

// validateTodo enforces the todo entry rules: the title is 1–100 runes
// (counted after trimming, the same rule as ValidateEntry), the priority is
// high/medium/low, and the due date — when set — parses as a YYYY-MM-DD
// calendar date. Failures wrap ErrInvalidEntry so handlers answer 4xx.
func validateTodo(title, priority, dueDate string) error {
	if n := len([]rune(strings.TrimSpace(title))); n < 1 || n > 100 {
		return fmt.Errorf("%w: title must be 1-100 characters, got %d", ErrInvalidEntry, n)
	}
	if !todoPriorities[priority] {
		return fmt.Errorf("%w: priority must be high, medium or low, got %q", ErrInvalidEntry, priority)
	}
	if dueDate != "" {
		if _, err := time.Parse("2006-01-02", dueDate); err != nil {
			return fmt.Errorf("%w: due date %q: must be a YYYY-MM-DD date", ErrInvalidEntry, dueDate)
		}
	}
	return nil
}

// parseDueDate turns a validated YYYY-MM-DD string (or "") into the date
// value for the row. Callers validate first (validateTodo); a parse error
// here would be a programming bug, so it is reported, not swallowed.
func parseDueDate(dueDate string) (*time.Time, error) {
	if dueDate == "" {
		return nil, nil
	}
	t, err := time.Parse("2006-01-02", dueDate)
	if err != nil {
		return nil, fmt.Errorf("parse due date %q: %w", dueDate, err)
	}
	return &t, nil
}

// ListTodos returns all todos in manual order (the display order; the
// template splits them into the not-done and done lists).
func ListTodos(ctx context.Context, pool *pgxpool.Pool) ([]Todo, error) {
	rows, err := pool.Query(ctx,
		`SELECT id, title, due_date, priority, done, position FROM todos ORDER BY position, id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Todo
	for rows.Next() {
		var td Todo
		if err := rows.Scan(&td.ID, &td.Title, &td.DueDate, &td.Priority, &td.Done, &td.Position); err != nil {
			return nil, err
		}
		out = append(out, td)
	}
	return out, rows.Err()
}

// CreateTodo inserts a todo at the end of the list and returns its new row.
func CreateTodo(ctx context.Context, pool *pgxpool.Pool, title, priority, dueDate string) (Todo, error) {
	title = strings.TrimSpace(title)
	priority = strings.TrimSpace(priority)
	if priority == "" {
		priority = "medium"
	}
	if err := validateTodo(title, priority, dueDate); err != nil {
		return Todo{}, err
	}
	due, err := parseDueDate(dueDate)
	if err != nil {
		return Todo{}, err
	}
	var td Todo
	err = pool.QueryRow(ctx, `
		INSERT INTO todos (title, due_date, priority, position)
		VALUES ($1, $2, $3,
		        (SELECT COALESCE(MAX(position), -1) + 1 FROM todos))
		RETURNING id, title, due_date, priority, done, position`,
		title, due, priority,
	).Scan(&td.ID, &td.Title, &td.DueDate, &td.Priority, &td.Done, &td.Position)
	return td, err
}

// UpdateTodo changes title/due date/priority of one todo. The done state
// is not touched here — the done toggle has its own route.
func UpdateTodo(ctx context.Context, pool *pgxpool.Pool, id int64, title, priority, dueDate string) error {
	title = strings.TrimSpace(title)
	priority = strings.TrimSpace(priority)
	if priority == "" {
		priority = "medium"
	}
	if err := validateTodo(title, priority, dueDate); err != nil {
		return err
	}
	due, err := parseDueDate(dueDate)
	if err != nil {
		return err
	}
	_, err = pool.Exec(ctx, `
		UPDATE todos SET title = $1, due_date = $2, priority = $3 WHERE id = $4`,
		title, due, priority, id)
	return err
}

// DeleteTodo removes one todo.
func DeleteTodo(ctx context.Context, pool *pgxpool.Pool, id int64) error {
	_, err := pool.Exec(ctx, `DELETE FROM todos WHERE id = $1`, id)
	return err
}

// SetTodoDone sets the done state of one todo to an explicit value (the
// toggle form carries the target, so there is no read-modify-write race).
func SetTodoDone(ctx context.Context, pool *pgxpool.Pool, id int64, done bool) error {
	_, err := pool.Exec(ctx, `UPDATE todos SET done = $1 WHERE id = $2`, done, id)
	return err
}

// ReorderTodos rewrites position from the given id order, in one
// transaction: either the whole order lands or nothing changes (the shared
// reorder machinery from the links tables).
func ReorderTodos(ctx context.Context, pool *pgxpool.Pool, ids []int64) error {
	return reorder(ctx, pool, "todos", ids, 0)
}
