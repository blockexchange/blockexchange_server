<script setup lang="ts">
import { computed, onMounted, reactive, ref } from 'vue';
import { useRouter } from 'vue-router';

import PageHeader from "../PageHeader.vue";
import EmptyState from "../EmptyState.vue";
import LoadingSpinner from "../LoadingSpinner.vue";
import { START, SCHEMA_NEW } from "../../util/breadcrumbs";
import { create_schema_from_template, get_schema_templates } from "../../api/schema_new";
import type { ErrorResponse, SchemaTemplate } from "../../api/types";
import { get_username } from "../../service/login";
import { is_wasm_enabled } from "../../service/info";

// creates an empty schematic with a custom size from a predefined template (dependencies and marker nodes)

const breadcrumb = [START, SCHEMA_NEW];
const router = useRouter();
const username = computed(get_username);

// same limit as the server
const max_size = 500;
const size_presets: [number, number, number][] = [[16, 16, 16], [32, 32, 32], [64, 64, 64], [128, 64, 128]];

const templates = ref<SchemaTemplate[]>([]);
const loading = ref(true);
const busy = ref(false);
const error = ref("");

const name = ref("");
const description = ref("");
const axes = ["x", "y", "z"] as const;
const size = reactive({ x: 32, y: 32, z: 32 });
const template_id = ref("");

const template = computed(() => templates.value.find(t => t.id == template_id.value));
const has_game = computed(() => !!template.value?.dependencies.some(d => d.mod_type == "game"));

const name_valid = computed(() => /^[a-zA-Z0-9_.-]+$/.test(name.value));
const size_valid = (v: number) => Number.isInteger(v) && v >= 1 && v <= max_size;
const sizes_valid = computed(() => axes.every(a => size_valid(size[a])));
const form_valid = computed(() => name_valid.value && sizes_valid.value && !!template.value);

// parts of 16³ nodes
const part_count = computed(() => sizes_valid.value ?
	Math.ceil(size.x / 16) * Math.ceil(size.y / 16) * Math.ceil(size.z / 16) : 0);
const volume = computed(() => sizes_valid.value ? size.x * size.y * size.z : 0);

const is_preset = (p: [number, number, number]) => size.x == p[0] && size.y == p[1] && size.z == p[2];
function set_preset(p: [number, number, number]) {
	[size.x, size.y, size.z] = p;
}

// "https://github.com/Uberi/Minetest-WorldEdit.git" -> "Minetest-WorldEdit"
const repo_name = (url: string) => url.replace(/\/+$/, "").replace(/\.git$/, "").split("/").pop() || url;

function fill_text(t: SchemaTemplate) {
	return t.fills.map(f => f.kind == "corners" ? `corners: ${f.node}` : `${f.kind}: ${f.node}`).join(", ");
}

onMounted(async () => {
	try {
		templates.value = await get_schema_templates();
		template_id.value = templates.value[0]?.id ?? "";
	} catch (e) {
		error.value = (e as ErrorResponse)?.message || "Loading the templates failed";
	} finally {
		loading.value = false;
	}
});

async function create(edit_online: boolean) {
	if (!form_valid.value || busy.value) {
		return;
	}
	busy.value = true;
	error.value = "";
	try {
		const schema = await create_schema_from_template({
			name: name.value,
			size_x: size.x,
			size_y: size.y,
			size_z: size.z,
			template: template_id.value,
			description: description.value
		});
		const base = `/schema/${encodeURIComponent(username.value ?? "")}/${encodeURIComponent(schema.name)}`;
		// the router guard switches to the isolated /wasm/ document for the online editor
		router.push(edit_online ? `${base}/online` : base);
	} catch (e) {
		error.value = (e as ErrorResponse)?.message || "Creating the schematic failed";
	} finally {
		busy.value = false;
	}
}
</script>

