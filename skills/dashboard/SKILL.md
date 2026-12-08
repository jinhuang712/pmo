---
name: dashboard
description: Open the pmo dashboard, the page that shows a project's roadmap, features, tasks, issues, decisions, design rules, screens and docs to a person. Use when the user types /pmo:dashboard, says "open the pmo dashboard" or "打开 pmo dashboard", or asks to see the project's roadmap or board as a page.
argument-hint: "[the ID of an item to open]"
---

# Open the pmo dashboard

1. Write the page. The command prints its path:

   ```
   pmo dashboard
   ```

2. Show it to the user. They asked for it to be opened, so open it:

   - The user sits at this machine: `open <path>` on macOS, `xdg-open <path>` on Linux. With an ID as the argument, open the URL `file://<path>#id=<id>`.
   - The user follows from another device, or the machine has no screen: send the file with the tool that sends files to the user, or give its path.

3. Say in one line that it is open, and when it was written. The page shows the moment it was written, and the user cannot refresh it, so write it again after you change the store.

When there is no `project.pmo` in this repository or above it, say so, and offer to start one. Run `pmo init` only after a yes.
