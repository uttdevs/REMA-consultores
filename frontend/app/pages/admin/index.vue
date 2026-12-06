<script setup lang="ts">
definePageMeta({ middleware: 'admin' })
useSeoMeta({ title: 'Panel administrativo | REMA Consultores', robots: 'noindex,nofollow' })

const api = useAdminApi()
const auth = useState('admin-auth', () => ({ user: null as AdminUser | null, checked: false }))
const user = computed(() => auth.value.user)
const section = ref<'resumen' | 'almacenamiento' | 'articulos' | 'actividad' | 'usuarios'>('resumen')
const mobileMenuOpen = ref(false)
const content = ref<{ carpetas: StorageFolder[]; archivos: StorageFile[] }>({ carpetas: [], archivos: [] })
const breadcrumbs = ref<{ id: string; nombre: string }[]>([{ id: 'raiz', nombre: 'Raíz' }])
const currentFolderId = computed(() => breadcrumbs.value[breadcrumbs.value.length - 1]?.id || 'raiz')
const loading = ref(false)
const downloadingFileId = ref<string | null>(null)
const storageError = ref('')
const notice = ref('')
const viewMode = ref<'grid' | 'list'>('grid')
const showCreateModal = ref(false)
const folderName = ref('')
const showUploadModal = ref(false)
const uploadFiles = ref<{ file: File; status: 'pendiente' | 'subiendo' | 'confirmando' | 'completo' | 'error'; progress: number; message: string }[]>([])
const activeModal = ref<'rename' | 'move' | 'delete-file' | 'delete-folder' | null>(null)
const selectedFile = ref<StorageFile | null>(null)
const selectedFolder = ref<StorageFolder | null>(null)
const confirmRecursiveDelete = ref(false)
const renameValue = ref('')
const moveDestination = ref('')
const activity = ref<StorageActivity[]>([])
const activityTotal = ref(0)
const activityPage = ref(1)
const activityType = ref('')
const activityUser = ref('')
const activityLoading = ref(false)
const articles = ref<Article[]>([])
const articlesLoading = ref(false)
const showArticleModal = ref(false)
const editingArticle = ref<Article | null>(null)
const savingArticle = ref(false)
const articleToast = ref<{ kind: 'success' | 'error'; title: string; message: string; status?: string } | null>(null)
let articleToastTimer: ReturnType<typeof setTimeout> | undefined
const availableFiles = ref<StorageFile[]>([])
const filePickerOpen = ref(false)
const filePickerMode = ref<'cover' | 'attachments'>('attachments')
const articleForm = reactive({
  title: '',
  subtitle: '',
  content: '',
  cover_file_id: null as string | null,
  attachment_ids: [] as string[],
  status: 'draft' as 'draft' | 'published'
})

onMounted(() => loadContent())

async function loadContent() {
  loading.value = true
  storageError.value = ''
  try {
    content.value = await api.content(currentFolderId.value)
  } catch (error: any) {
    storageError.value = apiError(error, 'No se pudo consultar el contenido del almacenamiento.')
  } finally {
    loading.value = false
  }
}

function apiError(error: any, fallback: string) {
  return error?.data?.error?.message || error?.data?.statusMessage || error?.statusMessage || error?.message || fallback
}

function errorStatus(error: any): number | undefined {
  const status = Number(error?.statusCode ?? error?.status ?? error?.response?.status)
  return Number.isFinite(status) && status > 0 ? status : undefined
}

function uploadError(error: any, stage: 'preparando' | 'put' | 'confirmando') {
  const status = errorStatus(error)
  if (stage === 'confirmando') {
    if (status === 404) return 'El PUT terminó, pero R2 no encontró el objeto esperado al confirmarlo (HTTP 404).'
    if (status === 409) return 'El PUT terminó, pero tamaño o MIME del objeto no coincide con lo solicitado (HTTP 409).'
    if (status === 502) return 'El PUT terminó, pero el backend no pudo verificar el objeto en R2 (HTTP 502).'
    if (status !== undefined && status >= 500) return `El PUT terminó, pero el backend no pudo completar la confirmación (HTTP ${status}); revisa los registros del API.`
  }
  return apiError(error, 'No se pudo completar la subida.')
}

function enterFolder(folder: StorageFolder) {
  breadcrumbs.value.push({ id: folder.id, nombre: folder.nombre })
  loadContent()
}

function navigateBreadcrumb(index: number) {
  breadcrumbs.value = breadcrumbs.value.slice(0, index + 1)
  loadContent()
}

async function createFolder() {
  const nombre = folderName.value.trim()
  if (!nombre) return
  try {
    await api.createFolder(nombre, currentFolderId.value === 'raiz' ? null : currentFolderId.value)
    showCreateModal.value = false
    folderName.value = ''
    notice.value = 'Carpeta creada correctamente.'
    await loadContent()
  } catch (error: any) {
    storageError.value = apiError(error, 'No se pudo crear la carpeta.')
  }
}

