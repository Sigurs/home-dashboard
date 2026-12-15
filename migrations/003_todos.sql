-- 003_todos.sql: the todos panel (owner request) — todos with an optional
-- due date, a priority and a done flag. position carries the manual
-- drag order, the same column the links tables use.

CREATE TABLE todos (
	id bigserial PRIMARY KEY,
	title text NOT NULL,
	due_date date,
	priority text NOT NULL DEFAULT 'medium'
		CHECK (priority IN ('high', 'medium', 'low')),
	done bool NOT NULL DEFAULT false,
	position int NOT NULL
);
