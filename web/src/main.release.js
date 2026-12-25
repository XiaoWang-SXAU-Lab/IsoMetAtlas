import '@fontsource-variable/inter'
import '@fontsource-variable/jetbrains-mono'
import './styles/tokens.css'
import './styles/sidebar.css'
import './styles.css'
import { createApp } from 'vue'
import ReleaseApp from './release/ReleaseApp.vue'

createApp(ReleaseApp).mount('#app')