function chooseFiles(event: Event) {
  const input = event.target as HTMLInputElement
  uploadFiles.value = Array.from(input.files || []).map(file => ({
    file,
    status: 'pendiente',
    progress: 0,
    message: 'Esperando'
  }))
  showUploadModal.value = true
  input.value = ''
}

function openUploadModal() {
  const input = document.getElementById('admin-file-input') as HTMLInputElement | null
  input?.click()
}

async function uploadSelectedFiles() {
  for (const item of uploadFiles.value) {
    if (item.status === 'completo') continue
    if (item.file.size > 100 * 1024 * 1024) {
      item.status = 'error'
      item.message = 'Supera el límite de 100 MB.'
      continue
    }
    const contentType = (item.file.type.split(';', 1)[0] || '').trim().toLowerCase()
    const allowedTypes = [
      'application/pdf', 'image/jpeg', 'image/png', 'image/webp', 'text/plain',
      'application/vnd.openxmlformats-officedocument.wordprocessingml.document'
    ]
    if (!allowedTypes.includes(contentType)) {
      item.status = 'error'
      item.message = 'El tipo de archivo no está permitido.'
      continue
    }
    let fileId: string | null = null
    let stage: 'preparando' | 'put' | 'confirmando' = 'preparando'
    try {
      const response = await api.requestUpload(item.file.name, currentFolderId.value === 'raiz' ? null : currentFolderId.value, contentType, item.file.size)
      fileId = response.archivo_id
      stage = 'put'
      item.status = 'subiendo'
      item.message = 'Subiendo a R2…'
      await putToR2(response.url_subida, item.file, contentType, item)
      stage = 'confirmando'
      item.status = 'confirmando'
      item.message = 'Verificando subida…'
      await api.confirmUpload(response.archivo_id)
      item.status = 'completo'
      item.progress = 100
      item.message = 'Subida completada.'
    } catch (error: any) {
      item.status = 'error'
      item.message = uploadError(error, stage)
      if (fileId) {
        try {
          await api.cancelUpload(fileId)
          item.message += ' La cancelación quedó registrada; el backend repetirá la limpieza después de que expire la URL temporal y conservará el registro durante una hora de estabilidad.'
        } catch (cleanupError: any) {
          if (errorStatus(cleanupError) === 404) {
            item.message += ' La API respondió 404 al cancelar; puede estar desactualizada y el intento podría seguir pendiente. Reinicia o actualiza el backend y verifica el almacenamiento.'
          } else if (errorStatus(cleanupError) === 502) {
            item.message += ` No se pudo borrar el objeto ahora: ${apiError(cleanupError, 'error de limpieza')}. La cancelación quedó registrada y el backend reintentará después de que expire la URL, durante una hora de estabilidad.`
          } else {
            item.message += ` No se pudo limpiar el intento temporal: ${apiError(cleanupError, 'error de limpieza')}`
          }
        }
      }
    }
  }
  await loadContent()
}

function putToR2(url: string, file: File, contentType: string, item: (typeof uploadFiles.value)[number]) {
  return new Promise<void>((resolve, reject) => {
    const xhr = new XMLHttpRequest()
    xhr.open('PUT', url)
    xhr.setRequestHeader('Content-Type', contentType)
    xhr.upload.onprogress = event => {
      if (event.lengthComputable) item.progress = Math.round((event.loaded / event.total) * 100)
    }
    xhr.onload = () => {
      if (xhr.status >= 200 && xhr.status < 300) resolve()
      else if (xhr.status === 403) reject(new Error('R2 respondió HTTP 403 (acceso denegado). Comprueba que la URL no haya expirado y que Content-Type coincida con el valor firmado; revisa también los permisos del token.'))
      else if (xhr.status === 404) reject(new Error('R2 respondió HTTP 404. Comprueba el nombre del bucket y el endpoint configurados en el backend.'))
      else reject(new Error(`R2 respondió HTTP ${xhr.status} durante el PUT.`))
    }
    xhr.onerror = () => reject(new Error('El navegador no recibió una respuesta HTTP para el PUT. Puede ser una preflight/CORS, DNS, TLS o un problema de red; revisa en DevTools > Network las solicitudes OPTIONS y PUT. Este error por sí solo no confirma que CORS sea la causa.'))
    xhr.send(file)
  })
}

async function downloadFile(file: StorageFile) {
  if (downloadingFileId.value) return
  downloadingFileId.value = file.id
  storageError.value = ''
  try {
    const response = await api.download(file.id)
    const anchor = document.createElement('a')
    anchor.href = response.url_descarga
    anchor.download = file.nombre
    anchor.rel = 'noopener'
    document.body.appendChild(anchor)
    anchor.click()
    anchor.remove()
  } catch (error: any) {
    storageError.value = apiError(error, 'No se pudo generar la descarga.')
  } finally {
    downloadingFileId.value = null
  }
}

function openRename(file: StorageFile) {
  selectedFile.value = file
  renameValue.value = file.nombre
  activeModal.value = 'rename'
}