<template>
	<page-header
		title="New schematic"
		subtitle="Start an empty schematic with a custom size from a template, then build it in-game with /bx_load or edit it online."
		:breadcrumb="breadcrumb"/>

	<empty-state icon="lock" title="Log in to create schematics" v-if="!username">
		<router-link to="/login" class="btn btn-success mt-2">Log in</router-link>
	</empty-state>

	<div class="row justify-content-center" v-else>
		<div class="col-lg-8">
			<loading-spinner v-if="loading"/>
			<form v-else @submit.prevent="create(false)">
				<div class="mb-3">
					<label class="form-label" for="new-name">Name</label>
					<input id="new-name" class="form-control" v-model.trim="name" maxlength="128"
						:class="{'is-invalid': name != '' && !name_valid}" placeholder="my_house" autocomplete="off"/>
					<div class="invalid-feedback">Letters, digits, "_", "." and "-" only</div>
					<div class="form-text">A number is appended if you already have a schematic with this name.</div>
				</div>

				<div class="mb-3">
					<label class="form-label">Size (X × Y × Z)</label>
					<div class="row g-2">
						<div class="col-4" v-for="a in axes" :key="a">
							<div class="input-group">
								<span class="input-group-text">{{ a.toUpperCase() }}</span>
								<input class="form-control" type="number" min="1" :max="max_size" v-model.number="size[a]"
									:class="{'is-invalid': !size_valid(size[a])}" :aria-label="'Size ' + a.toUpperCase()"/>
							</div>
						</div>
					</div>
					<div class="d-flex flex-wrap gap-2 mt-2">
						<button type="button" class="btn btn-sm" v-for="p in size_presets" :key="p.join('x')"
							:class="is_preset(p) ? 'btn-secondary' : 'btn-outline-secondary'" @click="set_preset(p)">
							{{ p.join(' × ') }}
						</button>
					</div>
					<div class="form-text" v-if="sizes_valid">
						{{ volume.toLocaleString() }} nodes in {{ part_count.toLocaleString() }} {{ part_count == 1 ? 'part' : 'parts' }} of 16³
					</div>
					<div class="form-text text-danger" v-else>Every side must be between 1 and {{ max_size }} nodes</div>
				</div>

				<div class="mb-3">
					<label class="form-label">Template</label>
					<div class="list-group">
						<label class="list-group-item list-group-item-action d-flex gap-3" v-for="t in templates" :key="t.id"
							:class="{active: t.id == template_id}">
							<input class="form-check-input flex-shrink-0 mt-1" type="radio" name="template" :value="t.id" v-model="template_id"/>
							<div class="flex-grow-1">
								<div class="fw-semibold">{{ t.title }}</div>
								<div class="small">{{ t.description }}</div>
								<div class="d-flex flex-wrap gap-1 mt-1" v-if="t.dependencies.length">
									<span class="badge" v-for="d in t.dependencies" :key="d.git_url"
										:class="d.mod_type == 'game' ? 'text-bg-primary' : 'text-bg-secondary'" :title="d.git_url">
										{{ d.mod_type }}: {{ repo_name(d.git_url) }}
									</span>
								</div>
								<div class="small mt-1 opacity-75" v-if="t.fills.length">
									<i class="fa fa-cube"></i> {{ fill_text(t) }}
								</div>
							</div>
						</label>
					</div>
				</div>

				<div class="mb-3">
					<label class="form-label" for="new-description">Description <span class="text-muted-bx small">(optional)</span></label>
					<textarea id="new-description" class="form-control" rows="2" v-model="description"></textarea>
				</div>

				<div class="alert alert-danger py-2 small" v-if="error">{{ error }}</div>

				<div class="d-flex flex-wrap gap-2">
					<button type="submit" class="btn btn-success" :disabled="!form_valid || busy">
						<span class="spinner-border spinner-border-sm" v-if="busy"></span>
						<i class="fa fa-plus" v-else></i> Create
					</button>
					<button type="button" class="btn btn-outline-success" v-if="is_wasm_enabled() && has_game"
						:disabled="!form_valid || busy" @click="create(true)">
						<i class="fa fa-gamepad"></i> Create &amp; edit online
					</button>
				</div>
			</form>
		</div>
	</div>
</template>
