// JSON types mirroring the Go structs in types/ and api/

// "LOCAL" or the name of the oauth provider
export type UserType = string;
export type UserRole = "DEFAULT" | "ADMIN";
export type Permission = "UPLOAD" | "OVERWRITE" | "MANAGEMENT" | "MEDIA" | "ADMIN";

export interface Claims {
	username: string;
	user_uid: string;
	type: UserType;
	permissions: Permission[];
}

export interface OauthLogin {
	github: string;
	discord: string;
	mesehub: string;
	cdb: string;
	codeberg: string;
}

export interface Stats {
	schema_count: number;
	schemapart_count: number;
	user_count: number;
	total_size: number;
}

export interface Info {
	api_version_major: number;
	api_version_minor: number;
	name: string;
	owner: string;
	base_url: string;
	oauth_login: OauthLogin;
	stats: Stats;
	// luanti wasm client available ("Edit Online")
	wasm_enabled: boolean;
}

export interface ErrorResponse {
	message: string;
	status: number;
}

export interface AccessToken {
	uid: string;
	name: string;
	token: string;
	user_uid: string;
	created: number;
	expires: number;
	usecount: number;
}

export interface Collection {
	uid?: string;
	user_uid: string;
	name: string;
	description?: string;
}

export interface Tag {
	uid: string;
	name: string;
	description: string;
	restricted: boolean;
}

// editable fields of a tag
export type TagRequest = Omit<Tag, "uid">;

export interface User {
	uid: string;
	created: number;
	name: string;
	type: UserType;
	role: UserRole;
	external_id: string | null;
	avatar_url: string;
	bio: string;
}

export const USER_BIO_MAX_LENGTH = 8000;

export interface UserSearch {
	name?: string;
	limit?: number;
	offset?: number;
}

export interface ChangePassword {
	old_password?: string;
	new_password: string;
}

export interface RegisterRequest {
	name: string;
	password: string;
	captcha_id: string;
	captcha_answer: string;
}

export interface RegisterResponse {
	success: boolean;
	error_password_too_short: boolean;
	error_captcha: boolean;
	error_invalid_username: boolean;
	error_username_taken: boolean;
}

export interface Schema {
	uid: string;
	created: number;
	mtime: number;
	user_uid: string;
	collection_uid: string | null;
	name: string;
	description: string;
	short_description: string;
	cdb_collection: string;
	complete: boolean;
	size_x: number;
	size_y: number;
	size_z: number;
	total_size: number;
	total_parts: number;
	downloads: number;
	views: number;
	license: string;
	stars: number;
	// start view of the 3d viewer, null: viewer default
	view_camera: SchemaViewCamera | null;
	// sky of the 3d viewer, null: regular sky (follows the time of day)
	view_sky: SchemaViewSky | null;
}

export interface Vector3 {
	x: number;
	y: number;
	z: number;
}

// camera position and the point it looks at, node coordinates relative to the schema origin
// (same shape as the ViewerCamera of the luanti-viewer)
export interface SchemaViewCamera {
	position: Vector3;
	target: Vector3;
}

export type SchemaViewSkyType = "regular" | "plain" | "skybox";

// sky of the 3d viewer in the format of player:set_sky (same shape as the SkyParameters of the luanti-viewer)
// stored as {type: "plain", base_color} or {type: "skybox", skybox_uid}, a skybox is returned with the
// base_color, textures and name of the referenced preset
export interface SchemaViewSky {
	type: SchemaViewSkyType;
	// "#rrggbb", sky color of "plain", fog color of "skybox" (from the preset)
	base_color?: string;
	// six texture strings for "skybox": Y+ (top), Y- (bottom), X+ (east), X- (west), Z- (south), Z+ (north) (from the preset)
	textures?: string[];
	// uid of the skybox preset
	skybox_uid?: string;
	// name of the skybox preset (returned only)
	name?: string;
}

// skybox preset for the 3d view, managed by admins
export interface Skybox {
	uid: string;
	name: string;
	description: string;
	// "#rrggbb", fog color
	base_color: string;
	// six texture strings: Y+ (top), Y- (bottom), X+ (east), X- (west), Z- (south), Z+ (north)
	textures: string[];
	created: number;
}

export type SkyboxRequest = Pick<Skybox, "name" | "description" | "base_color" | "textures">;

