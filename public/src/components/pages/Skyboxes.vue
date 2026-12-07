<script setup lang="ts">
import { computed, onMounted, ref } from 'vue';
import PageHeader from "../PageHeader.vue";
import EmptyState from "../EmptyState.vue";
import SkyboxThumbnail from "../skybox/SkyboxThumbnail.vue";
import { START, SKYBOXES } from "../../util/breadcrumbs";
import { get_skyboxes, fetch_skyboxes } from "../../service/skyboxes";
import { DEFAULT_SKY_COLOR, SKY_FACES, use_missing_media } from "../../service/sky_textures";
import { has_permission } from "../../service/login";
import { create_skybox, delete_skybox, update_skybox } from "../../api/skybox";
import type { Skybox, SkyboxRequest } from "../../api/types";

const breadcrumb = [START, SKYBOXES];
const skyboxes = computed(get_skyboxes);
const is_admin = computed(() => has_permission("ADMIN"));

const error = ref("");
const busy = ref(false);
const form_card = ref<HTMLElement | null>(null);

// uid of the preset being edited, null while adding a new one
const editing_uid = ref<string | null>(null);
const empty_form = (): SkyboxRequest => ({ name: "", description: "", base_color: DEFAULT_SKY_COLOR, textures: SKY_FACES.map(() => "") });
const form = ref<SkyboxRequest>(empty_form());

const trimmed_textures = computed(() => form.value.textures.map(t => t.trim()));
const name_taken = computed(() => skyboxes.value.some(k => k.name == form.value.name && k.uid != editing_uid.value));
const incomplete = computed(() => trimmed_textures.value.some(t => t == ""));
const form_valid = computed(() => form.value.name != "" && form.value.name.length <= 128 && !name_taken.value && !incomplete.value);

const missing_files = use_missing_media(() => is_admin.value ? trimmed_textures.value.filter(t => t != "") : []);

const error_message = (e: unknown) => (e as { message?: string })?.message || JSON.stringify(e);

onMounted(() => fetch_skyboxes().catch(e => error.value = `Loading the skyboxes failed: ${error_message(e)}`));

function edit(k: Skybox) {
	editing_uid.value = k.uid;
	form.value = { name: k.name, description: k.description, base_color: k.base_color, textures: [...k.textures] };
	error.value = "";
	form_card.value?.scrollIntoView({ behavior: "smooth", block: "nearest" });
}

function reset() {
	editing_uid.value = null;
	form.value = empty_form();
}

async function save() {
	busy.value = true;
	error.value = "";
	try {
		const req = { ...form.value, textures: trimmed_textures.value };
		if (editing_uid.value) {
			await update_skybox(editing_uid.value, req);
		} else {
			await create_skybox(req);
		}
		reset();
		await fetch_skyboxes();
	} catch (e) {
		error.value = `Saving failed: ${error_message(e)}`;
	} finally {
		busy.value = false;
	}
}

async function remove(k: Skybox) {
	if (!confirm(`Delete the skybox "${k.name}"? Schematics using it go back to the regular sky.`)) {
		return;
	}
	busy.value = true;
	error.value = "";
	try {
		await delete_skybox(k.uid);
		if (editing_uid.value == k.uid) {
			reset();
		}
		await fetch_skyboxes();
	} catch (e) {
		error.value = `Deleting failed: ${error_message(e)}`;
	} finally {
		busy.value = false;
	}
}
</script>

