package types

// kinds of node fills a schema template applies to a new schematic
type SchemaTemplateFillKind string

const (
	// the (up to) 8 corner nodes of the schematic
	SchemaTemplateFillCorners SchemaTemplateFillKind = "corners"
)

type SchemaTemplateFill struct {
	Kind SchemaTemplateFillKind `json:"kind"`
	Node string                 `json:"node"`
}

// a predefined starting point for a new schematic: dependencies and nodes placed depending on the size
type SchemaTemplate struct {
	ID           string                 `json:"id"`
	Title        string                 `json:"title"`
	Description  string                 `json:"description"`
	Dependencies []*SchemaModDependency `json:"dependencies"`
	// applied in order, a later fill overwrites the nodes of an earlier one
	Fills []*SchemaTemplateFill `json:"fills"`
}

// request to create a new schematic from a template
type SchemaNewRequest struct {
	Name        string `json:"name"`
	SizeX       int    `json:"size_x"`
	SizeY       int    `json:"size_y"`
	SizeZ       int    `json:"size_z"`
	Template    string `json:"template"`
	Description string `json:"description"`
}
