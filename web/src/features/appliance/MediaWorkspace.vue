<script setup lang="ts">
import LibraryWorkspace from './LibraryWorkspace.vue'
defineEmits<{ close: [] }>()
</script>
<template>
  <LibraryWorkspace kind="media" />
</template>
