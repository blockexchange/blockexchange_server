import type { SchemaPart } from "./types";

// size of the cube covered by a chunk request in nodes
export const SCHEMAPART_CHUNK_SIZE = 16 * 5;

// returns all parts with an offset between (x,y,z) (inclusive) and (x,y,z) + SCHEMAPART_CHUNK_SIZE (exclusive), (x,y,z) has to be aligned to SCHEMAPART_CHUNK_SIZE
// mtime: the schema mtime, versions the url (the browser keeps the chunk until the schema changes)
export const get_schemapart_chunk = async (schema_uid: string, mtime: number, x: number, y: number, z: number): Promise<SchemaPart[]> => {
	const r = await fetch(`/api/schemapart_chunk/${schema_uid}/${x}/${y}/${z}?mtime=${mtime}`);
	if (r.status == 204) {
		return [];
	}
	if (r.status != 200) {
		throw new Error(`schemapart chunk request failed with status ${r.status}`);
	}
	return (await r.json() as SchemaPart[] | null) ?? [];
};
