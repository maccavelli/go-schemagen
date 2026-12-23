# Documentation

This tree holds three kinds of document:

- reports that measured something;
- the decisions behind the work;
- guides you follow to do a thing.

- **[architecture.md](architecture.md)** — how the pieces fit together, as they are now. Nothing is built yet.
- **[guides/](guides/)** — task-shaped walkthroughs: [skill-authoring.md](guides/skill-authoring.md).
- **[decisions/](decisions/)** — numbered MADR/PLAN pairs. The founding decision is
  [0001-MADR-shared-go-stdlib-schema-generator.md](decisions/0001-MADR-shared-go-stdlib-schema-generator.md).
- **reports/** — what was observed, deciding nothing. None exists yet; the first report creates this directory.

## Records

| Number | Kind | Record | Status |
| :--- | :--- | :--- | :--- |
| 0001 | MADR | [Share one Go-stdlib schema generator across the fleet, split out of acp-go-sdk2's generator](decisions/0001-MADR-shared-go-stdlib-schema-generator.md) | accepted |
| 0001 | PLAN | [Implement the shared Go-stdlib schema generator](decisions/0001-PLAN-shared-go-stdlib-schema-generator.md) | in-progress |

## I want to…

| I want to… | Start here |
| :--- | :--- |
| understand how this fits together | [architecture.md](architecture.md) |
| know the rules agents follow in this repository | [CLAUDE.md](../CLAUDE.md) |
| know why this module exists and what it decides | [0001-MADR-shared-go-stdlib-schema-generator.md](decisions/0001-MADR-shared-go-stdlib-schema-generator.md) |
