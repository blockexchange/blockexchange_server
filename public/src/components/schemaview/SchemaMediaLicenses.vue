<script setup lang="ts">
import { computed, onBeforeUnmount, ref, watch } from 'vue';

import { get_mediafile_infos_batch, get_mediafile_raw_url } from "../../api/media";
import type { MediafileInfo } from "../../api/types";

// names of the media files used (requested by the viewer) so far
const props = defineProps<{
	names: Set<string>;
}>();

// max names per request (server limit)
const BATCH_SIZE = 1000;
// names arrive in bursts while the viewer loads, wait for them to settle
const FETCH_DELAY_MS = 500;

const open = ref(false);
const loading = ref(false);
const error = ref<string | null>(null);
// licensed media files by name, unlicensed and unknown files are left out
const infos = ref(new Map<string, MediafileInfo>());
// names already requested (or in flight)
const requested = new Set<string>();
let timer: ReturnType<typeof setTimeout> | null = null;

const rows = computed(() => Array.from(infos.value.values()).sort((a, b) => a.name.localeCompare(b.name)));

const fetch_pending = async () => {
	timer = null;
	const pending = Array.from(props.names).filter(name => !requested.has(name));
	if (pending.length == 0) {
		return;
	}
	pending.forEach(name => requested.add(name));
	loading.value = true;
	error.value = null;
	try {
		for (let i = 0; i < pending.length; i += BATCH_SIZE) {
			const list = await get_mediafile_infos_batch(pending.slice(i, i + BATCH_SIZE), true);
			list.filter(mf => mf.media_license).forEach(mf => infos.value.set(mf.name, mf));
		}
	} catch (e) {
		// retry with the next change
		pending.forEach(name => requested.delete(name));
		error.value = e instanceof Error ? e.message : String(e);
	} finally {
		loading.value = false;
	}
};

const schedule_fetch = () => {
	if (open.value && !timer) {
		timer = setTimeout(fetch_pending, FETCH_DELAY_MS);
	}
};

// the licenses are only fetched once the section is opened
watch(() => props.names.size, schedule_fetch);

const on_toggle = (e: Event) => {
	open.value = (e.target as HTMLDetailsElement).open;
	if (open.value) {
		fetch_pending();
	}
};

onBeforeUnmount(() => {
	if (timer) {
		clearTimeout(timer);
	}
});

// spdx ids (e.g. "CC-BY-SA-4.0") link to the license text, anything else is shown as is
const spdx_url = (license: string) => /^[A-Za-z0-9.+-]+$/.test(license) ? `https://spdx.org/licenses/${license}.html` : null;
const is_http_url = (url: string) => /^https?:\/\//.test(url);
</script>

<template>
	<details class="card" @toggle="on_toggle">
		<summary class="card-header">
			Used media licenses
			<span class="text-muted-bx small ms-1" v-if="open">
				({{ rows.length }} licensed of {{ names.size }} files loaded so far)
			</span>
			<i class="fa fa-spinner fa-spin ms-1" v-if="loading"></i>
		</summary>
		<div class="card-body">
			<div class="alert alert-danger" v-if="error">Loading the licenses failed: {{ error }}</div>
			<p class="small text-muted-bx mb-2">
				Textures and models of the area loaded in the view.
			</p>
			<p class="text-muted-bx mb-0" v-if="rows.length == 0 && !loading">No licensed media files used so far.</p>
			<div class="table-responsive" v-else>
				<table class="table table-sm mb-0">
					<thead>
						<tr>
							<th>File</th>
							<th>License</th>
							<th class="d-none d-sm-table-cell">Source</th>
						</tr>
					</thead>
					<tbody>
						<tr v-for="mf in rows" :key="mf.name">
							<td class="text-break">
								<a class="font-monospace text-decoration-none" :href="get_mediafile_raw_url(mf.name)" target="_blank">{{ mf.name }}</a>
							</td>
							<td class="text-nowrap">
								<a v-if="spdx_url(mf.media_license!)" :href="spdx_url(mf.media_license!)!" target="_blank" rel="noopener noreferrer">{{ mf.media_license }}</a>
								<template v-else>{{ mf.media_license }}</template>
							</td>
							<td class="d-none d-sm-table-cell small text-break">
								<template v-if="mf.git_url">
									<a v-if="is_http_url(mf.git_url)" :href="mf.git_url" target="_blank" rel="noopener noreferrer">{{ mf.git_url }}</a>
									<template v-else>{{ mf.git_url }}</template>
								</template>
							</td>
						</tr>
					</tbody>
				</table>
			</div>
		</div>
	</details>
</template>

<style scoped>
summary {
	cursor: pointer;
}
</style>
