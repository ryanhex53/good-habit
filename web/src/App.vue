<script setup lang="ts">
import ToastHost from './components/ui/ToastHost.vue'
import DialogHost from './components/ui/DialogHost.vue'
import AchievementCelebrationHost from './components/AchievementCelebrationHost.vue'
</script>

<template>
  <RouterView />
  <ToastHost />
  <AchievementCelebrationHost />
  <DialogHost />
</template>
