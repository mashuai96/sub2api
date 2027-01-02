<template>
  <AccountsView v-if="route.query.full === '1'" />
  <MobileLayout v-else><CompactTable /></MobileLayout>
</template>
<script setup lang="ts">
import { defineAsyncComponent } from 'vue'
import { useRoute } from 'vue-router'
import MobileLayout from '@/components/layout/AppLayout.vue'
import CompactTable from './CompactTable.vue'
const route = useRoute()
const AccountsView = defineAsyncComponent(() => import('@/views/admin/AccountsView.vue'))
</script>
