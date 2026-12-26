package load

// Provenance records where a plug-in's merge of schema files took each
// definition from. What a plug-in records beyond that is its own (SM12).
type Provenance struct {
	// Origins names, for each merged definition that is not the schema
	// file's own under its own name, the file and key it was copied from. A
	// definition not listed is the schema file's, under its own name.
	Origins map[string]Origin
}

// Origin is the file and key of the definition a merged definition was
// copied from.
type Origin struct {
	File string
	Key  string
}