async function renameFile() {
  if (!selectedFile.value) return
  try {
    await api.updateFile(selectedFile.value.id, { nombre: renameValue.value.trim() })
    activeModal.value = null
    selectedFile.value = null
    await loadContent()
  } catch (error: any) {
    storageError.value = apiError(error, 'No se pudo renombrar el archivo.')
  }
}

function openMove(file: StorageFile) {
  selectedFile.value = file
  moveDestination.value = file.carpeta_padre_id || ''
  activeModal.value = 'move'
}

async function moveFile() {
  if (!selectedFile.value) return
  try {
    await api.updateFile(selectedFile.value.id, moveDestination.value
      ? { carpeta_padre_id: moveDestination.value }
      : { carpeta_padre_id: null })
    activeModal.value = null
    selectedFile.value = null
    await loadContent()
  } catch (error: any) {
    storageError.value = apiError(error, 'No se pudo mover el archivo.')
  }
}

function openDeleteFile(file: StorageFile) {
  selectedFile.value = file
  activeModal.value = 'delete-file'
}

async function deleteFile() {
  if (!selectedFile.value) return
  try {
    await api.deleteFile(selectedFile.value.id)
    activeModal.value = null
    selectedFile.value = null
    notice.value = 'Archivo eliminado.'
    await loadContent()
  } catch (error: any) {
    storageError.value = apiError(error, 'No se pudo eliminar el archivo.')
  }
}

function openDeleteFolder(folder: StorageFolder) {
  selectedFolder.value = folder
  confirmRecursiveDelete.value = false
  activeModal.value = 'delete-folder'
}

async function deleteFolder(recursive: boolean) {
  if (!selectedFolder.value) return
  if (recursive && !confirmRecursiveDelete.value) return
  try {
    await api.deleteFolder(selectedFolder.value.id, recursive)
    activeModal.value = null
    selectedFolder.value = null
    confirmRecursiveDelete.value = false
    notice.value = 'Carpeta eliminada.'
    await loadContent()
  } catch (error: any) {
    storageError.value = apiError(error, 'No se pudo eliminar la carpeta.')
  }
}

async function loadActivity() {
  if (user.value?.rol !== 'admin') return
  activityLoading.value = true
  try {
    const response = await api.activity(activityUser.value, activityType.value, activityPage.value)
    activity.value = response.items
    activityTotal.value = response.total
  } catch (error: any) {
    storageError.value = apiError(error, 'No se pudo consultar la actividad.')
  } finally {
    activityLoading.value = false
  }
}

async function changeSection(next: 'resumen' | 'almacenamiento' | 'articulos' | 'actividad' | 'usuarios') {
  if (next === 'articulos' && user.value?.rol === 'empleado') return
  if ((next === 'actividad' || next === 'usuarios') && user.value?.rol !== 'admin') return
  section.value = next
  mobileMenuOpen.value = false
  if (next === 'actividad') await loadActivity()
  if (next === 'articulos') await loadArticles()
}

async function logout() {
  try {
    await api.logout()
  } catch {}
  auth.value = { user: null, checked: true }
  await navigateTo('/admin/login')
}

function formatDate(value: string) {
  return new Intl.DateTimeFormat('es-MX', { dateStyle: 'medium', timeStyle: 'short' }).format(new Date(value))
}

async function loadArticles() {
  articlesLoading.value = true
  try {
    articles.value = (await api.articles()).items
  } catch (error: any) {
    storageError.value = apiError(error, 'No se pudieron consultar los artículos.')
  } finally {
    articlesLoading.value = false
  }
}

async function openArticleModal(article?: Article) {
  editingArticle.value = article || null
  articleForm.title = article?.title || ''
  articleForm.subtitle = article?.subtitle || ''
  articleForm.content = article?.content || ''
  articleForm.cover_file_id = article?.cover_file_id || null
  articleForm.attachment_ids = article?.attachments.map(file => file.id) || []
  articleForm.status = article?.status || 'draft'
  try {
    availableFiles.value = (await api.availableFiles()).archivos
  } catch (error: any) {
    storageError.value = apiError(error, 'No se pudieron consultar los archivos de R2.')
  }
  showArticleModal.value = true
}

async function saveArticle() {
  if (savingArticle.value) return
  savingArticle.value = true
  try {
    let saved: Article
    const creating = !editingArticle.value
    if (editingArticle.value) {
      saved = await api.updateArticle(editingArticle.value.id, { ...articleForm })
    } else {
      saved = await api.createArticle({ ...articleForm })
    }
    showArticleModal.value = false
    editingArticle.value = null
    showArticleToast(saved, creating)
    try {
      await loadArticles()
    } catch (error: any) {
      storageError.value = apiError(error, 'El artículo se guardó, pero no se pudo actualizar la lista.')
    }
  } catch (error: any) {
    showArticleToastError(apiError(error, 'No se pudo guardar el artículo.'))
  } finally {
    savingArticle.value = false
  }
}

