<script setup lang="ts">
import { computed, onMounted, ref, watch } from 'vue';
import { get_user, set_user_bio } from "../api/user";
import { USER_BIO_MAX_LENGTH, type ErrorResponse } from "../api/types";
import { char_count, markdown } from "../util/markdown";

const props = defineProps<{
	useruid: string;
}>();

const bio = ref("");
const saved_bio = ref("");
const loaded = ref(false);
const preview = ref(false);
const busy = ref(false);
const success = ref(false);
const error = ref("");

const length = computed(() => char_count(bio.value));
const too_long = computed(() => length.value > USER_BIO_MAX_LENGTH);
const changed = computed(() => bio.value != saved_bio.value);

watch(bio, () => success.value = false);

onMounted(async () => {
	const user = await get_user(props.useruid);
	bio.value = saved_bio.value = user.bio ?? "";
	loaded.value = true;
});

async function save() {
	busy.value = true;
	error.value = "";
	try {
		const user = await set_user_bio(props.useruid, bio.value);
		saved_bio.value = user.bio;
		success.value = true;
	} catch (e) {
		error.value = (e as ErrorResponse).message ?? "Saving failed";
	} finally {
		busy.value = false;
	}
}
</script>

<template>
	<p class="text-muted-bx">
		Tell others about yourself and your builds. Shown on your public profile, markdown is supported.
	</p>
	<form @submit.prevent="save">
		<ul class="nav nav-tabs mb-2">
			<li class="nav-item">
				<a class="nav-link" :class="{active: !preview}" href="#" @click.prevent="preview = false">Write</a>
			</li>
			<li class="nav-item">
				<a class="nav-link" :class="{active: preview}" href="#" @click.prevent="preview = true">Preview</a>
			</li>
		</ul>
		<template v-if="!preview">
			<label class="form-label small visually-hidden" for="user-bio">Bio</label>
			<textarea id="user-bio" v-model="bio" rows="8" class="form-control" :class="{'is-invalid': too_long}" :disabled="!loaded"
				placeholder="I mostly build medieval towns and ships…"></textarea>
		</template>
		<div v-else class="markdown-body border rounded p-3" style="min-height: 10rem;">
			<div v-if="bio" v-html="markdown(bio)"></div>
			<span v-else class="text-muted-bx">Nothing to preview</span>
		</div>
		<div class="d-flex flex-wrap align-items-center gap-2 mt-2">
			<span class="small me-auto" :class="too_long ? 'text-danger' : 'text-muted-bx'">
				{{ length }} / {{ USER_BIO_MAX_LENGTH }}
			</span>
			<span class="small text-success" v-if="success"><i class="fa fa-check"></i> Saved</span>
			<span class="small text-danger" v-if="error">{{ error }}</span>
			<button class="btn btn-primary" type="submit" :disabled="!loaded || !changed || too_long || busy">
				<span class="spinner-border spinner-border-sm" v-if="busy"></span>
				Save bio
			</button>
		</div>
	</form>
</template>
