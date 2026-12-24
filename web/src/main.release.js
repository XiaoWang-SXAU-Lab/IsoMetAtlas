import '@fontsource/fira-sans/400.css'
import '@fontsource/fira-sans/500.css'
import '@fontsource/fira-sans/600.css'
import '@fontsource/fira-sans/700.css'
import '@fontsource-variable/fira-code'
import './styles/tokens.css'
import './styles/sidebar.css'
import './styles.css'
import { createApp } from 'vue'
import ReleaseApp from './release/ReleaseApp.vue'

createApp(ReleaseApp).mount('#app')
