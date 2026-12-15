# Spec Delta

## MODIFIED Requirements

### Requirement: Export and import

The server SHALL serve `GET /api/export` returning JSON
`{"shortlinks":[…],"groups":[{"name":…,"bookmarks":[…]}],"todos":[{"title":…,"due_date":…,"priority":…,"done":…}]}`.
It SHALL accept `POST /api/import` with the same JSON shape and replace ALL
short links, groups and bookmarks with the imported data in a single
transaction. Todos are replaced only when the JSON carries a `todos` key:
a present key (even an empty array) replaces the stored todos in the same
transaction; an absent (or null) `todos` key leaves the stored todos
untouched, so exports from before todos existed keep working. Every
imported todo SHALL satisfy the todo validation rules (title 1–100
characters, priority high/medium/low, optional `YYYY-MM-DD` due date); a
todo failing validation SHALL reject the whole import the same way an
invalid link entry does, leaving all previous data untouched. The UI SHALL
ask for confirmation before importing.

#### Scenario: export then import round trip

- **WHEN** a client exports the current data (including todos) and imports
  it back into a replaced (empty or different) database
- **THEN** the exported and re-exported data are identical

#### Scenario: invalid import is rejected atomically

- **WHEN** `POST /api/import` receives JSON containing an entry that fails
  validation — a link entry with a bad URL or title, or a todo with an
  unknown priority, a malformed due date or an out-of-range title
- **THEN** the import fails with an error and the previous data, todos
  included, is untouched

#### Scenario: import with a todos key replaces todos

- **WHEN** `POST /api/import` receives valid JSON whose `todos` key holds
  an array differing from the stored todos (including an empty array)
- **THEN** the stored todos are replaced by the imported ones in the same
  transaction that replaces the links and bookmarks; an empty array clears
  them

#### Scenario: import without a todos key leaves todos untouched

- **WHEN** `POST /api/import` receives valid JSON with no `todos` key (an
  export from a version without todos)
- **THEN** the links and bookmarks are replaced and the stored todos are
  left exactly as they were
