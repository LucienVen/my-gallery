<script setup lang="ts">
import type { Photo } from './draft'
import Icon from './Icon.vue'
defineProps<{ photo?: Photo }>()
</script>
<template>
  <img v-if="photo" :src="photo.thumb" :alt="photo.title" draggable="false" /><span v-else
    ><Icon name="photo"
  /></span>
</template>
