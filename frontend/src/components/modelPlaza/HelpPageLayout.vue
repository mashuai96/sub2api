<template>
  <AppLayout v-if="embedded"><slot /></AppLayout>
  <div v-else class="min-h-screen bg-white dark:bg-dark-950"><PlazaNavBar /><main class="mx-auto max-w-[1440px] px-4 py-6 sm:px-6"><slot /></main></div>
</template>
<script setup lang="ts">
import { computed, onMounted } from 'vue'
import { useRoute } from 'vue-router'
import { useAuthStore } from '@/stores/auth'
import { useAppStore } from '@/stores/app'
import AppLayout from '@/components/layout/AppLayout.vue'
import PlazaNavBar from './PlazaNavBar.vue'
const route = useRoute(), auth = useAuthStore(), app = useAppStore()
const embedded = computed(() => auth.isAuthenticated && route.query.embedded === '1')
onMounted(() => { void app.fetchPublicSettings() })
</script>
