<script setup lang="ts">
interface PublicArticle {
  id: string
  slug: string
  title: string
  subtitle: string
  content: string
  cover_url?: string
  published_at?: string
  created_at: string
  attachments: { id: string; name: string; mime_type?: string; url?: string }[]
}

const config = useRuntimeConfig()
const base = String(config.public.apiBase || '').replace(/\/$/, '')
const posts = ref<PublicArticle[]>([])
const pending = ref(true)
const error = ref('')
const current = ref(0)
const visibleCount = ref(3)
let interval: ReturnType<typeof setInterval> | null = null

const shown = computed(() => {
  const list = posts.value
  if (!list.length) return []
  const count = Math.min(visibleCount.value, list.length)
  return Array.from({ length: count }, (_, index) => list[(current.value + index) % list.length]!)
})

function updateWidth() {
  visibleCount.value = window.innerWidth < 650 ? 1 : window.innerWidth < 1000 ? 2 : 3
}

function rotate(delta: number) {
  if (posts.value.length < 2) return
  current.value = (current.value + delta + posts.value.length) % posts.value.length
}

function start() {
  stop()
  if (posts.value.length > 1 && !window.matchMedia('(prefers-reduced-motion: reduce)').matches) {
    interval = setInterval(() => rotate(1), 6500)
  }
}

function stop() {
  if (interval) clearInterval(interval)
  interval = null
}

async function load() {
  pending.value = true
  error.value = ''
  try {
    const response = await $fetch<{ items: PublicArticle[] }>(`${base}/api/v1/articles`)
    posts.value = response.items || []
  } catch {
    posts.value = []
    error.value = 'No se pudieron cargar las publicaciones.'
  } finally {
    pending.value = false
    start()
  }
}

function dateText(value?: string) {
  if (!value) return ''
  return new Intl.DateTimeFormat('es-MX', { day: 'numeric', month: 'long', year: 'numeric', timeZone: 'UTC' })
    .format(new Date(value))
}

onMounted(() => {
  updateWidth()
  window.addEventListener('resize', updateWidth)
  load()
})

onBeforeUnmount(() => {
  stop()
  window.removeEventListener('resize', updateWidth)
})
</script>

<template>
  <section id="blog" class="section section-blog" aria-labelledby="blog-title">
    <div class="container">
      <div class="blog-topline">
        <div>
          <p class="eyebrow">NUESTRO BLOG</p>
          <h2 id="blog-title">Ideas que <span>hacen crecer</span></h2>
          <p class="blog-intro">Análisis, experiencias y recomendaciones de nuestros especialistas.</p>
        </div>
      </div>

      <div class="blog-carousel-toolbar">
        <p class="carousel-caption">Descubre las últimas publicaciones</p>
        <div class="carousel-controls">
          <button type="button" aria-label="Ver artículo anterior" :disabled="posts.length < 2" @click="rotate(-1)">←</button>
          <button type="button" aria-label="Ver artículo siguiente" :disabled="posts.length < 2" @click="rotate(1)">→</button>
        </div>
      </div>

      <p v-if="pending" class="blog-loading" role="status">Cargando publicaciones…</p>
      <p v-else-if="error" class="blog-error" role="alert">{{ error }}</p>
      <div v-else-if="posts.length === 0" class="blog-empty">
        <strong>Próximamente nuevos artículos</strong>
        <span>La sección editorial se actualizará con publicaciones de nuestros especialistas.</span>
      </div>

      <div v-else class="carousel-stage" tabindex="0" aria-label="Carrusel de artículos"
        @mouseenter="stop" @mouseleave="start" @focusin="stop" @focusout="start"
        @keydown.left.prevent="rotate(-1)" @keydown.right.prevent="rotate(1)">
        <div class="blog-carousel-grid" :style="{ '--visible': shown.length }" aria-live="polite">
          <article v-for="post in shown" :key="post.id" class="blog-card">
            <NuxtLink :to="`/blog/${post.slug}`" class="blog-cover" :aria-label="`Leer ${post.title}`">
              <img :src="post.cover_url || '/images/blog-finanzas.webp'" :alt="`Portada de ${post.title}`" loading="lazy">
            </NuxtLink>
            <div class="blog-copy">
              <p class="blog-byline">{{ dateText(post.published_at || post.created_at) }}</p>
              <h3><NuxtLink :to="`/blog/${post.slug}`">{{ post.title }}</NuxtLink></h3>
              <p class="blog-summary">{{ post.subtitle }}</p>
              <NuxtLink class="blog-read-more" :to="`/blog/${post.slug}`">Leer artículo <span aria-hidden="true">→</span></NuxtLink>
            </div>
          </article>
        </div>
      </div>
    </div>
  </section>
</template>
