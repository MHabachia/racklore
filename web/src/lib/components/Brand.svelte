<script lang="ts">
	let { size = 26 }: { size?: number } = $props();
</script>

<!-- Dasselbe Zeichen wie static/favicon.svg: ein R aus Rack-Einschüben. -->
<span class="brand">
	<svg viewBox="0 0 32 32" width={size} height={size} aria-hidden="true">
		<rect width="32" height="32" rx="7" fill="var(--tape)" />
		<path fill="var(--tape-ink)" d="M7 6h13.500a4.500 4.500 0 0 1 4.500 4.500V12H7zM7 13.500h18a4.500 4.500 0 0 1-4.500 5H7zM7 20.500h5.500V26H7zM16.200 20.500h5.300L25.500 26h-5.700z" />
		<circle cx="20.500" cy="9" r="1.500" fill="var(--tape)" />
	</svg>Racklore
</span>

<style>
	.brand { display: inline-flex; align-items: center; gap: 9px; font-size: 16px; font-weight: 650; letter-spacing: -0.01em; }
</style>
