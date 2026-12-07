import { ref, watch, type WatchSource } from 'vue';
import { parseTexture, type TexturePart } from "@buckaroobanzay/luanti-viewer";
import { get_mediafile_infos_batch } from "../api/media";
import debounce from "../util/debounce";

// the default sky color of the viewer, a better start than the white of the engine
export const DEFAULT_SKY_COLOR = "#8cbafa";

// engine order of the skybox textures
export const SKY_FACES = [
	{ label: "Top", axis: "Y+", placeholder: "sky_top.png" },
	{ label: "Bottom", axis: "Y−", placeholder: "sky_bottom.png" },
	{ label: "East", axis: "X+", placeholder: "sky_east.png" },
	{ label: "West", axis: "X−", placeholder: "sky_west.png" },
	{ label: "South", axis: "Z−", placeholder: "sky_south.png" },
	{ label: "North", axis: "Z+", placeholder: "sky_north.png" }
];

// collects the image file names of a texture string, including the ones in modifiers like "[combine"
const MEDIA_FILE = /[\w.-]+\.(png|jpe?g|tga)/gi;
const collect_files = (parts: TexturePart[], out: Set<string>) => {
	for (const part of parts) {
		if (part.type == "file") {
			out.add(part.name);
		} else if (part.type == "group") {
			collect_files(part.parts, out);
		} else {
			part.args.match(MEDIA_FILE)?.forEach(name => out.add(name));
		}
	}
};

// the media file names a texture string references, in order of appearance
export const texture_files = (texture: string) => {
	const files = new Set<string>();
	try {
		collect_files(parseTexture(texture), files);
	} catch (e) {
		console.warn(`unparseable texture '${texture}'`, e);
		texture.match(MEDIA_FILE)?.forEach(name => files.add(name));
	}
	return files;
};

// the first media file of a texture string (the base image), undefined if none
export const texture_base_file = (texture: string): string | undefined => texture_files(texture).values().next().value;

// referenced media files of the watched textures that don't exist on the server, checked batched and debounced
export const use_missing_media = (textures: WatchSource<string[]>) => {
	const missing_files = ref<string[]>([]);
	let check_id = 0;

	const check = debounce(async (list: string[]) => {
		const id = ++check_id;
		const names = new Set<string>();
		list.forEach(t => texture_files(t).forEach(name => names.add(name)));
		if (names.size == 0) {
			missing_files.value = [];
			return;
		}
		try {
			const known = new Set((await get_mediafile_infos_batch(Array.from(names))).map(info => info.name));
			if (id == check_id) {
				missing_files.value = Array.from(names).filter(name => !known.has(name)).sort();
			}
		} catch (e) {
			console.warn("checking the skybox textures failed", e);
		}
	}, 500);

	watch(textures, list => check(list), { immediate: true });
	return missing_files;
};
