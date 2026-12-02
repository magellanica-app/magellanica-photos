<script setup lang="ts">
// A person as albums are shown: the face as the cover, the name and the number of photos.
import { personName, type Person } from '../lib/people'
import { t } from '../i18n'

defineProps<{ person: Person }>()
</script>

<template>
  <v-card :to="`/people/${person.id}`" variant="flat" border>
    <v-img :src="`/api/v1/people/faces/${person.face}/thumbnail`" :alt="personName(person)" aspect-ratio="1" cover />
    <v-card-item :title="personName(person)" :subtitle="t('common.photos', person.photoCount)" />
  </v-card>
</template>
