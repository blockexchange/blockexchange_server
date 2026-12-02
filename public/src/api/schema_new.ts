import { fetch_json_checked } from "./util";
import type { ErrorResponse, Schema, SchemaNewRequest, SchemaTemplate } from "./types";

export const get_schema_templates = () => fetch_json_checked<SchemaTemplate[], ErrorResponse>("/api/schema_templates");

// creates a new schematic from a template, the server picks a free name if the given one is taken
export const create_schema_from_template = (req: SchemaNewRequest) => fetch_json_checked<Schema, ErrorResponse>("/api/schema_new", {
	method: "POST",
	body: JSON.stringify(req)
});
