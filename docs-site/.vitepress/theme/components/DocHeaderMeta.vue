<script setup lang="ts">
import { computed, nextTick, onMounted, ref, watch } from 'vue'
import { useData, useRoute } from 'vitepress'

const { frontmatter, page, site } = useData()
const route = useRoute()

const wordCount = ref(0)
const readingMinutes = ref(1)
const diagramCount = ref(0)

type SectionKey =
  | 'getting-started'
  | 'architecture'
  | 'database'
  | 'modules'
  | 'development'
  | 'operations'
  | 'reference'
  | 'default'

const SECTION_MAP: Record<SectionKey, { label: string; key: SectionKey }> = {
  'getting-started': { label: '零基础入门', key: 'getting-started' },
  architecture: { label: '架构与框架设计', key: 'architecture' },
  database: { label: '数据库与表关系', key: 'database' },
  modules: { label: '功能模块详解', key: 'modules' },
  development: { label: '开发实战指南', key: 'development' },
  operations: { label: '部署运维与排错', key: 'operations' },
  reference: { label: '术语与参考资料', key: 'reference' },
  default: { label: '官方文档', key: 'default' },
}

const sectionInfo = computed(() => {
  const base = site.value.base || '/'
  const rel = base !== '/' && route.path.startsWith(base) ? route.path.slice(base.length) : route.path
  const seg = (rel.replace(/^\/+/, '').split('/')[0] || 'default') as SectionKey
  return SECTION_MAP[seg] ?? SECTION_MAP.default
})

const shortTitle = computed(() => {
  const raw = page.value.title || ''
  return raw.replace(/^\d+\.\d+\s*/, '')
})

function measureArticle() {
  if (typeof document === 'undefined') return
  const docEl = document.querySelector('.vp-doc')
  if (!docEl) return

  const clone = docEl.cloneNode(true) as HTMLElement
  clone.querySelectorAll('.mermaid-card, .doc-meta-bar, pre, style, script').forEach((el) => el.remove())
  const text = (clone.textContent || '').replace(/\s+/g, ' ').trim()
  const zhChars = (text.match(/[\u4e00-\u9fa5]/g) || []).length
  const enWords = (text.replace(/[\u4e00-\u9fa5]/g, ' ').match(/[A-Za-z0-9_]+/g) || []).length
  const total = zhChars + enWords

  wordCount.value = total
  readingMinutes.value = Math.max(1, Math.ceil(total / 380))
  diagramCount.value = docEl.querySelectorAll('.mermaid-card').length
}

onMounted(() => {
  nextTick(() => setTimeout(measureArticle, 60))
})

watch(
  () => route.path,
  () => {
    nextTick(() => setTimeout(measureArticle, 80))
  }
)
</script>

