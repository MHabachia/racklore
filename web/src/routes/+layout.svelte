<script lang="ts">
	import '@fontsource-variable/ibm-plex-sans/standard.css';
	import '@fontsource/ibm-plex-mono/latin-400.css';
	import '@fontsource/ibm-plex-mono/latin-500.css';
	import '../app.css';
	import { getLocale } from '#lib/paraglide/runtime.js';
	let { children } = $props();
	document.documentElement.lang = getLocale();
</script>

{@render children()}
