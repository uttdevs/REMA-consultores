<template>
  <div class="site-shell">
    <SiteHeader v-if="!route.path.startsWith('/admin')" />
    <NuxtPage />
    <SiteFooter v-if="!route.path.startsWith('/admin')" />
    <ChatWidget v-if="!route.path.startsWith('/admin')" />
  </div>
</template>

<script setup lang="ts">
const route = useRoute()
</script>
