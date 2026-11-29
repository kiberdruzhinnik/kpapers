# Tasks

## 1. Year-first Search Setup and Schedule

- [x] 1.1 Align the SearchManagement form with the approved Year → available Feed → Search term order; keep the current feed selectable during edits and update the unit test to verify order, year-dependent feed options, validation, and the unchanged create payload by running `npm --prefix web test -- SearchManagement.test.tsx`.
- [x] 1.2 Refine the global discovery schedule card while retaining its shared scope, seconds unit, and 60-to-604800-second validation; update schedule assertions and verify save, range errors, and failed-save feedback with `npm --prefix web test -- SearchManagement.test.tsx`.

## 2. Monthly Results Table

- [x] 2.1 Replace month cards with a semantic table rendering all 12 API month rows, discovered links and empty states, cloud-folder status, and month-specific manual URL controls; update component tests for row content and manual URL save/update/remove behavior, then verify with `npm --prefix web test -- SearchManagement.test.tsx`.

## 3. Responsive and Initial-Viewport Review

- [x] 3.1 Extend the existing Playwright browser coverage for `/manage/searches` to verify the selected-search summary and monthly table heading are visible before scrolling at 1440x900, and verify all table controls remain reachable without page-level horizontal overflow at narrow viewports; run the targeted browser spec and `npm --prefix web run build`.
