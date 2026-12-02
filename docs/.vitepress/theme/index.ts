import DefaultTheme from 'vitepress/theme'
import Layout from './Layout.vue'
import '@fontsource/ibm-plex-mono/400.css'
import '@fontsource/ibm-plex-mono/400-italic.css'
import '@fontsource/ibm-plex-mono/500.css'
import './custom.css'

export default {
  extends: DefaultTheme,
  Layout,
}
