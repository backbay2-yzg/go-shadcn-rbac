import type { Theme } from 'vitepress'
import DefaultTheme from 'vitepress/theme'
import 'virtual:group-icons.css'
import Layout from './Layout.vue'
import MermaidViewer from './components/MermaidViewer.vue'
import './custom.css'

export default {
  extends: DefaultTheme,
  Layout,
  enhanceApp({ app }) {
    app.component('MermaidViewer', MermaidViewer)
  },
} satisfies Theme
