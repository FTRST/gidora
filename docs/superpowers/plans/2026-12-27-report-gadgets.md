# Reports on dashboards implementation plan

[Design](../../designs/r6-report-gadgets.md)

- [ ] Test and add gidora:status-history in internal/server/report_gadgets_test.go,
  internal/dashboards/gadgets.go and web/mock/dashboards.ts. A reader can see
  supplied IDs but cannot write or read a private project's history.
- [ ] In web/src/dashboards/settings.ts and settings.test.ts round-trip only
  relevant config keys. Connect GadgetDialog.vue and ReportSettings.vue to
  board, sprint, status and filter choices. Check missing IDs and defaults.
- [ ] In web/src/boards extract boards.ts from BoardPage.vue and BurndownChart.vue
  from SprintReportPage.vue. Share reads in progress.ts and supply data to
  VelocityReport.vue, StatusReport.vue and FilterReport.vue.
- [ ] In web/src/dashboards use reports.ts, content.ts, GadgetView.vue and
  ReportView.vue for reader checks, empty states and matching links. In
  DashboardView.vue and queue.ts limit work and share reads. Test queue.ts
  in queue.test.ts with controlled promises.
- [ ] In web/e2e/report-gadgets.spec.ts check settings, sharing, refresh, links,
  tables and accessibility. Adjust dashboards.spec.ts for deferred reads.
  Update web/src/locales/{en,de,fr,pt-BR,he}.json, docs/compat/decisions.md,
  docs/known-gaps.md and CHANGELOG.md. Run formatting, vet, builds and web checks.

## Review Focus

- A copied dashboard with an inaccessible filter or archived project.
- A sprint from another project, an empty sprint and a new active sprint.
- Two charts with different display choices but identical data.
- Returning to a hidden tab, late answers and retries after a failed read.
- Long names and a table at 320 pixels in Hebrew.
