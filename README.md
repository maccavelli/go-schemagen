# go-schemagen

A shared, Go standard-library-only JSON Schema generator for the fleet: schema to Go types, `Validate` and
decode code, and Go types to schema. Module path `github.com/maccavelli/go-schemagen`, Go 1.27.5.

The module is being built in phases. Today it holds the module itself, its gates and CI, and no engine code
yet; it stays at v0 until its first two adopters regenerate their outputs byte-identically through it. See
[docs/README.md](docs/README.md) for the records, the architecture and the gates.

## Licence

Apache License, Version 2.0: see [LICENSE](LICENSE). [NOTICE](NOTICE) names the repositories code is lifted
from.
