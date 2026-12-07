<template><header class="ws-heading"><div><h1>{{ title }}</h1><p v-if="description">{{ description }}</p></div><div class="ws-actions"><slot /></div></header></template>
<script setup lang="ts">
defineProps<{ title: string; description?: string }>()
</script>
