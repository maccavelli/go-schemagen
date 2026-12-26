// Package emit renders the model as Go source through go/ast: the types,
// their decoders and Validate methods, and the helpers they use. A plug-in
// names its layout and its files (Layout, FileBuild, Render), composes the
// engine's blocks (TypeDecls, DecodeHelpers, TypesFile, HelpersFile), and
// builds its own declarations with the exported go/ast builders
// (docs/decisions/0001-MADR-shared-go-stdlib-schema-generator.md, SM07 to
// SM10).
package emit
