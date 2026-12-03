<script setup lang="ts">
const token = useState('cache-proof', () => Math.random().toString(36).slice(2))
</script>
<template><main :data-render-token="token">Cached SSR fixture</main></template>
