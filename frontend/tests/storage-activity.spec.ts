import { expect, test, type Page } from '@playwright/test'

interface ActivityItem {
  usuario_id: string
  usuario_nombre: string
  accion: 'subida' | 'descarga' | 'eliminacion'
  archivo_id: string
  archivo_nombre: string
  fecha: string
}

interface ActivityResponse {
  items: ActivityItem[]
  total: number
}

const apiBase = process.env.NUXT_PUBLIC_API_BASE || 'http://localhost:8080'
const adminEmail = process.env.E2E_ADMIN_EMAIL || ''
const adminPassword = process.env.E2E_ADMIN_PASSWORD || ''
const testFileName = 'Documento_Prueba_REMA.pdf'

test('carga y elimina un documento, conservando el historial autenticado', async ({ page }) => {
  test.skip(!adminEmail || !adminPassword, 'requiere el backend de integración y credenciales de administrador efímeras')

  const putStatuses: number[] = []
  let preflightStatus = 0
  let preflightOrigin = ''
  let preflightMethod = ''
  let preflightHeaders = ''
  let putContentType = ''
  let browserCorsError = false
  let r2RequestFailed = false
  let fileId = ''
  let uploadCompleted = false
  let deleted = false

  page.on('request', (request) => {
    const url = new URL(request.url())
    if (!url.hostname.endsWith('.r2.cloudflarestorage.com')) return
    const headers = request.headers()
    if (request.method() === 'OPTIONS') {
      preflightOrigin = headers.origin || ''
      preflightMethod = headers['access-control-request-method'] || ''
      preflightHeaders = headers['access-control-request-headers'] || ''
    }
    if (request.method() === 'PUT') putContentType = headers['content-type'] || ''
  })
  page.on('response', (response) => {
    const request = response.request()
    const url = new URL(response.url())
    if (!url.hostname.endsWith('.r2.cloudflarestorage.com')) return
    if (request.method() === 'OPTIONS') preflightStatus = response.status()
    if (request.method() === 'PUT') putStatuses.push(response.status())
  })
  page.on('requestfailed', (request) => {
    const url = new URL(request.url())
    if (request.method() === 'PUT' && url.hostname.endsWith('.r2.cloudflarestorage.com')) {
      r2RequestFailed = true
    }
  })
  page.on('console', (message) => {
    if (message.type() === 'error' && /cors|access-control/i.test(message.text())) {
      browserCorsError = true
    }
  })

  try {
    await page.goto('/admin/login')
    await page.locator('#admin-email').fill(adminEmail)
    await page.locator('#admin-password').fill(adminPassword)
    await page.getByRole('button', { name: 'Iniciar sesión' }).click()
    await expect(page.getByRole('button', { name: /Almacenamiento/ })).toBeVisible()
    await page.getByRole('button', { name: /Almacenamiento/ }).click()

    await page.locator('#admin-file-input').setInputFiles({
      name: testFileName,
      mimeType: 'application/pdf',
      buffer: Buffer.from('%PDF-1.4\n% REMA integration test\n%%EOF\n')
    })

    const uploadResponsePromise = page.waitForResponse((response) => {
      const url = new URL(response.url())
      return url.pathname === '/api/v1/storage/archivos/solicitar-subida' &&
        response.request().method() === 'POST'
    })
    await page.getByRole('button', { name: 'Iniciar transferencia' }).click()
    const uploadResponse = await uploadResponsePromise
    expect(uploadResponse.status()).toBe(200)
    const uploadBody = await uploadResponse.json() as { archivo_id: string }
    fileId = uploadBody.archivo_id
    expect(fileId).toMatch(/^[0-9a-f-]{36}$/i)

    await expect(page.getByText('Subida completada.')).toBeVisible()
    uploadCompleted = true
    expect(preflightOrigin).toBe('http://localhost:3000')
    expect(preflightMethod).toBe('PUT')
    expect(preflightHeaders.toLowerCase()).toContain('content-type')
    expect(preflightStatus).toBeGreaterThanOrEqual(200)
    expect(preflightStatus).toBeLessThan(300)
    expect(putStatuses).toHaveLength(1)
    expect(putContentType).toBe('application/pdf')
    expect(putStatuses[0]).toBeGreaterThanOrEqual(200)
    expect(putStatuses[0]).toBeLessThan(300)
    expect(r2RequestFailed).toBe(false)
    expect(browserCorsError).toBe(false)

    await page.getByRole('dialog').getByRole('button', { name: 'Cerrar' }).click()
    const uploadActivityResponsePromise = waitForActivityResponse(page)
    await page.getByRole('button', { name: 'Actividad' }).click()
    const uploadActivityResponse = await uploadActivityResponsePromise
    expect(uploadActivityResponse.status()).toBe(200)
    const uploadActivity = await uploadActivityResponse.json() as ActivityResponse
    const uploadEvents = uploadActivity.items.filter((item) =>
      item.archivo_id === fileId && item.accion === 'subida'
    )
    expect(uploadActivity.total).toBe(1)
    expect(uploadEvents).toHaveLength(1)
    expect(uploadEvents[0].usuario_nombre).toBe('Administrador REMA')
    expect(uploadEvents[0].archivo_nombre).toBe(testFileName)
    expect(uploadEvents[0].usuario_id).toBeTruthy()
    expect(uploadEvents[0].fecha).toBeTruthy()
    await expect(
      page.getByRole('row').filter({ hasText: testFileName })
    ).toContainText('Administrador REMA')

    await deleteTestFile(page, fileId)
    deleted = true

    const deleteActivityResponsePromise = waitForActivityResponse(page)
    await page.getByRole('button', { name: 'Actividad' }).click()
    const deleteActivityResponse = await deleteActivityResponsePromise
    expect(deleteActivityResponse.status()).toBe(200)
    const deleteActivity = await deleteActivityResponse.json() as ActivityResponse
    const fileEvents = deleteActivity.items.filter((item) => item.archivo_id === fileId)
    expect(deleteActivity.total).toBe(2)
    expect(fileEvents).toHaveLength(2)
    expect(fileEvents.map((item) => item.accion).sort()).toEqual(['eliminacion', 'subida'])
    expect(fileEvents.every((item) => item.usuario_nombre === 'Administrador REMA')).toBe(true)
    expect(fileEvents.every((item) => item.archivo_nombre === testFileName)).toBe(true)
    await expect(
      page.getByRole('row').filter({ hasText: testFileName })
    ).toHaveCount(2)
  } finally {
    if (fileId && !deleted) {
      const filePath = `/api/v1/storage/archivos/${encodeURIComponent(fileId)}`
      const cleanupPath = uploadCompleted ? filePath : `${filePath}/pendiente`
      const response = await page.context().request.delete(`${apiBase}${cleanupPath}`)
      if (response.status() !== 204 && response.status() !== 404) {
        throw new Error('No se pudo limpiar el documento de prueba por el endpoint autenticado.')
      }
    }
  }
})

