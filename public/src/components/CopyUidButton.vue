<script setup lang="ts">
import { ref } from 'vue';

const props = defineProps<{
	uid: string;
}>();

const copied = ref(false);
let timer: ReturnType<typeof setTimeout> | undefined;

async function copy() {
	await navigator.clipboard.writeText(props.uid);
	copied.value = true;
	clearTimeout(timer);
	timer = setTimeout(() => copied.value = false, 1500);
}
</script>

<template>
	<button type="button" class="bx-copy-uid" :class="{copied}" @click.stop.prevent="copy"
		:title="copied ? 'Copied' : 'Copy UID: ' + uid">
		<i class="fa" :class="copied ? 'fa-check' : 'fa-copy'"></i>
		<span>{{ copied ? 'Copied' : 'Copy UID' }}</span>
	</button>
</template>