function showArticleToast(article: Article, creating: boolean) {
  const published = article.status === 'published'
  articleToast.value = published
    ? {
        kind: 'success',
        title: creating ? '¡Artículo creado correctamente!' : '¡Artículo actualizado correctamente!',
        message: `El artículo "${article.title}" se ha publicado correctamente.`,
        status: 'Publicado'
      }
    : {
        kind: 'success',
        title: creating ? '¡Borrador guardado!' : '¡Borrador actualizado!',
        message: `El artículo "${article.title}" se ha guardado correctamente y todavía no es visible públicamente.`,
        status: 'Borrador'
      }
  scheduleArticleToastDismissal()
}

function showArticleToastError(message: string) {
  articleToast.value = { kind: 'error', title: 'No se pudo guardar el artículo', message }
  scheduleArticleToastDismissal()
}

function scheduleArticleToastDismissal() {
  if (articleToastTimer) clearTimeout(articleToastTimer)
  articleToastTimer = setTimeout(() => {
    articleToast.value = null
    articleToastTimer = undefined
  }, 5000)
}

function closeArticleToast() {
  if (articleToastTimer) clearTimeout(articleToastTimer)
  articleToastTimer = undefined
  articleToast.value = null
}

function openFilePicker(mode: 'cover' | 'attachments') {
  filePickerMode.value = mode
  filePickerOpen.value = true
}

function toggleAttachment(file: StorageFile) {
  const index = articleForm.attachment_ids.indexOf(file.id)
  if (index >= 0) articleForm.attachment_ids.splice(index, 1)
  else articleForm.attachment_ids.push(file.id)
}

function selectCover(file: StorageFile) {
  articleForm.cover_file_id = file.id
  filePickerOpen.value = false
}

async function publishArticle(article: Article) {
  try {
    await api.publishArticle(article.id)
    notice.value = 'Artículo publicado.'
    await loadArticles()
  } catch (error: any) {
    storageError.value = apiError(error, 'No se pudo publicar el artículo.')
  }
}

async function unpublishArticle(article: Article) {
  try {
    await api.unpublishArticle(article.id)
    notice.value = 'Artículo despublicado.'
    await loadArticles()
  } catch (error: any) {
    storageError.value = apiError(error, 'No se pudo despublicar el artículo.')
  }
}

async function deleteArticle(article: Article) {
  if (!window.confirm(`¿Eliminar el artículo "${article.title}"? Esta acción no elimina los archivos de R2.`)) return
  try {
    await api.deleteArticle(article.id)
    notice.value = 'Artículo eliminado.'
    await loadArticles()
  } catch (error: any) {
    storageError.value = apiError(error, 'No se pudo eliminar el artículo.')
  }
}

function coverName() {
  return availableFiles.value.find(file => file.id === articleForm.cover_file_id)?.nombre || ''
}
function formatSize(bytes: number | null) {
  if (bytes == null) return '—'
  if (bytes < 1024) return `${bytes} B`
  if (bytes < 1024 * 1024) return `${(bytes / 1024).toFixed(1)} KB`
  return `${(bytes / 1024 / 1024).toFixed(1)} MB`
}
function fileIcon(file: StorageFile) {
  if (file.mime_type?.startsWith('image/')) return '▧'
  if (file.mime_type === 'application/pdf') return '▤'
  if (file.mime_type?.includes('word')) return 'W'
  return '◇'
}
</script>

