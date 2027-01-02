<template>
  <component v-if="full" :is="full" />
  <MobileLayout v-else><CompactTable :key="route.path"/></MobileLayout>
</template>
<script setup lang="ts">
import {computed,defineAsyncComponent, type Component} from 'vue'
import {useRoute} from 'vue-router'
import MobileLayout from '@/components/layout/AppLayout.vue'
import CompactTable from './CompactTable.vue'
const route=useRoute()
const views:Record<string,Component>={
  '/admin/users':defineAsyncComponent(()=>import('@/views/admin/UsersView.vue')),
  '/admin/accounts':defineAsyncComponent(()=>import('@/views/admin/AccountsView.vue')),
  '/admin/orders':defineAsyncComponent(()=>import('@/views/admin/orders/AdminOrdersView.vue')),
  '/admin/usage':defineAsyncComponent(()=>import('@/views/admin/UsageView.vue')),
  '/admin/pelican-tests':defineAsyncComponent(()=>import('@/views/admin/PelicanTestsView.vue')),
  '/monitor':defineAsyncComponent(()=>import('@/views/user/ChannelStatusView.vue'))
}
const full=computed(()=>route.query.full==='1'?views[route.path]:null)
</script>