async function waitForActivityResponse(page: Page) {
  return page.waitForResponse((response) => {
    const url = new URL(response.url())
    return url.pathname === '/api/v1/storage/actividad' && response.request().method() === 'GET'
  })
}

async function deleteTestFile(page: Page, fileId: string) {
  await page.getByRole('button', { name: /Almacenamiento/ }).click()
  const fileCard = page.locator('.admin-file-card').filter({ hasText: testFileName })
  if (await fileCard.count() === 0) {
    const response = await page.context().request.delete(
      `${apiBase}/api/v1/storage/archivos/${encodeURIComponent(fileId)}`
    )
    if (response.status() !== 204 && response.status() !== 404) {
      throw new Error('No se pudo eliminar el documento de prueba.')
    }
    return
  }

  await fileCard.getByRole('button', { name: 'Eliminar' }).click()
  const deleteResponsePromise = page.waitForResponse((response) => {
    const url = new URL(response.url())
    return url.pathname === `/api/v1/storage/archivos/${encodeURIComponent(fileId)}` &&
      response.request().method() === 'DELETE'
  })
  await page.getByRole('dialog').getByRole('button', { name: 'Eliminar', exact: true }).click()
  const deleteResponse = await deleteResponsePromise
  if (deleteResponse.status() !== 204) {
    throw new Error('La API no confirmó la eliminación del documento de prueba.')
  }
  await expect(fileCard).toHaveCount(0)
}
