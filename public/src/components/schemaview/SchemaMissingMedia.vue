<script setup lang="ts">
import { computed } from 'vue';

// node names without a definition and media files that don't exist, found by the viewer so far
const props = defineProps<{
	unknown_nodes: Set<string>;
	missing_media: Set<string>;
}>();

interface Row {
	type: "node" | "media";
	name: string;
}

const sorted = (names: Set<string>) => Array.from(names).sort((a, b) => a.localeCompare(b));

const rows = computed<Row[]>(() => [
	...sorted(props.unknown_nodes).map(name => ({ type: "node" as const, name })),
	...sorted(props.missing_media).map(name => ({ type: "media" as const, name }))
]);
</script>

<template>
	<details class="card">
		<summary class="card-header">
			Unknown nodes and missing media
			<span class="badge ms-1" :class="rows.length > 0 ? 'text-bg-warning' : 'text-bg-secondary'">{{ rows.length }}</span>
		</summary>
		<div class="card-body">
			<p class="small text-muted-bx mb-2">
				Nodes without a definition and textures or models that don't exist on the server, in the area loaded in the view.
			</p>
			<p class="text-muted-bx mb-0" v-if="rows.length == 0">Nothing missing so far.</p>
			<div class="table-responsive" v-else>
				<table class="table table-sm mb-0">
					<thead>
						<tr>
							<th>Type</th>
							<th>Name</th>
						</tr>
					</thead>
					<tbody>
						<tr v-for="row in rows" :key="row.type + ':' + row.name">
							<td class="text-nowrap">
								<span class="badge text-bg-secondary" v-if="row.type == 'node'">Unknown node</span>
								<span class="badge text-bg-info" v-else>Missing media</span>
							</td>
							<td class="font-monospace text-break">{{ row.name }}</td>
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
