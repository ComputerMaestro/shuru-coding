# Go Project Guidelines

## Scope
- Follow my explicit design and requirements.
- Ask before changing architecture, business rules,
  database schema or API contracts.
- Edit files or run commands only when explicitly requested.
- Avoid unrelated changes.

## Clean Architecture
Use the existing folders. Dependencies point inward.

- domain: Entities, business rules and domain errors.
- usecase: Application workflows, transaction boundaries
  and dependency interfaces.
- repository: Database operations and persistence.
- infrastructure: Database connections, external clients
  and messaging adapters.
- handlers: Request parsing, validation and HTTP responses.
- router: Route registration and middleware wiring.
- config: Configuration loading and validation.

Keep domain and usecase independent of HTTP, ORM
and concrete infrastructure implementations.

## Code Quality
- Prioritize correctness and clarity over cleverness.
- Write simple, modular, idiomatic Go.
- Keep functions focused and reuse existing code.
- Handle errors explicitly and preserve their causes.
- Propagate context through I/O operations.
- Avoid premature abstractions, unnecessary dependencies
  and overengineering.