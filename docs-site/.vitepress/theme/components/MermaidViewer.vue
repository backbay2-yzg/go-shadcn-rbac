<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref, watch } from 'vue'
import { useData } from 'vitepress'

const props = defineProps<{
  code: string
}>()

const { isDark } = useData()

const decodedCode = computed(() => {
  try {
    return decodeURIComponent(props.code)
  } catch {
    return props.code
  }
})

const diagramLabel = computed(() => {
  const firstLine = decodedCode.value
    .split(/\r?\n/)
    .map((line) => line.trim())
    .find((line) => line && !line.startsWith('%%')) || ''
  if (/^erDiagram\b/i.test(firstLine)) return 'ER 实体关系图'
  if (/^sequenceDiagram\b/i.test(firstLine)) return 'UML 时序图'
  if (/^stateDiagram/i.test(firstLine)) return '状态机图'
  if (/^mindmap\b/i.test(firstLine)) return '思维导图'
  if (/^classDiagram\b/i.test(firstLine)) return '类图'
  if (/^gantt\b/i.test(firstLine)) return '甘特图'
  if (/^flowchart\b|^graph\b/i.test(firstLine)) return '架构 / 业务流程图'
  return '工程图示'
})

const svgHtml = ref('')
const renderError = ref('')
const loading = ref(true)
const showSource = ref(false)
const inlineScale = ref(1)

// 全屏模态框缩放与拖拽状态
const isFullscreen = ref(false)
const modalScale = ref(1)
const translateX = ref(0)
const translateY = ref(0)
const isDragging = ref(false)
let dragStartX = 0
let dragStartY = 0
let originX = 0
let originY = 0

let mermaidIdCounter = 0

declare global {
  interface Window {
    __rbacMermaidQueue?: Promise<void>
  }
}

function enqueueRender(task: () => Promise<void>) {
  const current = window.__rbacMermaidQueue ?? Promise.resolve()
  const next = current.then(task, task)
  window.__rbacMermaidQueue = next
  return next
}

