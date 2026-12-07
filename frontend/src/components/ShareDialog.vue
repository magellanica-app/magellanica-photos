<script setup lang="ts">
import { computed, ref, shallowRef, watch } from 'vue'

import { api, type UserRef, type Visibility } from '../api/client'
import { inBatches } from '../stores/photos'
import { useUsersStore } from '../stores/users'
import { apiError } from '../i18n/apiErrors'
import AppAutocomplete from './AppAutocomplete.vue'
import AppDialog from './AppDialog.vue'
import AppFormGroup from './AppFormGroup.vue'
import { t } from '../i18n'

const open = defineModel<boolean>({ required: true })

// Shares either an album or photos.
const props = defineProps<{ photoIds?: number[]; albumId?: number }>()
const emit = defineEmits<{ done: [] }>()

const users = useUsersStore()

const KEEP = 'keep'

// One album or photo shows its current state. Several photos may differ from
// each other, so the dialog only describes the changes to make.
const single = computed(() => props.albumId !== undefined || props.photoIds?.length === 1)
const title = computed(() => {
  if (props.albumId !== undefined) {
    return t('share.album')
  }
  return single.value ? t('share.photo') : t('share.photos', { n: props.photoIds?.length ?? 0 })
})

const loaded = ref(false)
const error = ref('')
const saving = ref(false)

const initialVisibility = ref<Visibility>('private')
const initialUsers = shallowRef<UserRef[]>([])
const everyone = ref(false)
const chosen = ref<number[]>([])
// The users of an album's share who may add photos to it.
const adding = ref<number[]>([])
// Everyone who sees the album may add to it, whatever the list says.
const membersCanAdd = ref(false)
const initialMembersCanAdd = ref(false)

const visibilityChoice = ref<Visibility | typeof KEEP>(KEEP)
const toRemove = ref<number[]>([])

const visibilityChoices = computed(() => [
  { title: t('share.keep'), value: KEEP },
  { title: t('share.private'), value: 'private' },
  { title: t('share.all'), value: 'all' },
])

// Someone disabled after being given access is not among the recipients, but stays on the list.
const candidates = computed(() => {
  const known = new Set(users.recipients.map((u) => u.id))
  const all = [...users.recipients, ...initialUsers.value.filter((u) => !known.has(u.id))]
  return all.sort((a, b) => a.login.localeCompare(b.login, undefined, { numeric: true }))
})

watch(open, async (isOpen) => {
  if (!isOpen) {
    return
  }
  loaded.value = false
  error.value = ''
  initialVisibility.value = 'private'
  initialUsers.value = []
  everyone.value = false
  chosen.value = []
  adding.value = []
  membersCanAdd.value = false
  initialMembersCanAdd.value = false
  visibilityChoice.value = KEEP
  toRemove.value = []
  await users.load()
  if (single.value) {
    const { data, error: failure } =
      props.albumId !== undefined
        ? await api.GET('/albums/{id}/sharing', { params: { path: { id: props.albumId } } })
        : await api.GET('/photos/{id}/sharing', { params: { path: { id: props.photoIds![0]! } } })
    if (!data) {
      error.value = apiError(failure, t('share.loadFailed'))
      return
    }
    initialVisibility.value = data.visibility
    initialUsers.value = data.users
    everyone.value = data.visibility === 'all'
    chosen.value = data.users.map((u) => u.id)
    adding.value = data.users.filter((u) => u.canAdd).map((u) => u.id)
    initialMembersCanAdd.value = data.membersCanAdd ?? false
    membersCanAdd.value = initialMembersCanAdd.value
  }
  loaded.value = true
})

