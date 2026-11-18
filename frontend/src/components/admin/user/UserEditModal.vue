<template>
  <BaseDialog
    :show="show"
    :title="t('admin.users.editUser')"
    width="normal"
    @close="$emit('close')"
  >
    <form v-if="user" id="edit-user-form" @submit.prevent="handleUpdateUser" class="space-y-5">
      <div>
        <label class="input-label">{{ t('admin.users.email') }}</label>
        <input v-model="form.email" type="email" class="input" />
      </div>
      <div>
        <label class="input-label">{{ t('admin.users.password') }}</label>
        <div class="flex gap-2">
          <div class="relative flex-1">
            <input v-model="form.password" type="text" class="input pr-10" :placeholder="t('admin.users.enterNewPassword')" />
            <button v-if="form.password" type="button" @click="copyPassword" class="absolute right-2 top-1/2 -translate-y-1/2 rounded-lg p-1 transition-colors hover:bg-gray-100 dark:hover:bg-dark-700" :class="passwordCopied ? 'text-green-500' : 'text-gray-400'">
              <svg v-if="passwordCopied" class="h-4 w-4" fill="none" stroke="currentColor" viewBox="0 0 24 24" stroke-width="2"><path stroke-linecap="round" stroke-linejoin="round" d="M5 13l4 4L19 7" /></svg>
              <svg v-else class="h-4 w-4" fill="none" stroke="currentColor" viewBox="0 0 24 24" stroke-width="1.5"><path stroke-linecap="round" stroke-linejoin="round" d="M15.666 3.888A2.25 2.25 0 0013.5 2.25h-3c-1.03 0-1.9.693-2.166 1.638m7.332 0c.055.194.084.4.084.612v0a.75.75 0 01-.75.75H9a.75.75 0 01-.75-.75v0c0-.212.03-.418.084-.612m7.332 0c.646.049 1.288.11 1.927.184 1.1.128 1.907 1.077 1.907 2.185V19.5a2.25 2.25 0 01-2.25 2.25H6.75A2.25 2.25 0 014.5 19.5V6.257c0-1.108.806-2.057 1.907-2.185a48.208 48.208 0 011.927-.184" /></svg>
            </button>
          </div>
          <button type="button" @click="generatePassword" class="btn btn-secondary px-3">
            <Icon name="refresh" size="md" />
          </button>
        </div>
      </div>
      <div>
        <label class="input-label">{{ t('admin.users.username') }}</label>
        <input v-model="form.username" type="text" class="input" />
      </div>
      <div>
        <label class="input-label">{{ t('admin.users.form.roleLabel') }}</label>
        <Select
          v-model="form.role"
          :options="roleOptions"
          :searchable="false"
        />
      </div>
      <ObserverGroupSelector v-if="form.role === 'observer'" v-model="form.observer_group_ids" />
      <fieldset v-if="promotingObserver" class="space-y-3 rounded-lg border border-gray-200 p-4 dark:border-dark-600" data-test="observer-setup">
        <legend class="px-1 text-sm font-medium">{{ t('admin.users.observerSetup.title') }}</legend>
        <label class="flex items-start gap-2 text-sm">
          <input v-model="observerSetup.create_dedicated_group" :disabled="authStore.isSimpleMode" type="checkbox" class="mt-1" data-test="observer-create-group" />
          <span>{{ t('admin.users.observerSetup.createGroup') }}<span class="input-hint block">{{ t(authStore.isSimpleMode ? 'admin.users.observerSetup.simpleModeHint' : 'admin.users.observerSetup.createGroupHint') }}</span></span>
        </label>
        <label class="flex items-start gap-2 text-sm">
          <input v-model="observerSetup.revoke_public_groups" type="checkbox" class="mt-1" data-test="observer-revoke-public" />
          <span>{{ t('admin.users.observerSetup.revokePublic') }}<span class="input-hint block">{{ t('admin.users.observerSetup.revokePublicHint') }}</span></span>
        </label>
        <label class="flex items-start gap-2 text-sm">
          <input v-model="observerSetup.grant_resources" type="checkbox" class="mt-1" data-test="observer-grant-resources" />
          <span>{{ t('admin.users.observerSetup.grantResources') }}<span class="input-hint block">{{ t('admin.users.observerSetup.grantResourcesHint') }}</span></span>
        </label>
        <p class="input-hint">{{ t('admin.users.observerSetup.onceHint') }}</p>
      </fieldset>
      <div>
        <label class="input-label">{{ t('admin.users.notes') }}</label>
        <textarea v-model="form.notes" rows="3" class="input"></textarea>
      </div>
      <div v-if="authStore.isAdmin" data-testid="user-usage-view">
        <fieldset :disabled="usageViewLoading || usageViewError || submitting">
          <legend class="input-label">{{ t('usageView.title') }}</legend>
          <div class="grid grid-cols-1 gap-1 rounded-lg bg-gray-100 p-1 sm:grid-cols-3 dark:bg-dark-800">
            <label v-for="option in usageViewOptions" :key="option.value" class="relative min-w-0 cursor-pointer rounded-md px-3 py-2 text-center text-sm focus-within:ring-2 focus-within:ring-primary-500" :class="form.usage_view === option.value ? 'bg-white font-medium text-primary-700 shadow-sm dark:bg-dark-700 dark:text-primary-300' : 'text-gray-600 dark:text-gray-400'">
              <input v-model="form.usage_view" type="radio" name="user-usage-view" class="sr-only" :value="option.value" />
              {{ option.label }}
            </label>
          </div>
        </fieldset>
        <p v-if="usageViewLoading" role="status" class="input-hint">{{ t('usageView.loading') }}</p>
        <div v-else-if="usageViewError" role="alert" class="mt-2 flex items-center gap-2 text-sm text-red-600 dark:text-red-400">
          <span>{{ t('usageView.loadError') }}</span>
          <button type="button" class="btn btn-secondary p-2" :title="t('usageView.retry')" :aria-label="t('usageView.retry')" @click="loadUsageView"><Icon name="refresh" size="sm" /></button>
        </div>
      </div>
      <div>
        <label class="input-label">{{ t('admin.users.columns.concurrency') }}</label>
        <input
          v-model.number="form.concurrency"
          type="number"
          min="0"
          step="1"
          class="input"
          :placeholder="t('admin.users.form.concurrencyPlaceholder')"
          data-test="concurrency-input"
        />
        <p class="input-hint">{{ t('admin.users.form.concurrencyHint') }}</p>
      </div>
      <div>
        <label class="input-label">{{ t('admin.users.form.rpmLimit') }}</label>
        <input
          v-model.number="form.rpm_limit"
          type="number"
          min="0"
          step="1"
          class="input"
          :placeholder="t('admin.users.form.rpmLimitPlaceholder')"
        />
        <p class="input-hint">{{ t('admin.users.form.rpmLimitHint') }}</p>
      </div>
      <ModerationUserPanel v-if="show && user && authStore.isAdmin" :key="user.id" :user-id="user.id" />
      <UserAttributeForm v-model="form.customAttributes" :user-id="user?.id" />
    </form>
    <template #footer>
      <div class="flex justify-end gap-3">
        <button @click="$emit('close')" type="button" class="btn btn-secondary">{{ t('common.cancel') }}</button>
        <button type="submit" form="edit-user-form" :disabled="submitting || (authStore.isAdmin && (usageViewLoading || usageViewError))" class="btn btn-primary">
          {{ submitting ? t('admin.users.updating') : t('common.update') }}
        </button>
      </div>
    </template>
  </BaseDialog>

  <!-- 角色提升为管理员时后端要求 step-up 2FA，弹出 TOTP 验证后自动重试 -->
  <TotpStepUpDialog :controller="stepUp" />