// Mintlify / shadcn 定制级现代科技蓝灰配色（彻底替换默认紫/黄配色）
function buildThemeVariables(dark: boolean) {
  if (dark) {
    return {
      darkMode: true,
      background: '#0c0d12',
      fontFamily: 'Inter, "PingFang SC", "Hiragino Sans GB", "Microsoft YaHei", sans-serif',
      fontSize: '13.5px',

      primaryColor: '#172554',
      primaryTextColor: '#f1f5f9',
      primaryBorderColor: '#3b82f6',

      secondaryColor: '#162033',
      secondaryTextColor: '#e2e8f0',
      secondaryBorderColor: '#60a5fa',

      tertiaryColor: '#131722',
      tertiaryTextColor: '#cbd5e1',
      tertiaryBorderColor: '#334155',

      lineColor: '#64748b',
      textColor: '#e2e8f0',
      mainBkg: '#172554',
      nodeBorder: '#3b82f6',
      clusterBkg: '#111420',
      clusterBorder: '#334155',
      edgeLabelBackground: '#0f121c',

      // Sequence diagram
      actorBkg: '#172554',
      actorBorder: '#60a5fa',
      actorTextColor: '#f8fafc',
      actorLineColor: '#475569',
      signalColor: '#94a3b8',
      signalTextColor: '#e2e8f0',
      labelBoxBkgColor: '#161b29',
      labelBoxBorderColor: '#334155',
      labelTextColor: '#cbd5e1',
      loopTextColor: '#93c5fd',
      activationBorderColor: '#60a5fa',
      activationBkgColor: '#1e3a5f',
      noteBkgColor: '#1f2335',
      noteBorderColor: '#6366f1',
      noteTextColor: '#e0e7ff',

      // ER diagram
      attributeBackgroundColorOdd: '#111521',
      attributeBackgroundColorEven: '#171d2d',

      // Mindmap & multi-branch palette
      cScale0: '#1d4ed8',
      cScale1: '#0f766e',
      cScale2: '#4338ca',
      cScale3: '#0369a1',
      cScale4: '#6d28d9',
      cScale5: '#047857',
      cScaleLabel0: '#f8fafc',
      cScaleLabel1: '#f8fafc',
      cScaleLabel2: '#f8fafc',
      cScaleLabel3: '#f8fafc',
      cScaleLabel4: '#f8fafc',
      cScaleLabel5: '#f8fafc',
    }
  }

  return {
    darkMode: false,
    background: '#ffffff',
    fontFamily: 'Inter, "PingFang SC", "Hiragino Sans GB", "Microsoft YaHei", sans-serif',
    fontSize: '13.5px',

    primaryColor: '#eff6ff',
    primaryTextColor: '#0f172a',
    primaryBorderColor: '#3b82f6',

    secondaryColor: '#f8fafc',
    secondaryTextColor: '#1e293b',
    secondaryBorderColor: '#6366f1',

    tertiaryColor: '#f8fafc',
    tertiaryTextColor: '#334155',
    tertiaryBorderColor: '#cbd5e1',

    lineColor: '#64748b',
    textColor: '#0f172a',
    mainBkg: '#eff6ff',
    nodeBorder: '#3b82f6',
    clusterBkg: '#f8fafc',
    clusterBorder: '#cbd5e1',
    edgeLabelBackground: '#ffffff',

    // Sequence diagram
    actorBkg: '#eff6ff',
    actorBorder: '#2563eb',
    actorTextColor: '#0f172a',
    actorLineColor: '#94a3b8',
    signalColor: '#475569',
    signalTextColor: '#1e293b',
    labelBoxBkgColor: '#f1f5f9',
    labelBoxBorderColor: '#cbd5e1',
    labelTextColor: '#334155',
    loopTextColor: '#1d4ed8',
    activationBorderColor: '#2563eb',
    activationBkgColor: '#dbeafe',
    noteBkgColor: '#eef2ff',
    noteBorderColor: '#818cf8',
    noteTextColor: '#312e81',

    // ER diagram
    attributeBackgroundColorOdd: '#ffffff',
    attributeBackgroundColorEven: '#f8fafc',

    // Mindmap & multi-branch palette
    cScale0: '#2563eb',
    cScale1: '#0ea5e9',
    cScale2: '#4f46e5',
    cScale3: '#10b981',
    cScale4: '#6366f1',
    cScale5: '#0284c7',
    cScaleLabel0: '#ffffff',
    cScaleLabel1: '#ffffff',
    cScaleLabel2: '#ffffff',
    cScaleLabel3: '#ffffff',
    cScaleLabel4: '#ffffff',
    cScaleLabel5: '#ffffff',
  }
}

async function renderDiagram() {
  if (typeof window === 'undefined') return
  loading.value = true
  renderError.value = ''

  await enqueueRender(async () => {
    try {
      const { default: mermaid } = await import('mermaid')
      mermaid.initialize({
        startOnLoad: false,
        securityLevel: 'loose',
        theme: 'base',
        themeVariables: buildThemeVariables(isDark.value),
        flowchart: {
          htmlLabels: true,
          curve: 'basis',
          padding: 15,
          nodeSpacing: 36,
          rankSpacing: 46,
          useMaxWidth: true,
        },
        sequence: {
          useMaxWidth: true,
          mirrorActors: false,
          boxMargin: 12,
          messageMargin: 36,
        },
        er: {
          useMaxWidth: true,
          entityPadding: 14,
        },
      })
      const uniqueId = `rbac-mermaid-${Date.now()}-${++mermaidIdCounter}`
      const { svg } = await mermaid.render(uniqueId, decodedCode.value)
      svgHtml.value = svg
    } catch (err) {
      renderError.value = err instanceof Error ? err.message : String(err)
    } finally {
      loading.value = false
    }
  })
}

function zoomInline(delta: number) {
  inlineScale.value = Math.min(2.2, Math.max(0.5, Number((inlineScale.value + delta).toFixed(2))))
}

function resetInline() {
  inlineScale.value = 1
}

function openFullscreen() {
  isFullscreen.value = true
  modalScale.value = 1
  translateX.value = 0
  translateY.value = 0
}

function closeFullscreen() {
  isFullscreen.value = false
  isDragging.value = false
}

function zoomModal(delta: number) {
  modalScale.value = Math.min(4, Math.max(0.35, Number((modalScale.value + delta).toFixed(2))))
}

function resetModal() {
  modalScale.value = 1
  translateX.value = 0
  translateY.value = 0
}

function onWheel(e: WheelEvent) {
  e.preventDefault()
  const delta = e.deltaY < 0 ? 0.15 : -0.15
  zoomModal(delta)
}

