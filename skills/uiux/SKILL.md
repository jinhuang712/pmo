---
name: uiux
description: Workflow for modeling User Stories, layered connected UI/UX Screens, and lightweight role-tagged Prototypes in a pmo-managed repository. Read when planning, designing, prototyping, or verifying UI screens, user flows, or visual options in a project with project.pmo.
---

# UI/UX, User Stories, and Prototypes in pmo

Keep user stories, interface structure, and visual prototypes connected inside `pmo` without turning prototypes into unattached scratch folders, hodgepodge blobs, or singleton HTML files.

## 1. Model User Stories (`story`)

- Create user journeys with `pmo add story "<title>"` (works in both UI and non-UI repos; lives under root or a `module`, supports status lifecycle and optional `STORIES.md` via `pmo docs --write STORIES.md`).
- Connect stories to what they exercise: `pmo link <story> covers <screen|feature|objective> [step=<rank>]`.
- Use `step=<rank>` (`a`, `b`, `c`, or numeric-letter ranks like `a1`, `a2`) to order the screens a story traverses; the dashboard `UI/UX` rail and story inspector render these steps sequentially.
- Keep `story` work plannable in checkpoints (`pmo plan <story> --in <checkpoint>`) and gateable with `must-pass` evals or tasksets.

## 2. Model Layered & Connected Screens (`screen`)

- Create screens and sub-surfaces with `pmo add screen "<title>"`:
  - Top-level pages/views: `--class screen` (default when omitted). Tag primary entry points with `--tag entry`.
  - Use `--in <top-level-screen>` and `--class part | menu | state` for a sub-surface. Screens have **two levels in total**. Only a top-level screen can have children.
- Connect screens and flows explicitly instead of dumping routing logic into prose:
  - Navigation: `pmo link <from-screen> leads-to <to-screen> [trigger=<one-word-action>]` (e.g., `trigger=save`, `trigger=open-menu`).
  - Shared/reused components: `pmo link <part-or-menu> used-in <host-screen>`.
  - Product tracing: `pmo link <screen> draws <feature|story>`.
- Once at least one screen in a module (or root) uses `leads-to`, `pmo check` quietly reminds about any open top-level screen in that scope with no incoming `leads-to` link unless it is tagged `entry`.

## 3. Attach Lightweight Role-Tagged Prototypes & Project Settings

- Never leave prototypes orphaned in scratch folders or combined into a giant standalone app. Keep prototypes as real HTML/image files under the repo and attach them directly onto the `screen` items they represent:
  - Exploration variants (e.g., tried A/B/C options): `pmo attach <screen> <file> --role exploration`
  - Chosen/interactive prototype: `pmo attach <screen> <file> --role prototype`
  - Shipped/captured built visual: `pmo attach <screen> <file> --role built`
- Role tags are repeatable across multiple files per screen (not singletons): gallery thumbnails prefer `built`, then `prototype`, then other visuals, while the screen inspector groups attachments into Built / Prototype / Exploration slots and links attached `.html` files to open directly in a new tab.
- Configure shared styling references and prototype scanning per repository with `pmo uiux`:
  - Shared design tokens / CSS / styleguide (repeatable): `pmo uiux --base <file>` (checked for missing files by `pmo check`).
  - Prototype folder for coverage reminders: `pmo uiux --prototype-dir <dir>` (reminds on any unattached `.html`/`.htm` files inside, skipping `assets/`, `index.html`, and configured `--base` files).

## 4. Optional 3-Option Visual Design Craft

When a visual direction or layout is in doubt before production UI code is written (or when required by a project's `design` rules / `taskset`):

1. Produce **3 distinct visual options (A / B / C)** side by side covering realistic domain data (never lorem ipsum), Light/Dark support matching the target platform tokens, key edge/empty/error states, and real screen flow transitions.
2. Let the owner compare visually (give the paths of local HTML previews, and open them in a browser only when the owner asks) and pick or remix an option.
3. Archive the outcome in `pmo`: attach the chosen prototype (`--role prototype`) and comparative options (`--role exploration`) to the `screen`, record the verdict table (what was tried + owner's verdict per option) in the `screen` body, capture key trade-offs as `decision` / `design` items, and advance status from `idea` -> `specced` once an option is chosen.

## 5. Communicate Simply

- Talk to people in plain language and item titles only — never expose internal IDs, transient numbers, raw CLI commands, or `project.pmo` in conversation.
