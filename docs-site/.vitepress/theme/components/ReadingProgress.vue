<script setup lang="ts">
import { onBeforeUnmount, onMounted, ref, watch } from 'vue'
import { useData, useRoute } from 'vitepress'

const { frontmatter } = useData()
const route = useRoute()
const progress = ref(0)

function updateProgress() {
  if (typeof window === 'undefined') return
  const docEl = document.documentElement
  const scrollTop = window.scrollY || docEl.scrollTop
  const scrollable = docEl.scrollHeight - window.innerHeight
  if (scrollable <= 20) {
    progress.value = 0
    return
  }
  progress.value = Math.min(100, Math.max(0, (scrollTop / scrollable) * 100))
}

onMounted(() => {
  updateProgress()
  window.addEventListener('scroll', updateProgress, { passive: true })
  window.addEventListener('resize', updateProgress, { passive: true })
})

onBeforeUnmount(() => {
  window.removeEventListener('scroll', updateProgress)
  window.removeEventListener('resize', updateProgress)
})

watch(
  () => route.path,
  () => {
    progress.value = 0
    requestAnimationFrame(updateProgress)
  }
)
</script>

<template>
  <div
    v-if="frontmatter.layout !== 'home'"
    class="reading-progress-track"
    aria-hidden="true"
  >
    <div class="reading-progress-bar" :style="{ width: `${progress}%` }" />
  </div>
</template>
