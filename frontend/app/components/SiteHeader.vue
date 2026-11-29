<script setup lang="ts">
const route = useRoute()
const menuOpen = ref(false)
const activeSection = ref('inicio')
const links = [
  { to: '/#inicio', label: 'Inicio', id: 'inicio' },
  { to: '/#nosotros', label: 'Quiénes somos', id: 'nosotros' },
  { to: '/#servicios', label: 'Servicios', id: 'servicios' },
  { to: '/#blog', label: 'Blog', id: 'blog' },
  { to: '/#contacto', label: 'Contacto', id: 'contacto' }
]

let scrollFrame = 0
let programmaticTarget: string | null = null

const sectionIds = ['inicio', 'nosotros', 'servicios', 'blog', 'contacto']

function headerOffset() {
  const header = document.querySelector<HTMLElement>('.site-header')
  return (header?.getBoundingClientRect().height || 91) + 18
}

function updateActiveSection() {
  if (window.scrollY <= 16) {
    activeSection.value = 'inicio'
    return
  }

  const referenceLine = window.scrollY + headerOffset() + Math.min(window.innerHeight * 0.22, 180)
  let current = 'inicio'

  for (const id of sectionIds) {
    const section = document.getElementById(id)
    if (section) {
      const documentTop = section.getBoundingClientRect().top + window.scrollY
      if (documentTop <= referenceLine) current = id
    }
  }
  activeSection.value = current
}

function scheduleActiveUpdate() {
  if (scrollFrame) cancelAnimationFrame(scrollFrame)
  scrollFrame = requestAnimationFrame(() => {
    scrollFrame = 0
    if (!programmaticTarget) updateActiveSection()
  })
}

function onScroll() {
  if (programmaticTarget) {
    const id = programmaticTarget
    const targetTop = id === 'inicio' ? 0 : getSectionTop(id)
    if (targetTop !== null && Math.abs(window.scrollY - targetTop) <= 3) {
      programmaticTarget = null
      activeSection.value = id
    }
    return
  }
  scheduleActiveUpdate()
}

function onResize() {
  scheduleActiveUpdate()
}

function onManualScroll() {
  programmaticTarget = null
}

function onManualKey(event: KeyboardEvent) {
  if (['ArrowDown', 'ArrowUp', 'PageDown', 'PageUp', 'Home', 'End', ' '].includes(event.key)) {
    onManualScroll()
  }
}

function getSectionTop(id: string) {
  const section = document.getElementById(id)
  if (!section) return null
  return Math.max(0, section.getBoundingClientRect().top + window.scrollY - headerOffset())
}

async function scrollToSection(id: string) {
  if (id === 'inicio') {
    await navigateTo('/')
    window.scrollTo({ top: 0, behavior: 'smooth' })
  } else {
    await navigateTo(`/#${id}`)
  }
  activeSection.value = id
  menuOpen.value = false
}

watch(() => route.fullPath, async () => {
  menuOpen.value = false
})

onMounted(async () => {
  updateActiveSection()
  window.addEventListener('scroll', onScroll, { passive: true })
  window.addEventListener('resize', onResize)
  window.addEventListener('wheel', onManualScroll, { passive: true })
  window.addEventListener('touchstart', onManualScroll, { passive: true })
  window.addEventListener('pointerdown', onManualScroll, { passive: true })
  window.addEventListener('keydown', onManualKey)
})

onBeforeUnmount(() => {
  window.removeEventListener('scroll', onScroll)
  window.removeEventListener('resize', onResize)
  window.removeEventListener('wheel', onManualScroll)
  window.removeEventListener('touchstart', onManualScroll)
  window.removeEventListener('pointerdown', onManualScroll)
  window.removeEventListener('keydown', onManualKey)
  if (scrollFrame) cancelAnimationFrame(scrollFrame)
})
</script>

<template>
  <header class="site-header">
    <div class="container header-content">
      <NuxtLink to="/" class="logo-link" aria-label="REMA Consultores, inicio">
        <img src="/images/logo-rema-original.png" alt="REMA Consultores" width="112" height="92">
      </NuxtLink>
      <nav class="nav-desktop" aria-label="Navegación principal">
        <button v-for="item in links" :key="item.to" type="button" :class="{ active: activeSection === item.id }" :aria-current="activeSection === item.id ? 'page' : undefined" @click="scrollToSection(item.id)">
          {{ item.label }}
        </button>
      </nav>
      <div class="mobile-nav-wrap">
        <button class="nav-toggle" type="button" :aria-expanded="menuOpen" aria-controls="mobile-navigation" @click="menuOpen = !menuOpen">
          <span aria-hidden="true">☰</span> Menú
        </button>
        <nav v-if="menuOpen" id="mobile-navigation" class="nav-mobile" aria-label="Navegación móvil">
          <button v-for="item in links" :key="item.to" type="button" :class="{ active: activeSection === item.id }" :aria-current="activeSection === item.id ? 'page' : undefined" @click="scrollToSection(item.id)">
            {{ item.label }}
          </button>
        </nav>
      </div>
    </div>
  </header>
</template>
