<script setup lang="ts">
import { computed, ref, watch } from 'vue';
import { useRoute, useRouter } from 'vue-router';

import { schema_search, schema_count } from "../api/schema";
import type { SchemaSearchRequest } from "../api/types";
import { get_tags } from "../service/tags";
import store from "../store/schema_search";
import debounce from "../util/debounce";

import SchemaList from "./SchemaList.vue";
import PagedContent from "./PagedContent.vue";
import EmptyState from "./EmptyState.vue";

const route = useRoute();
const router = useRouter();

const tags = computed(get_tags);

// size presets on the largest dimension (nodes)
const size_presets: Record<string, { label: string, min?: number, max?: number }> = {
	small: { label: "Small (up to 16)", max: 16 },
	medium: { label: "Medium (17 – 64)", min: 17, max: 64 },
	large: { label: "Large (65 – 256)", min: 65, max: 256 },
	huge: { label: "Huge (over 256)", min: 257 }
};

const sort_options: Record<string, { label: string, column: string, direction: string }> = {
	volume_asc: { label: "Smallest first", column: "volume", direction: "asc" },
	volume_desc: { label: "Largest first", column: "volume", direction: "desc" }
};

// form value to a size bound: a non-negative integer or null
function to_size(v: string): number | null {
	if (v === "") {
		return null;
	}
	const n = Number(v);
	return Number.isInteger(n) && n >= 0 ? n : null;
}

function search_body(limit?: number, offset?: number): SchemaSearchRequest {
	const preset = size_presets[store.size];
	const sort = sort_options[store.sort];
	return {
		keywords: store.keywords ? store.keywords : null,
		tag_name: store.tag_name ? store.tag_name : null,
		mod_name: store.mod_name ? store.mod_name : null,
		min_size: preset?.min ?? null,
		max_size: preset?.max ?? null,
		min_footprint: to_size(store.min_footprint),
		max_footprint: to_size(store.max_footprint),
		min_height: to_size(store.min_height),
		max_height: to_size(store.max_height),
		order_column: sort?.column ?? null,
		order_direction: sort?.direction ?? null,
		complete: true,
		limit: limit,
		offset: offset
	};
}

const fetch_entries = (limit: number, offset: number) => schema_search(search_body(limit, offset));
const count_entries = () => schema_count(search_body());

// store field <-> url query parameter
const query_keys = {
	keywords: "q",
	tag_name: "tag_name",
	mod_name: "mod_name",
	size: "size",
	min_footprint: "min_fp",
	max_footprint: "max_fp",
	min_height: "min_h",
	max_height: "max_h",
	sort: "sort"
} as const;
type StoreKey = keyof typeof query_keys;
const store_keys = Object.keys(query_keys) as StoreKey[];

const has_size_range = computed(() => !!(store.min_footprint || store.max_footprint || store.min_height || store.max_height));
const has_filter = computed(() => !!(store.keywords || store.tag_name || store.mod_name || store.size || has_size_range.value));
// filters or a non-default order
const has_options = computed(() => has_filter.value || !!store.sort);

// the extra filters are shown when they are in use
const show_more = ref(has_size_range.value || !!store.sort);

const filter_query = () => {
	const q: Record<string, string | undefined> = {};
	store_keys.forEach(k => q[query_keys[k]] = store[k] ? store[k] : undefined);
	return q;
};

// apply the filters to the url, a new search starts at the first page
function search() {
	router.replace({ path: route.path, query: filter_query() });
}

const search_debounced = debounce(search, 400);

function reset() {
	store_keys.forEach(k => store[k] = "");
	search();
}

// get data from query, unknown preset/sort values are dropped
const query_string = (v: unknown) => typeof v == "string" ? v : "";
function apply_query(q: typeof route.query) {
	store_keys.forEach(k => store[k] = query_string(q[query_keys[k]]));
	if (!size_presets[store.size]) store.size = "";
	if (!sort_options[store.sort]) store.sort = "";
	if (has_size_range.value || store.sort) show_more.value = true;
}

if (store_keys.some(k => route.query[query_keys[k]])) {
	// link with filters (e.g. a tag or mod badge): use exactly these filters
	apply_query(route.query);
} else if (has_options.value) {
	// restore the previous search
	router.replace({ path: route.path, query: { ...filter_query(), page: route.query.page } });
}

// keep the form in sync when a filter link is followed while on this page
const own_path = route.path;
watch(() => route.query, q => {
	if (route.path != own_path) {
		// navigating away, keep the stored search
		return;
	}
	apply_query(q);
});

watch(() => [store.keywords, store.mod_name, store.min_footprint, store.max_footprint, store.min_height, store.max_height], search_debounced);
watch(() => [store.tag_name, store.size, store.sort], search);
</script>

