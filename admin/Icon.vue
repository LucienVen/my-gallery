<script setup lang="ts">
defineProps<{ name: string }>()
const paths: Record<string, string> = {
  grid: 'M3 3h7v7H3z M14 3h7v7h-7z M3 14h7v7H3z M14 14h7v7h-7z',
  list: 'M8 5h13M8 12h13M8 19h13M3 5h1M3 12h1M3 19h1',
  check: 'm5 12 4 4L19 6',
  live: 'M22 12a10 10 0 1 1-20 0 10 10 0 0 1 20 0 M7.5 12l3 3 6-6',
  draft: 'M13 4H5a2 2 0 0 0-2 2v13q0 2 2 2h13q2 0 2-2v-7M10 14l1-4 8-8 3 3-8 8z',
  trash: 'M3 6h18M9 6V3h6v3M5 6l1 15h12l1-15M10 10v7m4-7v7',
  plus: 'M12 4v16M4 12h16',
  minus: 'M4 12h16',
  x: 'M6 6l12 12M18 6 6 18',
  back: 'm15 5-7 7 7 7',
  right: 'm9 5 7 7-7 7',
  down: 'm6 9 6 6 6-6',
  sort: 'M3 5h12M3 11h9M3 17h6M18 5v15m-4-4 4 4 4-4',
  search: 'M18 10a8 8 0 1 1-16 0 8 8 0 1 1 16 0 M16 16l6 6',
  settings:
    'M9 3l.6-1h4.8l.6 3 2 .9 2.7-.9 2.2 4-2 2v2l2 2-2.2 4-2.7-.9-2 .9-.6 3H9.6L9 19l-2-.9-2.7.9-2.2-4 2-2v-2l-2-2 2.2-4 2.7.9L9 5z M15.5 12a3.5 3.5 0 1 1-7 0 3.5 3.5 0 1 1 7 0',
  eye: 'M2 12q10-16 20 0-10 16-20 0 M15.2 12a3.2 3.2 0 1 1-6.4 0 3.2 3.2 0 1 1 6.4 0',
  hide: 'M3 3l18 18M9 5q7-2 13 7l-3 4M6 7l-4 5q6 9 14 6',
  panel: 'M3 4h18v16H3zM15 4v16',
  photo: 'M3 4h18v16H3zM4 17l6-6 5 5 3-3 3 3 M16 8h.1',
  upload: 'M12 16V2m-5 5 5-5 5 5M4 13v8h16v-8',
  mac: 'M3 4h18v13H3zM8 21h8m-4-4v4',
  more: 'M5 12h.1M12 12h.1M19 12h.1',
  up: 'M12 20V4m-6 6 6-6 6 6',
  bottom: 'M12 4v16m-6-6 6 6 6-6',
  restore: 'M3 4v6h6M3 10a9 9 0 1 1 2 8',
}
</script>
<template>
  <svg
    aria-hidden="true"
    viewBox="0 0 24 24"
    fill="none"
    stroke="currentColor"
    :stroke-width="name === 'more' ? 3.4 : 1.75"
    stroke-linecap="round"
    stroke-linejoin="round"
  >
    <path :d="paths[name]" />
  </svg>
</template>