</template>

<script setup lang="ts">
import { computed, ref, reactive, watch, onBeforeUnmount } from 'vue'
import { useI18n } from 'vue-i18n'
import { useAppStore } from '@/stores/app'
import { useAuthStore } from '@/stores/auth'
import { useUsageViewStore } from '@/stores/usageView'
import { useClipboard } from '@/composables/useClipboard'
import { adminAPI } from '@/api/admin'
import { isUsageViewPreference, type UsageViewPreferenceMode } from '@/api/usageView'
import type { AdminUser, ObserverSetupOptions, UpdateUserRequest, UserAttributeValuesMap } from '@/types'
import ObserverGroupSelector from './ObserverGroupSelector.vue'
import ModerationUserPanel from '@/components/admin/moderation/ModerationUserPanel.vue'
import BaseDialog from '@/components/common/BaseDialog.vue'
import Select from '@/components/common/Select.vue'
import UserAttributeForm from '@/components/user/UserAttributeForm.vue'
import Icon from '@/components/icons/Icon.vue'
import { useStepUp, isStepUpBlocked, isStepUpCancelled, stepUpBlockReason } from '@/composables/useStepUp'
import TotpStepUpDialog from '@/components/auth/TotpStepUpDialog.vue'

const props = defineProps<{ show: boolean, user: AdminUser | null }>()
const emit = defineEmits(['close', 'success'])
const { t } = useI18n(); const appStore = useAppStore(); const { copyToClipboard } = useClipboard()
const authStore = useAuthStore()
const usageViewStore = useUsageViewStore()
const usageViewLoading = ref(false)
const usageViewError = ref(false)
const savedUsageView = ref<UsageViewPreferenceMode>('default')
let usageViewRevision = 0
let pendingUserUpdate: { userId: number; promise: Promise<AdminUser> } | null = null
const usageViewOptions = computed(() => [
  { value: 'default', label: t('usageView.default') },
  { value: 'legacy_2_19_4', label: t('usageView.legacy') },
  { value: 'latest', label: t('usageView.latest') }
])

