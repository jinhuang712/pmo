---
name: dashboard
description: Write the pmo dashboard and give its path, the page that shows a project's roadmap, features, tasks, issues, decisions, design rules, screens and docs to a person. Use when the user types /pmo:dashboard, /dashboard or /pmo-dashboard, says "open the pmo dashboard" or "打开 pmo dashboard", or asks to see the project's roadmap or board as a page.
argument-hint: "[the ID of an item to open]"
---

# The pmo dashboard

1. Write the page. The command prints its path:

   ```
   pmo dashboard
   ```

2. Give the user the path. With an ID as the argument, give the URL `file://<path>#id=<id>`. Do not open the page yourself: the user may be at work in another window, and a browser that opens unasked takes the screen from them. Open it only when the user asks for that in so many words, with `open <path>` on macOS or `xdg-open <path>` on Linux. When the user follows from another device, send the file with the tool that sends files to the user.

From then on every `pmo` command keeps the page up to date, and the open page loads itself again. After a merge or a landing in git, run `pmo check` in the checkout whose page the user reads, so that the page follows. A copy that was sent stays as it was.

When there is no `project.pmo` in this repository or above it, there is no dashboard.
