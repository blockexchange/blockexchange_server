<script setup lang="ts">
import { computed, ref } from 'vue';

const props = defineProps<{
	username: string;
	name: string;
}>();

// path based share url: the server answers it with link previews (opengraph tags) and forwards browsers to the page
const url = computed(() => `${location.origin}/schema/${encodeURIComponent(props.username)}/${encodeURIComponent(props.name)}`);

const copied = ref(false);
let timer: ReturnType<typeof setTimeout> | undefined;

async function copy() {
	await navigator.clipboard.writeText(url.value);
	copied.value = true;
	clearTimeout(timer);
	timer = setTimeout(() => copied.value = false, 1500);
}
</script>

<template>
	<button type="button" class="btn btn-outline-secondary" @click="copy"
		:title="copied ? 'Link copied' : 'Copy a link to this schematic (with preview in Discord, Matrix, …)'">
		<i class="fa" :class="copied ? 'fa-check' : 'fa-share-nodes'"></i>
		{{ copied ? 'Link copied' : 'Share' }}
	</button>
</template>
