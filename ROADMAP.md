# Roadmap

This file tracks planned work for the self-hosted Prusa Connect fork.

---

## Planned

### Printer detail page — richer UI layout

**Goal:** Make the printer detail page look and feel like the official Prusa Connect cloud dashboard.

The official dashboard has significantly more information density than the current local instance:

- **Header bar** — nozzle temperature, bed temperature and speed dropdowns inline at the top of the page, so they are always visible and actionable without navigating to the Controls tab.
- **Latest file uploads** — a panel showing recently uploaded G-code files with thumbnails, estimated print time, material, layer height, date and size; each with a one-click Print button.
- **Print history** — a list of past jobs with thumbnails, status badge (FINISHED / STOPPED), printer model, material, layer height, print-end time, size, nozzle diameter and support-material flag; Reprint and Remove actions per entry.
- **Events log** — a timestamped feed of printer state changes at the bottom of the dashboard.

**Scope:**
- New Svelte components for each panel.
- Data plumbing: the temperature/speed header controls need the G-code verbs added in `examples/adapters/prusalink` (already implemented); the file and history panels need the storage and job-history APIs wired into the printer detail page.
- The layout restructure likely touches the existing Now tab and may introduce a new default view rather than the tabbed layout.

**Reference:** screenshots of the official `connect.prusa3d.com` printer detail page (MK3S 1, Dashboard view).

---