<template>
  <div class="admin-shell">
    <div v-if="articleToast" class="article-toast" :class="`article-toast-${articleToast.kind}`" role="status" aria-live="polite">
      <span class="article-toast-icon" aria-hidden="true">{{ articleToast.kind === 'success' ? '✓' : '!' }}</span>
      <div class="article-toast-content">
        <strong>{{ articleToast.title }}</strong>
        <span>{{ articleToast.message }}</span>
        <b v-if="articleToast.status">Estado: {{ articleToast.status }}</b>
      </div>
      <button type="button" class="article-toast-close" aria-label="Cerrar notificación" @click="closeArticleToast">×</button>
    </div>
    <aside class="admin-sidebar" :class="{ open: mobileMenuOpen }" aria-label="Navegación administrativa">
      <NuxtLink class="admin-brand" to="/" aria-label="Ir al sitio público">
        <img src="/images/logo-rema-original.png" alt="REMA Consultores" width="82" height="68">
        <span>Panel administrativo</span>
      </NuxtLink>
      <nav class="admin-nav">
        <button type="button" :class="{ active: section === 'resumen' }" @click="changeSection('resumen')"><span>◫</span> Resumen</button>
        <button type="button" :class="{ active: section === 'almacenamiento' }" @click="changeSection('almacenamiento')"><span>▦</span> Almacenamiento</button>
        <button v-if="user?.rol !== 'empleado'" type="button" :class="{ active: section === 'articulos' }" @click="changeSection('articulos')"><span>▧</span> Gestión de artículos</button>
        <button v-if="user?.rol === 'admin'" type="button" :class="{ active: section === 'actividad' }" @click="changeSection('actividad')"><span>◷</span> Actividad</button>
        <button v-if="user?.rol === 'admin'" type="button" :class="{ active: section === 'usuarios' }" @click="changeSection('usuarios')"><span>♙</span> Gestión de usuarios</button>
      </nav>
      <button class="admin-logout" type="button" @click="logout"><span>↪</span> Cerrar sesión</button>
    </aside>

    <div class="admin-main">
      <header class="admin-header">
        <button class="admin-menu-toggle" type="button" :aria-expanded="mobileMenuOpen" @click="mobileMenuOpen = !mobileMenuOpen">☰</button>
        <div>
          <p>REMA Consultores</p>
          <strong>{{ user?.nombre || 'Usuario' }}</strong>
        </div>
        <span class="admin-role">{{ user?.rol }}</span>
      </header>

      <main class="admin-content">
        <p v-if="notice" class="admin-notice" role="status">{{ notice }}</p>
        <p v-if="storageError" class="admin-error" role="alert">{{ storageError }}</p>

        <template v-if="section === 'resumen'">
          <div class="admin-page-heading">
            <div><p class="eyebrow">PANEL GENERAL</p><h1>Resumen</h1></div>
          </div>
          <div class="admin-summary-grid">
            <article><span>▦</span><div><strong>{{ content.carpetas.length }}</strong><p>Carpetas en la ubicación actual</p></div></article>
            <article><span>◇</span><div><strong>{{ content.archivos.length }}</strong><p>Archivos en la ubicación actual</p></div></article>
            <article><span>◷</span><div><strong>{{ user?.rol === 'admin' ? activity.length : '—' }}</strong><p>{{ user?.rol === 'admin' ? 'Movimientos recientes disponibles' : 'Actividad exclusiva de administrador' }}</p></div></article>
          </div>
          <section class="admin-panel-section">
            <div class="admin-section-heading"><h2>Archivos recientes</h2><button type="button" class="admin-text-button" @click="changeSection('almacenamiento')">Abrir explorador →</button></div>
            <div v-if="loading" class="admin-empty">Cargando información…</div>
            <div v-else-if="content.archivos.length === 0" class="admin-empty">No hay archivos en la ubicación actual.</div>
            <div v-else class="admin-recent-list">
              <button v-for="file in content.archivos.slice(0, 6)" :key="file.id" type="button" @click="changeSection('almacenamiento')">
                <span class="admin-file-icon">{{ fileIcon(file) }}</span>
                <span><strong>{{ file.nombre }}</strong><small>{{ formatSize(file.tamano_bytes) }} · {{ formatDate(file.creado_en) }}</small></span>
              </button>
            </div>
          </section>
        </template>

        <template v-if="section === 'almacenamiento'">
          <div class="admin-page-heading storage-heading">
            <div><p class="eyebrow">ARCHIVOS PRIVADOS</p><h1>Almacenamiento</h1></div>
            <div class="admin-heading-actions">
              <button type="button" class="admin-secondary-button" @click="showCreateModal = true">＋ Nueva carpeta</button>
              <input id="admin-file-input" class="sr-only" type="file" multiple @change="chooseFiles">
              <button type="button" class="admin-primary-button" @click="openUploadModal">↑ Subir archivos</button>
            </div>
          </div>

          <nav class="admin-breadcrumb" aria-label="Ruta de carpetas">
            <button v-for="(crumb, index) in breadcrumbs" :key="crumb.id" type="button" @click="navigateBreadcrumb(index)">
              {{ crumb.nombre }} <span v-if="index < breadcrumbs.length - 1">/</span>
            </button>
          </nav>

          <div class="admin-toolbar">
            <button type="button" :class="{ active: viewMode === 'grid' }" aria-label="Vista de cuadrícula" @click="viewMode = 'grid'">▦</button>
            <button type="button" :class="{ active: viewMode === 'list' }" aria-label="Vista de lista" @click="viewMode = 'list'">☷</button>
          </div>

          <div v-if="loading" class="admin-empty">Cargando contenido…</div>
          <div v-else-if="content.carpetas.length === 0 && content.archivos.length === 0" class="admin-empty">
            <strong>Esta carpeta está vacía</strong>
            <span>Crea una carpeta o sube el primer archivo.</span>
          </div>

          <div v-else :class="viewMode === 'grid' ? 'admin-file-grid' : 'admin-file-list'">
            <article v-for="folder in content.carpetas" :key="folder.id" class="admin-folder-card">
              <button class="admin-folder-open" type="button" @click="enterFolder(folder)">
                <span class="admin-folder-icon">▱</span>
                <strong>{{ folder.nombre }}</strong>
                <small>{{ formatDate(folder.creado_en) }}</small>
              </button>
              <button class="admin-card-menu" type="button" aria-label="Eliminar carpeta" @click="openDeleteFolder(folder)">⋯</button>
            </article>
            <article v-for="file in content.archivos" :key="file.id" class="admin-file-card">
              <div class="admin-file-main">
                <span class="admin-file-icon">{{ fileIcon(file) }}</span>
                <div><strong :title="file.nombre">{{ file.nombre }}</strong><small>{{ file.mime_type || 'Tipo no disponible' }} · {{ formatSize(file.tamano_bytes) }}</small></div>
              </div>
              <div class="admin-file-actions">
                <button type="button" :disabled="downloadingFileId !== null" @click="downloadFile(file)">
                  <span v-if="downloadingFileId === file.id" class="download-spinner" aria-hidden="true"></span>
                  {{ downloadingFileId === file.id ? 'Preparando…' : 'Descargar' }}
                </button>
                <button type="button" @click="openRename(file)">Renombrar</button>
                <button type="button" @click="openMove(file)">Mover</button>
                <button type="button" class="danger" @click="openDeleteFile(file)">Eliminar</button>
              </div>
            </article>
          </div>
        </template>

        <template v-if="section === 'articulos' && user?.rol !== 'empleado'">
          <div class="admin-page-heading">
            <div><p class="eyebrow">CONTENIDO EDITORIAL</p><h1>Gestión de artículos</h1></div>
            <button type="button" class="admin-primary-button" @click="openArticleModal()">＋ Nuevo artículo</button>
          </div>

          <div v-if="articlesLoading" class="admin-empty">Cargando artículos…</div>
          <div v-else-if="articles.length === 0" class="admin-empty">
            <strong>No hay artículos registrados</strong>
            <span>Crea el primer borrador o publicación.</span>
          </div>
          <div v-else class="admin-article-list">
            <article v-for="article in articles" :key="article.id" class="admin-article-card">
              <div class="admin-article-cover">
                <img v-if="article.cover_url" :src="article.cover_url" :alt="article.title">
                <span v-else>▧</span>
              </div>
              <div class="admin-article-info">
                <div class="admin-article-status">
                  <span :class="article.status">{{ article.status === 'published' ? 'Publicado' : 'Borrador' }}</span>
                </div>
                <h2>{{ article.title }}</h2>
                <p>{{ article.subtitle || 'Sin subtítulo' }}</p>
                <small>Creado {{ formatDate(article.created_at) }}<template v-if="article.published_at"> · Publicado {{ formatDate(article.published_at) }}</template></small>
              </div>
              <div class="admin-article-actions">
                <NuxtLink :to="`/blog/${article.slug}`" target="_blank">Ver</NuxtLink>
                <button type="button" @click="openArticleModal(article)">Editar</button>
                <button v-if="article.status === 'draft'" type="button" @click="publishArticle(article)">Publicar</button>
                <button v-else type="button" @click="unpublishArticle(article)">Despublicar</button>
                <button v-if="user?.rol === 'admin'" type="button" class="danger" @click="deleteArticle(article)">Eliminar</button>
              </div>
            </article>
          </div>
        </template>

        <template v-if="section === 'actividad' && user?.rol === 'admin'">
          <div class="admin-page-heading"><div><p class="eyebrow">AUDITORÍA</p><h1>Actividad</h1></div></div>
          <div class="admin-activity-filters">
            <label>Tipo
              <select v-model="activityType" @change="activityPage = 1; loadActivity()">
                <option value="">Todas</option>
                <option value="subida">Subida</option>
                <option value="descarga">Descarga</option>
                <option value="eliminacion">Eliminación</option>
              </select>
            </label>
            <label>Usuario ID
              <input v-model.trim="activityUser" placeholder="UUID opcional" @change="activityPage = 1; loadActivity()">
            </label>
          </div>
          <div v-if="activityLoading" class="admin-empty">Cargando actividad…</div>
          <div v-else-if="activity.length === 0" class="admin-empty">No hay movimientos para los filtros seleccionados.</div>
          <div v-else class="admin-activity-table">
            <table>
              <thead><tr><th>Usuario</th><th>Acción</th><th>Archivo</th><th>Fecha</th></tr></thead>
              <tbody>
                <tr v-for="(item, index) in activity" :key="`${item.archivo_id}-${index}`">
                  <td class="activity-user-name" :title="`ID: ${item.usuario_id}`">{{ item.usuario_nombre || 'Usuario no disponible' }}</td>
                  <td><span :class="`activity-${item.accion}`">{{ item.accion }}</span></td>
                  <td class="activity-file-name" :title="`${item.archivo_nombre || 'Nombre no disponible'} (ID: ${item.archivo_id})`">{{ item.archivo_nombre || 'Nombre no disponible' }}</td>
                  <td>{{ formatDate(item.fecha) }}</td>
                </tr>
              </tbody>
            </table>
          </div>
          <div v-if="activityTotal > 50" class="admin-pagination">
            <button type="button" :disabled="activityPage === 1" @click="activityPage--; loadActivity()">Anterior</button>
            <span>Página {{ activityPage }}</span>
            <button type="button" :disabled="activityPage * 50 >= activityTotal" @click="activityPage++; loadActivity()">Siguiente</button>
          </div>
        </template>

        <AdminUsers v-if="section === 'usuarios' && user?.rol === 'admin'" />
      </main>
    </div>

    <div v-if="showCreateModal" class="admin-modal-backdrop" @click.self="showCreateModal = false">
      <section class="admin-modal" role="dialog" aria-modal="true" aria-labelledby="create-folder-title">
        <div class="admin-modal-head"><h2 id="create-folder-title">Nueva carpeta</h2><button type="button" @click="showCreateModal = false">×</button></div>
        <form @submit.prevent="createFolder">
          <label for="folder-name">Nombre</label>
          <input id="folder-name" v-model.trim="folderName" maxlength="255" required>
          <div class="admin-modal-actions"><button type="button" class="admin-secondary-button" @click="showCreateModal = false">Cancelar</button><button type="submit" class="admin-primary-button">Crear carpeta</button></div>
        </form>
      </section>
    </div>

    <div v-if="showUploadModal" class="admin-modal-backdrop" @click.self="uploadFiles.every(item => item.status !== 'subiendo') && (showUploadModal = false)">
      <section class="admin-modal upload-modal" role="dialog" aria-modal="true" aria-labelledby="upload-title">
        <div class="admin-modal-head"><h2 id="upload-title">Subir archivos</h2><button type="button" :disabled="uploadFiles.some(item => item.status === 'subiendo')" @click="showUploadModal = false">×</button></div>
        <div v-if="uploadFiles.length === 0" class="admin-empty">No hay archivos seleccionados.</div>
        <div v-for="item in uploadFiles" :key="item.file.name" class="upload-row">
          <div><strong>{{ item.file.name }}</strong><small>{{ formatSize(item.file.size) }} · {{ item.message }}</small></div>
          <div class="upload-progress"><span :style="{ width: `${item.progress}%` }"></span></div>
        </div>
        <div class="admin-modal-actions"><button type="button" class="admin-secondary-button" @click="showUploadModal = false">Cerrar</button><button type="button" class="admin-primary-button" :disabled="uploadFiles.some(item => item.status === 'subiendo' || item.status === 'confirmando')" @click="uploadSelectedFiles">Iniciar transferencia</button></div>
      </section>
    </div>

    <div v-if="showArticleModal" class="admin-modal-backdrop" @click.self="!savingArticle && (showArticleModal = false)">
      <section class="admin-modal article-editor-modal" role="dialog" aria-modal="true" aria-labelledby="article-editor-title">
        <div class="admin-modal-head">
          <h2 id="article-editor-title">{{ editingArticle ? 'Editar artículo' : 'Nuevo artículo' }}</h2>
          <button type="button" :disabled="savingArticle" @click="showArticleModal = false">×</button>
        </div>
        <form class="article-editor-form" @submit.prevent="saveArticle">
          <label>Título<input v-model.trim="articleForm.title" minlength="5" maxlength="160" required></label>
          <label>Subtítulo o descripción<textarea v-model.trim="articleForm.subtitle" maxlength="500" rows="2"></textarea></label>
          <label>Contenido<textarea v-model.trim="articleForm.content" minlength="20" maxlength="100000" rows="10" required></textarea></label>

          <div class="article-file-fields">
            <div>
              <span class="article-field-label">Imagen de portada</span>
              <div v-if="articleForm.cover_file_id" class="selected-cover">
                <strong>{{ coverName() || 'Archivo seleccionado' }}</strong>
                <button type="button" @click="openFilePicker('cover')">Cambiar</button>
                <button type="button" @click="articleForm.cover_file_id = null">Quitar</button>
              </div>
              <button v-else type="button" class="admin-secondary-button" @click="openFilePicker('cover')">Seleccionar portada de R2</button>
            </div>
            <div>
              <span class="article-field-label">Archivos relacionados</span>
              <div v-if="articleForm.attachment_ids.length" class="selected-attachments">
                <button v-for="id in articleForm.attachment_ids" :key="id" type="button" @click="toggleAttachment(availableFiles.find(file => file.id === id)!)">
                  {{ availableFiles.find(file => file.id === id)?.nombre || id }} ×
                </button>
              </div>
              <button type="button" class="admin-secondary-button" @click="openFilePicker('attachments')">Seleccionar archivos de R2</button>
            </div>
          </div>

          <label>Estado
            <select v-model="articleForm.status">
              <option value="draft">Borrador</option>
              <option value="published">Publicado</option>
            </select>
          </label>
          <div class="admin-modal-actions">
            <button type="button" class="admin-secondary-button" :disabled="savingArticle" @click="showArticleModal = false">Cancelar</button>
            <button type="submit" class="admin-primary-button" :disabled="savingArticle">
              <span v-if="savingArticle" class="article-button-spinner" aria-hidden="true"></span>
              {{ savingArticle ? 'Guardando…' : (editingArticle ? 'Guardar cambios' : 'Crear artículo') }}
            </button>
          </div>
        </form>
      </section>
    </div>

    <div v-if="filePickerOpen" class="admin-modal-backdrop" @click.self="filePickerOpen = false">
      <section class="admin-modal article-file-picker" role="dialog" aria-modal="true" aria-label="Selector de archivos R2">
        <div class="admin-modal-head">
          <h2>{{ filePickerMode === 'cover' ? 'Seleccionar portada' : 'Seleccionar archivos relacionados' }}</h2>
          <button type="button" @click="filePickerOpen = false">×</button>
        </div>
        <div v-if="availableFiles.length === 0" class="admin-empty">No hay archivos disponibles en R2.</div>
        <div v-else class="article-file-grid">
          <article v-for="file in availableFiles" :key="file.id">
            <button v-if="filePickerMode === 'cover'" type="button" :disabled="!file.mime_type?.startsWith('image/')" @click="selectCover(file)">
              <span class="admin-file-icon">{{ fileIcon(file) }}</span>
              <strong>{{ file.nombre }}</strong>
              <small>{{ file.mime_type || 'Tipo no disponible' }} · {{ formatSize(file.tamano_bytes) }}</small>
            </button>
            <button v-else type="button" :class="{ selected: articleForm.attachment_ids.includes(file.id) }" @click="toggleAttachment(file)">
              <span class="admin-file-icon">{{ fileIcon(file) }}</span>
              <strong>{{ file.nombre }}</strong>
              <small>{{ file.mime_type || 'Tipo no disponible' }} · {{ formatSize(file.tamano_bytes) }}</small>
              <b>{{ articleForm.attachment_ids.includes(file.id) ? 'Seleccionado' : 'Seleccionar' }}</b>
            </button>
          </article>
        </div>
        <div v-if="filePickerMode === 'attachments'" class="admin-modal-actions">
          <button type="button" class="admin-primary-button" @click="filePickerOpen = false">Listo</button>
        </div>
      </section>
    </div>

    <div v-if="activeModal" class="admin-modal-backdrop" @click.self="activeModal = null">
      <section class="admin-modal" role="dialog" aria-modal="true">
        <template v-if="activeModal === 'rename'">
          <div class="admin-modal-head"><h2>Renombrar archivo</h2><button type="button" @click="activeModal = null">×</button></div>
          <form @submit.prevent="renameFile"><label for="rename-file">Nuevo nombre</label><input id="rename-file" v-model.trim="renameValue" maxlength="255" required><div class="admin-modal-actions"><button type="button" class="admin-secondary-button" @click="activeModal = null">Cancelar</button><button type="submit" class="admin-primary-button">Guardar</button></div></form>
        </template>
        <template v-else-if="activeModal === 'move'">
          <div class="admin-modal-head"><h2>Mover archivo</h2><button type="button" @click="activeModal = null">×</button></div>
          <form @submit.prevent="moveFile"><label for="move-folder">ID de la carpeta destino</label><input id="move-folder" v-model.trim="moveDestination" placeholder="UUID o deja vacío para raíz"><p class="admin-field-help">Deja vacío para mover el archivo al nivel raíz.</p><div class="admin-modal-actions"><button type="button" class="admin-secondary-button" @click="activeModal = null">Cancelar</button><button type="submit" class="admin-primary-button">Mover</button></div></form>
        </template>
        <template v-else-if="activeModal === 'delete-file'">
          <div class="admin-modal-head"><h2>Eliminar archivo</h2><button type="button" @click="activeModal = null">×</button></div>
          <p>¿Eliminar permanentemente <strong>{{ selectedFile?.nombre }}</strong>?</p>
          <div class="admin-modal-actions"><button type="button" class="admin-secondary-button" @click="activeModal = null">Cancelar</button><button type="button" class="admin-danger-button" @click="deleteFile">Eliminar</button></div>
        </template>
        <template v-else-if="activeModal === 'delete-folder'">
          <div class="admin-modal-head"><h2>Eliminar carpeta</h2><button type="button" @click="activeModal = null">×</button></div>
          <p>Si eliges la eliminación recursiva, se borrarán permanentemente todos los archivos y subcarpetas de <strong>{{ selectedFolder?.nombre }}</strong>.</p>
          <label class="recursive-delete-confirmation"><input v-model="confirmRecursiveDelete" type="checkbox"><span>Confirmo que deseo eliminar todo el contenido de esta carpeta.</span></label>
          <div class="admin-modal-actions"><button type="button" class="admin-secondary-button" @click="activeModal = null">Cancelar</button><button type="button" class="admin-primary-button" @click="deleteFolder(false)">Eliminar si está vacía</button><button type="button" class="admin-danger-button" :disabled="!confirmRecursiveDelete" @click="deleteFolder(true)">Eliminar recursivamente</button></div>
        </template>
      </section>
    </div>
  </div>
</template>
