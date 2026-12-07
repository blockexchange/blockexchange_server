export interface BreadcrumbItem {
	name: string;
	icon?: string;
	link?: string;
}

export const START: BreadcrumbItem = { name: "Home", icon: "home", link: "/" };
export const LOGIN: BreadcrumbItem = { name: "Log in", icon: "sign-in", link: "/login" };
export const PROFILE: BreadcrumbItem = { name: "Account", icon: "user", link: "/profile" };
export const REGISTER: BreadcrumbItem = { name: "Sign up", icon: "user-plus", link: "/register" };
export const MODS: BreadcrumbItem = { name: "Mods", icon: "box-archive", link: "/mods" };
export const MOD: BreadcrumbItem = { name: "Get the mod", icon: "download", link: "/mod" };
export const USERS: BreadcrumbItem = { name: "Users", icon: "users", link: "/users" };
export const SEARCH: BreadcrumbItem = { name: "Browse", icon: "search", link: "/search" };
export const SCHEMA_IMPORT: BreadcrumbItem = { name: "Import files", icon: "upload", link: "/import" };
export const SCHEMA_NEW: BreadcrumbItem = { name: "New schematic", icon: "plus", link: "/new" };
export const TAGS: BreadcrumbItem = { name: "Tags", icon: "tags", link: "/tags" };
export const SKYBOXES: BreadcrumbItem = { name: "Skyboxes", icon: "cloud-sun", link: "/skyboxes" };
export const NODEDEFINITIONS: BreadcrumbItem = { name: "Node definitions", icon: "cube", link: "/nodedefinitions" };
export const MEDIAFILES: BreadcrumbItem = { name: "Media files", icon: "image", link: "/mediafiles" };
export const STARRED: BreadcrumbItem = { name: "Starred", icon: "star", link: "/starred" };
export const LUANTI_CONNECTIONS: BreadcrumbItem = { name: "Luanti connections", icon: "server", link: "/luanti-connections" };
export const GIT_MEDIA_SOURCES: BreadcrumbItem = { name: "Git media sources", icon: "code-branch", link: "/git-media-sources" };

export const USER_DETAIL = (username: string): BreadcrumbItem => {
	return { name: username, icon: "user", link: `/user/${username}` };
};

export const USER_SCHEMAS = (username: string): BreadcrumbItem => {
	return { name: `Schematics by ${username}`, icon: "user", link: `/schema/${username}` };
};

export const USER_COLLECTIONS = (username: string): BreadcrumbItem => {
	return { name: `Collections by ${username}`, icon: "object-group", link: `/collections/${username}` };
};

export const USER_COLLECTION = (username: string, collection_name: string): BreadcrumbItem => {
	return { name: collection_name, icon: "object-group", link: `/collections/${username}/${collection_name}` };
};

export const SCHEMA_DETAIL = (username: string, name: string): BreadcrumbItem => {
	return { name: name, icon: "landmark", link: `/schema/${username}/${name}` };
};

export const SCHEMA_VIEW_3D = (username: string, name: string): BreadcrumbItem => {
	return { name: "3D view", icon: "cube", link: `/schema/${username}/${name}/3d` };
};
