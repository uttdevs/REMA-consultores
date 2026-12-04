import type { RouterOptions } from '@nuxt/schema'

export default <RouterOptions>{
  scrollBehavior(to, from, savedPosition) {
    if (import.meta.server) return

    if (from.matched.length === 0) {
      return { top: 0, left: 0, behavior: 'instant' }
    }

    if (savedPosition) {
      return savedPosition
    }

    // Los enlaces explícitos a secciones conservan la navegación interna.
    if (to.hash) {
      return new Promise(resolve => {
        requestAnimationFrame(() => {
          const element = document.getElementById(decodeURIComponent(to.hash.slice(1)))
          if (!element) {
            resolve({ top: 0, left: 0, behavior: 'auto' })
            return
          }

          const header = document.querySelector<HTMLElement>('.site-header')
          const offset = (header?.getBoundingClientRect().height || 91) + 18
          resolve({
            top: Math.max(0, element.getBoundingClientRect().top + window.scrollY - offset),
            left: 0,
            behavior: 'smooth'
          })
        })
      })
    }

    if (to.path !== from.path) {
      return { top: 0, left: 0, behavior: 'instant' }
    }

    return false
  }
}
