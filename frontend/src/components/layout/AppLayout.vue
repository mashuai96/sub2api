<template>
  <div class="console-shell min-h-screen bg-gray-50 dark:bg-dark-950" :class="{ 'customer-console': customerWorkspace, 'management-console': managementConsole, 'management-collapsed': managementConsole && sidebarCollapsed }">
    <!-- Sidebar -->
    <AppSidebar :workspace="customerWorkspace" :management="managementConsole" />

    <!-- Main Content Area -->
    <div
      class="relative min-h-screen transition-all duration-300"
      :class="customerWorkspace ? 'workspace-app' : managementConsole ? 'management-app' : [sidebarCollapsed ? 'lg:ml-[72px]' : 'lg:ml-60']"
    >
      <!-- Header -->
      <AppHeader :workspace="customerWorkspace" :management="managementConsole" />

      <!-- Main Content -->
      <main class="min-w-0 p-3 sm:p-5 lg:p-6" :class="{ 'workspace-main': customerWorkspace }">
        <div v-if="workspaceContent && !customerWorkspace" class="customer-console workspace-content" data-workspace-content>
          <slot />
        </div>
        <slot v-else />
      </main>
      <footer v-if="customerWorkspace" class="app-footer"><span>© {{ new Date().getFullYear() }} {{ appStore.siteName }}</span><RouterLink to="/profile">{{ w('账户设置','Account settings') }} ↗</RouterLink></footer>
    </div>
  </div>
</template>

<script setup lang="ts">
import '@/styles/onboarding.css'
import '@/styles/customer-mobile.css'
import '@/styles/customer-workspace.css'
import '@/styles/workspace-prototype.css'
import '@/styles/workspace-integration.css'
import '@/styles/management-console.css'
import '@/styles/console-readability.css'
import '@/styles/customer-console.css'
import { useRoute } from 'vue-router'
import { computed, onMounted, provide } from 'vue'
import { useAppStore } from '@/stores'
import { useAuthStore } from '@/stores/auth'
import { useOnboardingTour } from '@/composables/useOnboardingTour'
import { useOnboardingStore } from '@/stores/onboarding'
import AppSidebar from './AppSidebar.vue'
import AppHeader from './AppHeader.vue'
import { useWorkspaceLabels } from '@/composables/useWorkspaceLabels'
import { customerAppearanceKey, managementAppearanceKey } from '@/composables/consoleAppearance'

defineProps<{ workspaceContent?: boolean }>()

const appStore = useAppStore()
const authStore = useAuthStore()
const { w } = useWorkspaceLabels()
const sidebarCollapsed = computed(() => appStore.sidebarCollapsed)
const isAdmin = computed(() => authStore.user?.role === 'admin')
const route = useRoute()
const customerWorkspace = computed(() => !route.path.startsWith('/admin') && !authStore.isAdmin && !authStore.isObserver)
const managementConsole = computed(() => authStore.isAdmin || authStore.isObserver)
provide(managementAppearanceKey, managementConsole)
provide(customerAppearanceKey, customerWorkspace)

const { replayTour } = useOnboardingTour({
  storageKey: isAdmin.value ? 'admin_guide' : 'user_guide',
  autoStart: true
})

const onboardingStore = useOnboardingStore()

onMounted(() => {
  onboardingStore.setReplayCallback(replayTour)
})

defineExpose({ replayTour })
</script>