<template>
	<form class="card mb-3" @submit.prevent="search" role="search">
		<div class="card-body">
			<div class="row g-2">
				<div class="col-12 col-lg-4">
					<label class="form-label small text-muted-bx" for="search-keywords">Keywords</label>
					<div class="input-group">
						<span class="input-group-text"><i class="fa fa-magnifying-glass"></i></span>
						<input id="search-keywords" type="search" class="form-control" v-model="store.keywords" placeholder="e.g. house, tower, bridge"/>
					</div>
				</div>
				<div class="col-6 col-lg-2">
					<label class="form-label small text-muted-bx" for="search-mod">Uses mod</label>
					<input id="search-mod" type="search" class="form-control" v-model="store.mod_name" placeholder="e.g. default"/>
				</div>
				<div class="col-6 col-lg-2">
					<label class="form-label small text-muted-bx" for="search-tag">Tag</label>
					<select id="search-tag" class="form-select" v-model="store.tag_name">
						<option value="">Any tag</option>
						<option v-for="tag in tags" :key="tag.uid" :value="tag.name">{{ tag.name }}</option>
					</select>
				</div>
				<div class="col-6 col-lg-2">
					<label class="form-label small text-muted-bx" for="search-size" title="Largest dimension in nodes">Size</label>
					<select id="search-size" class="form-select" v-model="store.size">
						<option value="">Any size</option>
						<option v-for="(p, key) in size_presets" :key="key" :value="key">{{ p.label }}</option>
					</select>
				</div>
				<div class="col-6 col-lg-2 d-flex align-items-end">
					<button class="btn btn-success w-100" type="submit">
						Search
					</button>
				</div>
			</div>
			<button type="button" class="btn btn-link btn-sm p-0 mt-2" @click="show_more = !show_more" :aria-expanded="show_more" aria-controls="search-more">
				<i class="fa" :class="show_more ? 'fa-chevron-up' : 'fa-chevron-down'"></i> More filters
			</button>
			<div class="row g-2 mt-1" id="search-more" v-if="show_more">
				<div class="col-12 col-md-6 col-lg-4">
					<label class="form-label small text-muted-bx" for="search-min-footprint" title="Longest side of the X/Z area in nodes, in any rotation">Footprint (longest side)</label>
					<div class="input-group">
						<input id="search-min-footprint" type="number" min="0" step="1" class="form-control" v-model="store.min_footprint" placeholder="min" aria-label="Minimum footprint"/>
						<span class="input-group-text">–</span>
						<input type="number" min="0" step="1" class="form-control" v-model="store.max_footprint" placeholder="max" aria-label="Maximum footprint"/>
						<span class="input-group-text">nodes</span>
					</div>
				</div>
				<div class="col-12 col-md-6 col-lg-4">
					<label class="form-label small text-muted-bx" for="search-min-height">Height</label>
					<div class="input-group">
						<input id="search-min-height" type="number" min="0" step="1" class="form-control" v-model="store.min_height" placeholder="min" aria-label="Minimum height"/>
						<span class="input-group-text">–</span>
						<input type="number" min="0" step="1" class="form-control" v-model="store.max_height" placeholder="max" aria-label="Maximum height"/>
						<span class="input-group-text">nodes</span>
					</div>
				</div>
				<div class="col-12 col-lg-4">
					<label class="form-label small text-muted-bx" for="search-sort">Sort</label>
					<select id="search-sort" class="form-select" v-model="store.sort">
						<option value="">Recently updated</option>
						<option v-for="(o, key) in sort_options" :key="key" :value="key">{{ o.label }}</option>
					</select>
				</div>
			</div>
		</div>
	</form>
	<paged-content
		:fetch_entries="fetch_entries"
		:count_entries="count_entries"
		:per_page="24">
		<template #body="{ list, total }">
			<div class="d-flex justify-content-between align-items-center mb-3 small text-muted-bx">
				<span>
					<b class="text-body-emphasis">{{ total }}</b> {{ total == 1 ? 'schematic' : 'schematics' }}
					<template v-if="has_filter">match your filters</template>
				</span>
				<button type="button" class="btn btn-link btn-sm p-0" v-if="has_options" @click="reset">
					<i class="fa fa-xmark"></i> Clear filters
				</button>
			</div>
			<schema-list :list="list">
				<template #empty v-if="!has_filter">
					<empty-state icon="cubes" title="No schematics yet">
						<p class="mb-0">Be the first to share a build. <router-link to="/mod">Here's how</router-link>.</p>
					</empty-state>
				</template>
			</schema-list>
		</template>
	</paged-content>
</template>
