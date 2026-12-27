<script setup lang="ts">
import Icon from './Icon.vue'
const cols = defineModel<number>({ required: true })
</script>
<template>
  <div class="row">
    <Icon name="minus" /><input
      aria-label="缩略图大小"
      type="range"
      min="1"
      max="4"
      :value="6 - cols"
      @input="cols = 6 - Number(($event.target as HTMLInputElement).value)"
    /><Icon name="plus" />
  </div>
</template>
