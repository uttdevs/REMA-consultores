export default defineNuxtPlugin({
  name: 'rema-scroll-restoration',
  enforce: 'post',
  setup() {
    if ('scrollRestoration' in window.history) {
      window.history.scrollRestoration = 'manual'
    }
  }
})
