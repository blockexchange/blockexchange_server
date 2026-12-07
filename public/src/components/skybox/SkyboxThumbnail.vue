<script setup lang="ts">
import { computed } from 'vue';
import { get_mediafile_raw_url } from "../../api/media";
import { SKY_FACES, texture_base_file } from "../../service/sky_textures";

// cross-shaped preview of the 6 skybox faces, centered on the east face (the top and bottom are oriented in line with it)
// best effort: only the base image of each texture is shown, modifiers are not applied
const props = withDefaults(defineProps<{
	textures: string[];
	// size of a single face in pixels
	size?: number;
}>(), { size: 16 });

// grid position (column, row) of the faces in engine order: Y+, Y-, X+, X-, Z-, Z+
const POSITIONS = [[2, 1], [2, 3], [2, 2], [4, 2], [3, 2], [1, 2]];

const faces = computed(() => SKY_FACES.map((face, i) => {
	const file = texture_base_file(props.textures[i] ?? "");
	return {
		...face,
		url: file ? get_mediafile_raw_url(file) : null,
		column: POSITIONS[i]![0],
		row: POSITIONS[i]![1]
	};
}));
</script>

<template>
	<div class="skybox-thumbnail" :style="{ '--face-size': size + 'px' }" aria-hidden="true">
		<div v-for="face in faces" :key="face.axis" class="face"
			:style="{ gridColumn: face.column, gridRow: face.row }" :title="`${face.label} (${face.axis})`">
			<img v-if="face.url" :src="face.url" alt="" loading="lazy">
		</div>
	</div>
</template>

<style scoped>
.skybox-thumbnail {
	display: inline-grid;
	grid-template-columns: repeat(4, var(--face-size));
	grid-template-rows: repeat(3, var(--face-size));
	flex-shrink: 0;
}
.face {
	background-color: var(--bs-tertiary-bg);
	outline: 1px solid var(--bs-border-color);
	overflow: hidden;
}
.face img {
	display: block;
	width: 100%;
	height: 100%;
	object-fit: cover;
	image-rendering: pixelated;
}
</style>
