package emit

import (
	"go/ast"
	"go/token"
	"strings"
)

// ErrNotNil is err != nil.
func ErrNotNil() ast.Expr { return Binary(ID("err"), token.NEQ, NilExpr()) }

// WrapDoc splits text into doc-comment lines of at most 76 characters,
// between words.
func WrapDoc(text string) []string {
	var lines []string
	line := ""
	for w := range strings.FieldsSeq(text) {
		if line != "" && len(line)+1+len(w) > 76 {
			lines = append(lines, line)
			line = ""
		}
		if line != "" {
			line += " "
		}
		line += w
	}
	return append(lines, line)
}

const (
	schemaTypeNull = "null"
	jsonStructTag  = "json"
	// unknownField holds a discriminated union's unrecognized payload.
	unknownField = "Unknown"
	// extraField holds the keys a union's catch-all variant does not declare.
	extraField = "Extra"
)

// The import paths of the standard-library packages generated code uses; a
// plug-in's files import them through GoFile.Qual.
const (
	pkgBytes   = "bytes"
	PkgContext = "context"
	pkgErrors  = "errors"
	PkgFmt     = "fmt"
	PkgIO      = "io"
	PkgJSON    = "encoding/json"
	PkgSlog    = "log/slog"
	pkgStrings = "strings"
	PkgSync    = "sync"
	PkgAtomic  = "sync/atomic"
)
