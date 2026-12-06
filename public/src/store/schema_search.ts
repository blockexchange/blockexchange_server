import { reactive } from 'vue';

// search form state, survives navigating away from the search page
export default reactive({
	keywords: "",
	tag_name: "",
	mod_name: "",
	// size preset key, see SchemaSearch.vue
	size: "",
	// size ranges in nodes, "" for no bound
	min_footprint: "",
	max_footprint: "",
	min_height: "",
	max_height: "",
	// "" (newest first), "volume_asc" or "volume_desc"
	sort: ""
});