export type SchemaScreenshotKind = "iso_0" | "iso_90" | "iso_180" | "iso_270" | "map";

// preview image metadata, the image is served at /api/schema/{schema_uid}/screenshots/{uid}
export interface SchemaScreenshot {
	uid: string;
	schema_uid: string;
	kind: SchemaScreenshotKind;
	created: number;
	type: string;
	title: string;
}

export interface SchemaUpdateError {
	name_taken: boolean;
	name_invalid: boolean;
}

export interface SchemaSearchRequest {
	user_uid?: string | null;
	schema_uid?: string | null;
	tag_uid?: string | null;
	tag_name?: string | null;
	schema_name?: string | null;
	mod_name?: string | null;
	user_name?: string | null;
	keywords?: string | null;
	complete?: boolean | null;
	collection_uid?: string | null;
	collection_name?: string | null;
	with_collection?: boolean | null;
	order_direction?: string | null;
	order_column?: string | null;
	from_mtime?: number | null;
	until_mtime?: number | null;
	// size ranges in nodes (inclusive)
	min_size?: number | null; // largest dimension
	max_size?: number | null;
	min_footprint?: number | null; // longest x/z side
	max_footprint?: number | null;
	min_height?: number | null;
	max_height?: number | null;
	limit?: number | null;
	offset?: number | null;
}

export interface SchemaSearchResponse {
	schema: Schema;
	collection_name: string | null;
	username: string;
	tags: string[];
	mods: string[];
	// has a game dependency: everyone can play it online (read-only)
	playable: boolean;
	// uid of the default preview, versions the preview url, null without a preview
	preview_uid: string | null;
}

export interface SchemaModCount {
	mod_name: string;
	count: number;
}

export type SchemaModDependencyType = "mod" | "game";

export interface SchemaModDependency {
	uid: string;
	schema_uid: string;
	mod_type: SchemaModDependencyType;
	git_url: string;
	// defaults to "latest" if empty
	version: string;
}

// editable fields of a schema mod dependency
export type SchemaModDependencyRequest = Omit<SchemaModDependency, "uid" | "schema_uid">;

export interface Nodedefinition {
	name: string;
	mod_name: string;
	definition: string;
}

export interface MediafileInfo {
	name: string;
	// source repository, null for files from the luanti connections and uploads
	git_media_source_id: string | null;
	git_url: string | null;
	media_license: string | null;
	size: number;
}

export interface LuantiMediaConnection {
	id: string;
	hostname: string;
	port: number;
	username: string;
	last_updated_timestamp: number;
	last_updated_success: boolean;
	last_updated_message: string;
}

export interface LuantiMediaConnectionRequest {
	hostname: string;
	port: number;
	username: string;
	// empty on update keeps the stored password
	password: string;
}

// media file including the base64 encoded data
export interface Mediafile {
	name: string;
	git_media_source_id: string | null;
	data: string;
}

export interface GitMediaSource {
	id: string;
	git_url: string;
	// contentdb package ("author/name"), looked up by the git url if empty
	cdb_package: string;
	media_license: string;
	license: string;
	last_updated_timestamp: number;
	last_updated_success: boolean;
	last_updated_message: string;
}

// empty license fields are fetched from the contentdb on the next sync
export interface GitMediaSourceRequest {
	git_url: string;
	cdb_package: string;
	media_license: string;
	license: string;
}

// schematic part, offsets are in nodes relative to the schematic origin (multiples of 16)
export interface SchemaPart {
	schema_uid: string;
	offset_x: number;
	offset_y: number;
	offset_z: number;
	mtime: number;
	// base64 (unpadded) of the zlib compressed node ids, param1 and param2
	data: string;
	// base64 (unpadded) of the zlib compressed json metadata (node_mapping, size, ...)
	metadata: string;
}

export type SchemaTemplateFillKind = "corners";

export interface SchemaTemplateFill {
	kind: SchemaTemplateFillKind;
	node: string;
}

// predefined starting point for a new schematic
export interface SchemaTemplate {
	id: string;
	title: string;
	description: string;
	dependencies: SchemaModDependencyRequest[];
	fills: SchemaTemplateFill[];
}

export interface SchemaNewRequest {
	name: string;
	size_x: number;
	size_y: number;
	size_z: number;
	template: string;
	description: string;
}