<template>
	<page-header title="Skyboxes" subtitle="Skybox presets the owners can pick for the 3D view of their schematics." :breadcrumb="breadcrumb"/>

	<div class="alert alert-danger" v-if="error">{{ error }}</div>

	<div class="card mb-4" ref="form_card" v-if="is_admin">
		<div class="card-body">
			<h6 class="card-title">
				<template v-if="editing_uid">
					<i class="fa fa-pen-to-square"></i> Edit skybox
				</template>
				<template v-else>
					<i class="fa fa-plus"></i> Add skybox
				</template>
			</h6>
			<form @submit.prevent="save">
				<div class="row g-2">
					<div class="col-sm-6 col-lg-4">
						<label class="form-label small" for="skybox-name">Name</label>
						<input id="skybox-name" class="form-control" maxlength="128" placeholder="e.g. Cloudy day"
							:class="{'is-invalid': name_taken}" v-model.trim="form.name">
						<div class="invalid-feedback">A skybox with this name already exists</div>
					</div>
					<div class="col-sm-6 col-lg-5">
						<label class="form-label small" for="skybox-description">Description</label>
						<input id="skybox-description" class="form-control" v-model.trim="form.description">
					</div>
					<div class="col-lg-3">
						<label class="form-label small" for="skybox-color">Fog color</label>
						<div class="d-flex gap-2 align-items-center">
							<input id="skybox-color" type="color" class="form-control form-control-color" v-model="form.base_color">
							<code>{{ form.base_color }}</code>
						</div>
					</div>
				</div>
				<div class="row g-2 mt-1">
					<div class="col-md-6 col-xl-4" v-for="(face, i) in SKY_FACES" :key="face.axis">
						<label class="form-label small" :for="'skybox-texture-' + i">{{ face.label }} ({{ face.axis }})</label>
						<input :id="'skybox-texture-' + i" type="text" class="form-control font-monospace"
							maxlength="256" :placeholder="face.placeholder" v-model="form.textures[i]">
					</div>
				</div>
				<div class="d-flex gap-3 align-items-start mt-2">
					<skybox-thumbnail :textures="trimmed_textures" :size="24"/>
					<p class="small text-muted-bx mb-0">
						Texture strings as in <code>player:set_sky</code>, modifiers like <code>^[colorize:#ff0000:50</code> are allowed
						(the preview shows the base images only).
						The top and bottom textures are oriented in line with the east face.
						The textures come from the media files of the server and are not darkened at night.
					</p>
				</div>
				<div class="alert alert-warning mt-2 mb-0" v-if="missing_files.length > 0">
					These media files don't exist on the server and are shown as placeholders:
					<code v-for="name in missing_files" :key="name" class="me-2">{{ name }}</code>
				</div>
				<div class="d-flex gap-2 justify-content-end mt-3">
					<button class="btn btn-outline-secondary" type="button" v-if="editing_uid" @click="reset">
						Cancel
					</button>
					<button class="btn btn-success" type="submit" :disabled="!form_valid || busy"
						:title="incomplete ? 'A skybox needs all 6 textures' : ''">
						<span class="spinner-border spinner-border-sm" v-if="busy"></span>
						<i class="fa fa-floppy-disk" v-else></i>
						{{ editing_uid ? "Save" : "Add" }}
					</button>
				</div>
			</form>
		</div>
	</div>

	<div class="list-group" v-if="skyboxes.length">
		<div v-for="k in skyboxes" :key="k.uid" class="list-group-item"
			:class="{'active-skybox': editing_uid == k.uid}">
			<div class="d-flex align-items-center gap-3">
				<skybox-thumbnail :textures="k.textures"/>
				<div class="flex-grow-1">
					<div class="fw-semibold">{{ k.name }}</div>
					<div class="small text-muted-bx" v-if="k.description">{{ k.description }}</div>
				</div>
				<span class="d-flex align-items-center gap-2 text-nowrap" v-if="is_admin">
					<button type="button" class="btn btn-sm btn-outline-primary" @click="edit(k)" :title="'Edit ' + k.name">
						<i class="fa fa-pen"></i>
						<span class="visually-hidden">Edit</span>
					</button>
					<button type="button" class="btn btn-sm btn-outline-danger" :disabled="busy" @click="remove(k)" :title="'Delete ' + k.name">
						<i class="fa fa-trash"></i>
						<span class="visually-hidden">Delete</span>
					</button>
				</span>
			</div>
		</div>
	</div>
	<empty-state icon="cloud-sun" title="No skyboxes defined" v-else/>
</template>

<style scoped>
.active-skybox {
	background-color: var(--bs-tertiary-bg);
}
</style>
