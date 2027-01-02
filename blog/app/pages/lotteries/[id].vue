<script setup lang="ts">
definePageMeta({
  showSidebar: false,
  key: route => route.path,
  validate: route => /^[1-9]\d{0,9}$/.test(String(route.params.id)),
});

const route = useRoute();
</script>

<template>
  <FeaturesLotteryCard :id="Number(route.params.id)" />
</template>