const submitting = ref(false); const passwordCopied = ref(false)
const observerSetup = reactive<ObserverSetupOptions>({ create_dedicated_group: false, revoke_public_groups: false, grant_resources: false })
const observerPromotionSaved = ref(false)
const promotingObserver = computed(() => !!props.user && props.user.role !== 'observer' && form.role === 'observer' && !observerPromotionSaved.value)
const resetObserverSetup = () => Object.assign(observerSetup, { create_dedicated_group: false, revoke_public_groups: false, grant_resources: false })
const roleOptions = computed(() => [
  { value: 'user', label: t('admin.users.roles.user') },
  { value: 'observer', label: t('admin.users.roles.observer') },
  { value: 'admin', label: t('admin.users.roles.admin') }
])
const form = reactive({
  email: '',
  password: '',
  username: '',
  notes: '',
  role: 'user' as AdminUser['role'],
  observer_group_ids: [] as number[],
  concurrency: 1,
  rpm_limit: 0,
  usage_view: 'default' as UsageViewPreferenceMode,
  customAttributes: {} as UserAttributeValuesMap
})

async function loadUsageView() {
  const userId = props.user?.id
  if (!props.show || !userId || !authStore.isAdmin) return
  const revision = ++usageViewRevision
  usageViewLoading.value = true
  usageViewError.value = false
  try {
    // A reopened editor must not read the preference before its earlier save commits.
    if (pendingUserUpdate?.userId === userId) {
      try { await pendingUserUpdate.promise } catch { /* Reload the last committed value after a failed save. */ }
      if (revision !== usageViewRevision || !props.show || props.user?.id !== userId) return
    }
    const preference = await adminAPI.users.getUsageView(userId)
    if (!isUsageViewPreference(preference)) throw new Error('Invalid usage view')
    if (revision === usageViewRevision && props.user?.id === userId) {
      form.usage_view = preference.mode
      savedUsageView.value = preference.mode
    }
  } catch {
    if (revision === usageViewRevision) usageViewError.value = true
  } finally {
    if (revision === usageViewRevision) usageViewLoading.value = false
  }
}

watch(() => props.user, (u) => {
  resetObserverSetup()
  observerPromotionSaved.value = false
  if (u) {
    Object.assign(form, { email: u.email, password: '', username: u.username || '', notes: u.notes || '', role: u.role || 'user', observer_group_ids: [...(u.observer_group_ids || [])], concurrency: u.concurrency, rpm_limit: u.rpm_limit ?? 0, customAttributes: {} })
    passwordCopied.value = false
  }
}, { immediate: true })
watch(() => [props.show, props.user?.id] as const, () => {
  usageViewRevision++
  usageViewLoading.value = false
  usageViewError.value = false
  form.usage_view = 'default'
  void loadUsageView()
}, { immediate: true })
onBeforeUnmount(() => { usageViewRevision++ })
watch(() => props.show, () => { resetObserverSetup(); observerPromotionSaved.value = false })
watch(() => form.role, () => resetObserverSetup())

