import '@fontsource/fira-sans/400.css'
import '@fontsource/fira-sans/400-italic.css'
import '@fontsource/fira-sans/600.css'
import '@fontsource/fira-sans/800.css'
import '@fontsource/alfa-slab-one/400.css'
import { defineWebApplication, Extension, AppMenuItemExtension } from '@opencloud-eu/web-pkg'
import { urlJoin } from '@opencloud-eu/web-client'
import { computed } from 'vue'
import { RouteRecordRaw } from 'vue-router'
import App from './App.vue'
import './calino.css'

const appId = 'books'

export default defineWebApplication({
  setup() {
    const appInfo = {
      id: appId,
      name: 'Books',
      icon: 'book-open',
      color: 'var(--oc-role-secondary)'
    }
    const routes: RouteRecordRaw[] = [
      {
        path: '/',
        name: 'books-root',
        component: App,
        meta: { authContext: 'user', title: 'Books' }
      }
    ]
    const extensions = computed<Extension[]>(() => {
      const menuItems: AppMenuItemExtension[] = [
        {
          id: `app.${appId}.menuItem`,
          type: 'appMenuItem',
          label: () => appInfo.name,
          color: appInfo.color,
          icon: appInfo.icon,
          path: urlJoin(appId),
          priority: 14
        }
      ]
      return [...menuItems]
    })
    return { appInfo, routes, extensions }
  }
})