function onPointerDown(e: PointerEvent) {
  isDragging.value = true
  dragStartX = e.clientX
  dragStartY = e.clientY
  originX = translateX.value
  originY = translateY.value
  ;(e.currentTarget as HTMLElement | null)?.setPointerCapture?.(e.pointerId)
}

function onPointerMove(e: PointerEvent) {
  if (!isDragging.value) return
  translateX.value = originX + (e.clientX - dragStartX)
  translateY.value = originY + (e.clientY - dragStartY)
}

function onPointerUp() {
  isDragging.value = false
}

function onKeydown(e: KeyboardEvent) {
  if (e.key === 'Escape' && isFullscreen.value) {
    closeFullscreen()
  }
}

onMounted(() => {
  renderDiagram()
  window.addEventListener('keydown', onKeydown)
})

onBeforeUnmount(() => {
  window.removeEventListener('keydown', onKeydown)
})

watch([isDark, decodedCode], () => {
  renderDiagram()
})
</script>

<template>
  <div class="mermaid-card">
    <div class="mermaid-toolbar">
      <span class="mermaid-toolbar-title">
        <span class="mermaid-badge-dot" />
        <span>{{ diagramLabel }}</span>
      </span>
      <div class="mermaid-toolbar-actions">
        <template v-if="!showSource && svgHtml">
          <button type="button" class="mermaid-btn" title="缩小" @click="zoomInline(-0.15)">−</button>
          <button type="button" class="mermaid-btn mermaid-btn-pct" title="还原比例" @click="resetInline">
            {{ Math.round(inlineScale * 100) }}%
          </button>
          <button type="button" class="mermaid-btn" title="放大" @click="zoomInline(0.15)">+</button>
          <button
            type="button"
            class="mermaid-btn mermaid-btn-primary"
            title="全屏放大并拖拽查看"
            @click="openFullscreen"
          >
            全屏放大
          </button>
        </template>
        <button type="button" class="mermaid-btn" @click="showSource = !showSource">
          {{ showSource ? '返回图表' : '源码' }}
        </button>
      </div>
    </div>

    <pre v-if="showSource" class="mermaid-source"><code>{{ decodedCode }}</code></pre>

    <div v-else class="mermaid-stage">
      <div v-if="loading" class="mermaid-loading">图表渲染中...</div>
      <div v-else-if="renderError" class="mermaid-error">
        <strong>图表渲染异常：</strong>{{ renderError }}
        <pre class="mermaid-source"><code>{{ decodedCode }}</code></pre>
      </div>
      <div
        v-else
        class="mermaid-svg-wrap"
        :style="{ transform: `scale(${inlineScale})` }"
        v-html="svgHtml"
      />
    </div>

    <Teleport to="body">
      <div v-if="isFullscreen" class="mermaid-modal-backdrop" @click.self="closeFullscreen">
        <div class="mermaid-modal-header">
          <span class="mermaid-modal-title">
            <span class="mermaid-badge-dot" />
            <span>{{ diagramLabel }}</span>
            <span class="mermaid-modal-hint">滚轮缩放 · 左键拖拽平移 · 双击还原 · ESC 关闭</span>
          </span>
          <div class="mermaid-toolbar-actions">
            <button type="button" class="mermaid-btn" @click="zoomModal(-0.2)">缩小</button>
            <button type="button" class="mermaid-btn mermaid-btn-pct" @click="resetModal">
              {{ Math.round(modalScale * 100) }}%
            </button>
            <button type="button" class="mermaid-btn" @click="zoomModal(0.2)">放大</button>
            <button type="button" class="mermaid-btn mermaid-btn-primary" @click="closeFullscreen">关闭</button>
          </div>
        </div>
        <div
          class="mermaid-modal-body"
          :class="{ 'is-dragging': isDragging }"
          @wheel="onWheel"
          @pointerdown="onPointerDown"
          @pointermove="onPointerMove"
          @pointerup="onPointerUp"
          @pointercancel="onPointerUp"
          @dblclick="resetModal"
        >
          <div
            class="mermaid-modal-canvas"
            :style="{
              transform: `translate(${translateX}px, ${translateY}px) scale(${modalScale})`,
            }"
            v-html="svgHtml"
          />
        </div>
      </div>
    </Teleport>
  </div>
</template>