const generatePassword = () => {
  const chars = 'ABCDEFGHJKLMNPQRSTUVWXYZabcdefghjkmnpqrstuvwxyz23456789!@#$%^&*'
  let p = ''; for (let i = 0; i < 16; i++) p += chars.charAt(Math.floor(Math.random() * chars.length))
  form.password = p
}
const copyPassword = async () => {
  if (form.password && await copyToClipboard(form.password, t('admin.users.passwordCopied'))) {
    passwordCopied.value = true; setTimeout(() => passwordCopied.value = false, 2000)
  }
}
const stepUp = useStepUp()

const handleUpdateUser = async () => {
  if (!props.user || submitting.value) return
  if (authStore.isAdmin && (usageViewLoading.value || usageViewError.value)) return
  if (!form.email.trim()) {
    appStore.showError(t('admin.users.emailRequired'))
    return
  }
  // 0 = 不限制，与网关 (AcquireUserSlot: maxConcurrency <= 0) 和批量改限额一致
  if (!Number.isInteger(form.concurrency) || form.concurrency < 0) {
    appStore.showError(t('admin.users.concurrencyNonNegative'))
    return
  }
  if (promotingObserver.value && observerSetup.create_dedicated_group && !form.username.trim()) {
    appStore.showError(t('admin.users.observerSetup.usernameRequired'))
    return
  }
  const userId = props.user.id
  const editRevision = usageViewRevision
  const customAttributes = { ...form.customAttributes }
  submitting.value = true
  try {
    const data: UpdateUserRequest = { email: form.email, username: form.username, notes: form.notes, role: form.role, observer_group_ids: form.observer_group_ids, concurrency: form.concurrency, rpm_limit: form.rpm_limit }
    if (authStore.isAdmin && form.usage_view !== savedUsageView.value) data.usage_view = form.usage_view
    if (promotingObserver.value && Object.values(observerSetup).some(Boolean)) data.observer_setup = { ...observerSetup }
    if (form.password.trim()) data.password = form.password.trim()
    // 提升为管理员属敏感操作：后端返回 STEP_UP_REQUIRED 时弹 TOTP 验证并重试
    pendingUserUpdate = { userId, promise: stepUp.run(() => adminAPI.users.update(userId, data)) }
    const updated = await pendingUserUpdate.promise
    if (data.usage_view && userId === authStore.user?.id) await usageViewStore.load()
    if (!props.show || props.user?.id !== userId || usageViewRevision !== editRevision) return
    if (data.usage_view) savedUsageView.value = data.usage_view
    // Attribute updates use a separate request. Keep committed group grants and
    // concurrency if that request fails and the administrator retries the form.
    form.observer_group_ids = [...(updated.observer_group_ids ?? form.observer_group_ids)]
    form.concurrency = updated.concurrency ?? form.concurrency
    if (form.role === 'observer') observerPromotionSaved.value = true
    resetObserverSetup()
    if (Object.keys(customAttributes).length > 0) await adminAPI.userAttributes.updateUserAttributeValues(userId, customAttributes)
    if (!props.show || props.user?.id !== userId || usageViewRevision !== editRevision) return
    appStore.showSuccess(t('admin.users.userUpdated'))
    emit('success'); emit('close')
  } catch (e: any) {
    if (!props.show || props.user?.id !== userId || usageViewRevision !== editRevision) return
    if (isStepUpCancelled(e)) {
      // 用户主动取消二次验证：静默返回，表单保持打开。
    } else if (isStepUpBlocked(e)) {
      appStore.showError(
        stepUpBlockReason(e) === 'STEP_UP_ADMIN_API_KEY_FORBIDDEN'
          ? t('stepUp.adminApiKeyForbidden')
          : t('stepUp.notEnabled')
      )
    } else {
      appStore.showError(e?.message || t('admin.users.failedToUpdate'))
    }
  } finally { pendingUserUpdate = null; submitting.value = false }
}
</script>
