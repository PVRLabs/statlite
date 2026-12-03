<script setup lang="ts">
const route = useRoute()
const { data } = await useFetch(route.query.http === '1'
  ? `http://127.0.0.1:${process.env.NITRO_PORT}/api/case?kind=ok`
  : '/api/case?kind=ok')
</script>
<template><main>{{ data }}</main></template>
