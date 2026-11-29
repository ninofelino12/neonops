# NeonOps - Tasks
# Update this file as work progresses

## Done
- [x] Project structure created
- [x] Go module with pgx dependency
- [x] .env.example with configuration
- [x] Backend: livez, healthz, overview, schemas, tables, table metadata
- [x] Backend: rows CRUD, export CSV, query console
- [x] Frontend: sidebar, header, overview, table browser
- [x] Frontend: row editor modal, query console, CSV export
- [x] SQL safety: identifier validation, parameter queries, READ ONLY transaction
- [x] XSS protection: HTML escaping for all database output
- [x] Error states: offline, empty, error, loading

## TODO
- [ ] Authentication middleware (session-based)
- [ ] CSRF protection for mutations
- [ ] Rate limiting for query console and export
- [ ] Audit logging
- [ ] Role-based access control (viewer/editor/admin)
- [ ] Integration tests
- [ ] Deployment documentation