<template>
  <div v-if="frontmatter.layout !== 'home'" class="doc-meta-bar">
    <div class="doc-breadcrumb">
      <span class="doc-section-pill">
        <!-- Lucide-style crisp 14px vector icon per section -->
        <svg
          v-if="sectionInfo.key === 'getting-started'"
          class="doc-icon"
          viewBox="0 0 24 24"
          fill="none"
          stroke="currentColor"
          stroke-width="2"
          stroke-linecap="round"
          stroke-linejoin="round"
        >
          <path d="M2 3h6a4 4 0 0 1 4 4v14a3 3 0 0 0-3-3H2z" />
          <path d="M22 3h-6a4 4 0 0 0-4 4v14a3 3 0 0 1 3-3h7z" />
        </svg>
        <svg
          v-else-if="sectionInfo.key === 'architecture'"
          class="doc-icon"
          viewBox="0 0 24 24"
          fill="none"
          stroke="currentColor"
          stroke-width="2"
          stroke-linecap="round"
          stroke-linejoin="round"
        >
          <polygon points="12 2 2 7 12 12 22 7 12 2" />
          <polyline points="2 17 12 22 22 17" />
          <polyline points="2 12 12 17 22 12" />
        </svg>
        <svg
          v-else-if="sectionInfo.key === 'database'"
          class="doc-icon"
          viewBox="0 0 24 24"
          fill="none"
          stroke="currentColor"
          stroke-width="2"
          stroke-linecap="round"
          stroke-linejoin="round"
        >
          <ellipse cx="12" cy="5" rx="9" ry="3" />
          <path d="M3 5v14a9 3 0 0 0 18 0V5" />
          <path d="M3 12a9 3 0 0 0 18 0" />
        </svg>
        <svg
          v-else-if="sectionInfo.key === 'modules'"
          class="doc-icon"
          viewBox="0 0 24 24"
          fill="none"
          stroke="currentColor"
          stroke-width="2"
          stroke-linecap="round"
          stroke-linejoin="round"
        >
          <rect width="7" height="7" x="3" y="3" rx="1" />
          <rect width="7" height="7" x="14" y="3" rx="1" />
          <rect width="7" height="7" x="14" y="14" rx="1" />
          <rect width="7" height="7" x="3" y="14" rx="1" />
        </svg>
        <svg
          v-else-if="sectionInfo.key === 'development'"
          class="doc-icon"
          viewBox="0 0 24 24"
          fill="none"
          stroke="currentColor"
          stroke-width="2"
          stroke-linecap="round"
          stroke-linejoin="round"
        >
          <polyline points="16 18 22 12 16 6" />
          <polyline points="8 6 2 12 8 18" />
        </svg>
        <svg
          v-else-if="sectionInfo.key === 'operations'"
          class="doc-icon"
          viewBox="0 0 24 24"
          fill="none"
          stroke="currentColor"
          stroke-width="2"
          stroke-linecap="round"
          stroke-linejoin="round"
        >
          <rect width="20" height="8" x="2" y="2" rx="2" ry="2" />
          <rect width="20" height="8" x="2" y="14" rx="2" ry="2" />
          <line x1="6" x2="6.01" y1="6" y2="6" />
          <line x1="6" x2="6.01" y1="18" y2="18" />
        </svg>
        <svg
          v-else
          class="doc-icon"
          viewBox="0 0 24 24"
          fill="none"
          stroke="currentColor"
          stroke-width="2"
          stroke-linecap="round"
          stroke-linejoin="round"
        >
          <path d="m19 21-7-4-7 4V5a2 2 0 0 1 2-2h10a2 2 0 0 1 2 2v16z" />
        </svg>
        <span>{{ sectionInfo.label }}</span>
      </span>
      <span class="doc-breadcrumb-sep">/</span>
      <span class="doc-breadcrumb-title">{{ shortTitle }}</span>
    </div>

    <div v-if="wordCount > 0" class="doc-stats">
      <span class="doc-stat-chip">
        <svg class="doc-icon" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round">
          <circle cx="12" cy="12" r="10" />
          <polyline points="12 6 12 12 16 14" />
        </svg>
        <span>预计阅读 {{ readingMinutes }} 分钟</span>
      </span>
      <span class="doc-stat-chip">
        <svg class="doc-icon" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round">
          <path d="M14.5 2H6a2 2 0 0 0-2 2v16a2 2 0 0 0 2 2h12a2 2 0 0 0 2-2V7.5L14.5 2z" />
          <polyline points="14 2 14 8 20 8" />
          <line x1="16" x2="8" y1="13" y2="13" />
          <line x1="16" x2="8" y1="17" y2="17" />
        </svg>
        <span>约 {{ wordCount.toLocaleString() }} 字</span>
      </span>
      <span v-if="diagramCount > 0" class="doc-stat-chip doc-stat-chip-accent">
        <svg class="doc-icon" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round">
          <rect x="16" y="16" width="6" height="6" rx="1" />
          <rect x="2" y="16" width="6" height="6" rx="1" />
          <rect x="9" y="2" width="6" height="6" rx="1" />
          <path d="M5 16v-3a1 1 0 0 1 1-1h12a1 1 0 0 1 1 1v3" />
          <path d="M12 12V8" />
        </svg>
        <span>含 {{ diagramCount }} 张图示</span>
      </span>
    </div>
  </div>
</template>
