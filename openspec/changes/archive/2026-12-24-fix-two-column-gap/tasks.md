# Tasks

## 1. Independent columns

- [x] 1.1 In `internal/links/links_test.go`, next to `TestIndexTodosWrappedWithBookmarks`, add a test that the page has `<div class="right-col">` followed by checks, electricity, internet and devices, then the wrapper's closing tag, then wifi; verify it fails on the current template
- [x] 1.2 In `web/templates/index.html` add the `.right-col` wrapper and move the wifi section after it, as in design.md, and correct the comment above the router panels; verify the test from 1.1 and the existing template tests pass
- [x] 1.3 In `web/static/app.css` add the `.right-col` rules, the new areas and rows for 801-1100 px and the `order` for up to 800 px, as in design.md; verify each area named in a grid has an element and the reverse
- [x] 1.4 Add a short entry to `NOTES.md` under "Decisions": the report, the cause, the wrapper and the source-order trade-off; verify it contains no time of day

## 2. Integration checks

- [x] 2.1 Run `./build.sh lint` and `./build.sh test`; verify both exit 0
- [x] 2.2 Start a temporary stack with podman-compose under its own project name (`-p`), from a copy of `compose.yaml` outside the repository that publishes no host port 8080 and uses its own image tags. Do not use `./build.sh up` or `smoke`, and do not touch the owner's deployment (`home-dashboard-deploy`, port 8080). Verify the page answers from a container in the stack's network
- [x] 2.3 In Chromium in a container, measure the panels at 1440 px, 1080x1920, 1000 px and 400 px, with a left column shorter and longer than the right one; verify every scenario of the `dashboard-server` delta, and that 1440 and 400 px have the same panel positions as before the change
- [x] 2.4 At 1440, 1080 and 1000 px open the wifi client list, then the new devices list; verify no other panel changes its size or position. Then remove only the temporary stack and its volumes
- [x] 2.5 Run `openspec validate fix-two-column-gap --strict`; verify it reports the change as valid

## Workflow follow-up

- Archive the change after review and sync the delta into the main spec.