function change() {
  if (!single.value) {
    return {
      ...(visibilityChoice.value === KEEP ? {} : { visibility: visibilityChoice.value }),
      add: chosen.value,
      remove: toRemove.value,
    }
  }
  const before = new Set(initialUsers.value.map((u) => u.id))
  const after = new Set(chosen.value)
  const visibility: Visibility = everyone.value ? 'all' : 'private'
  const allowed = new Set(initialUsers.value.filter((u) => u.canAdd).map((u) => u.id))
  // An album shared with nobody keeps no right for whoever it is shared with next.
  const members = membersCanAdd.value && (everyone.value || after.size > 0)
  const rights =
    props.albumId === undefined
      ? {}
      : {
          ...(members === initialMembersCanAdd.value ? {} : { membersCanAdd: members }),
          allowAdding: adding.value.filter((id) => after.has(id) && !allowed.has(id)),
          forbidAdding: [...allowed].filter((id) => after.has(id) && !adding.value.includes(id)),
        }
  return {
    ...(visibility === initialVisibility.value ? {} : { visibility }),
    add: chosen.value.filter((id) => !before.has(id)),
    remove: [...before].filter((id) => !after.has(id)),
    ...rights,
  }
}

// The right to add belongs to a person the album is shared with. An album visible to everyone offers
// every user, and the one picked joins the people it is shared with.
const addingChoices = computed(() => (everyone.value ? candidates.value : candidates.value.filter((u) => chosen.value.includes(u.id))))
const allowedToAdd = computed({
  get: () => candidates.value.map((u) => u.id).filter((id) => adding.value.includes(id) && chosen.value.includes(id)),
  set: (ids: number[]) => {
    chosen.value = [...chosen.value, ...ids.filter((id) => !chosen.value.includes(id))]
    adding.value = ids
  },
})

async function save() {
  saving.value = true
  error.value = ''
  try {
    const body = change()
    if (props.albumId !== undefined) {
      const { error: failure } = await api.POST('/albums/{id}/sharing', { params: { path: { id: props.albumId } }, body })
      if (failure) {
        throw new Error(apiError(failure))
      }
    } else {
      await inBatches(props.photoIds ?? [], (batch) => api.POST('/photos/sharing', { body: { ...body, ids: batch } }))
    }
    open.value = false
    emit('done')
  } catch (failure) {
    error.value = apiError((failure as Error).message)
  } finally {
    saving.value = false
  }
}
</script>

<template>
  <AppDialog
    v-model="open"
    :title="title"
    :action="t('common.save')"
    :error="error"
    :loading="saving"
    :disabled="single && !loaded"
    :form="false"
    max-width="480"
    @submit="save"
  >
    <template v-if="single">
      <v-switch v-model="everyone" :label="t('share.everyone')" color="primary" density="compact" hide-details class="mb-4" />
    </template>
    <AppFormGroup v-else v-slot="field" :label="t('share.visibility')">
      <v-select v-bind="field" v-model="visibilityChoice" variant="outlined" :items="visibilityChoices" />
    </AppFormGroup>
    <AppFormGroup v-slot="field" :label="t('share.with')">
      <AppAutocomplete v-bind="field" v-model="chosen" :items="candidates" item-title="login" item-value="id" multiple />
    </AppFormGroup>
    <template v-if="albumId !== undefined && addingChoices.length > 0">
      <v-switch v-model="membersCanAdd" :label="t('share.membersCanAdd')" color="primary" density="compact" hide-details class="mb-4" />
      <AppFormGroup v-if="!membersCanAdd" v-slot="field" :label="t('share.canAdd')">
        <AppAutocomplete v-bind="field" v-model="allowedToAdd" :items="addingChoices" item-title="login" item-value="id" multiple />
      </AppFormGroup>
      <div class="text-medium-emphasis mb-4">{{ t('share.canAddHint') }}</div>
    </template>
    <AppFormGroup v-if="!single" v-slot="field" :label="t('share.stop')">
      <AppAutocomplete v-bind="field" v-model="toRemove" :items="users.everyone" item-title="login" item-value="id" multiple />
    </AppFormGroup>
    <div class="text-medium-emphasis">
      {{ t('share.note') }}
    </div>
  </AppDialog>
</template>
