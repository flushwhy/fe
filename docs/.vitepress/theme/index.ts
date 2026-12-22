import DefaultTheme from 'vitepress/theme'
import CommandDemo from './CommandDemo.vue'
import './custom.css'

export default {
  extends: DefaultTheme,
  enhanceApp({ app }) {
    app.component('CommandDemo', CommandDemo)
  },
}
