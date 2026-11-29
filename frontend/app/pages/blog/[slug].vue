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
const route = useRoute()
const slug = String(route.params.slug || '')
const config = useRuntimeConfig()
const base = String(config.public.apiBase || '').replace(/\/$/, '')
const { data: post, error } = await useFetch<PublicArticle>(`${base}/api/v1/articles/slug/${encodeURIComponent(slug)}`, { key: `post-${slug}` })
useSeoMeta({
  title: () => post.value ? `${post.value.title} | Blog REMA Consultores` : 'Artículo | REMA Consultores',
  description: () => post.value?.subtitle || 'Artículos de REMA Consultores'
})
const displayDate = computed(() => post.value
  ? new Intl.DateTimeFormat('es-MX', { day: 'numeric', month: 'long', year: 'numeric', timeZone: 'UTC' }).format(new Date(post.value.published_at || post.value.created_at))
  : '')
const paragraphs = computed(() => (post.value?.content || '').split(/\n\s*\n/).filter(Boolean))
</script>

<template>
  <main class="article-page">
    <div class="container article-container">
      <NuxtLink class="back-link" to="/#blog">← Volver al blog</NuxtLink>
      <div v-if="error || !post" class="article-not-found">
        <h1>Artículo no encontrado</h1>
        <p>Es posible que se haya cambiado la dirección de esta publicación.</p>
        <NuxtLink class="button button-primary" to="/#blog">Ver blog</NuxtLink>
      </div>
      <article v-else>
        <header class="article-header">
          <h1>{{ post.title }}</h1>
          <p class="article-meta">Publicado por <strong>REMA Consultores</strong> · {{ displayDate }}</p>
          <p class="article-summary">{{ post.subtitle }}</p>
        </header>
        <img class="article-hero" :src="post.cover_url || '/images/blog-finanzas.webp'" :alt="`Portada del artículo: ${post.title}`">
        <div class="article-body">
          <p v-for="(paragraph, i) in paragraphs" :key="i">{{ paragraph }}</p>
        </div>
        <section v-if="post.attachments?.length" class="article-attachments">
          <h2>Archivos relacionados</h2>
          <a v-for="file in post.attachments" :key="file.id" :href="file.url" target="_blank" rel="noopener">
            {{ file.name }}
          </a>
        </section>
        <div class="article-end">
          <p>Publicación de la comunidad. La información no sustituye una consulta profesional.</p>
          <NuxtLink class="button button-outline" to="/#blog">← Ver más publicaciones</NuxtLink>
        </div>
      </article>
    </div>
  </main>
</template>
