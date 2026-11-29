import { expect, test } from '@playwright/test'

test('homepage stays at the top on entry and reload while manual scrolling remains available', async ({ page }) => {
  const pageErrors: string[] = []
  page.on('pageerror', error => pageErrors.push(error.message))

  await page.addInitScript(() => {
    const storageKey = 'rema-scroll-audit'
    const samples = JSON.parse(sessionStorage.getItem(storageKey) || '[]')
    const documentId = performance.timeOrigin
    const record = () => {
      samples.push({ documentId, y: window.scrollY })
      sessionStorage.setItem(storageKey, JSON.stringify(samples))
    }

    record()
    window.setInterval(record, 50)
  })

  await page.goto('/')
  const initialDocument = await page.evaluate(() => performance.timeOrigin)
  await page.waitForTimeout(10_000)

  const initialSamples = await page.evaluate(documentId => {
    const samples = JSON.parse(sessionStorage.getItem('rema-scroll-audit') || '[]')
    return samples.filter((sample: { documentId: number }) => sample.documentId === documentId)
  }, initialDocument)
  expect(initialSamples.length).toBeGreaterThanOrEqual(150)
  expect(initialSamples.every((sample: { y: number }) => sample.y === 0)).toBe(true)

  await page.evaluate(() => window.scrollTo({ top: 900, behavior: 'instant' }))
  await expect.poll(() => page.evaluate(() => window.scrollY)).toBe(900)
  await page.waitForTimeout(200)
  await page.reload({ waitUntil: 'domcontentloaded' })
  const reloadDocument = await page.evaluate(() => performance.timeOrigin)
  await page.waitForTimeout(10_000)

  const reloadSamples = await page.evaluate(documentId => {
    const samples = JSON.parse(sessionStorage.getItem('rema-scroll-audit') || '[]')
    return samples.filter((sample: { documentId: number }) => sample.documentId === documentId)
  }, reloadDocument)
  expect(reloadSamples.length).toBeGreaterThanOrEqual(150)
  expect(reloadSamples.every((sample: { y: number }) => sample.y === 0)).toBe(true)
  expect(await page.evaluate(() => window.history.scrollRestoration)).toBe('manual')
  expect(pageErrors).toEqual([])
})

test('direct homepage hash entry starts at the hero and navigation still works', async ({ page }) => {
  await page.goto('/#blog')
  await expect.poll(() => page.evaluate(() => window.location.hash)).toBe('')
  await expect.poll(() => page.evaluate(() => window.scrollY)).toBe(0)
  await expect.poll(() => page.evaluate(() => window.history.scrollRestoration)).toBe('manual')

  await page.getByRole('button', { name: 'Blog', exact: true }).click()
  await expect.poll(() => page.evaluate(() => window.location.hash)).toBe('#blog')
  await expect.poll(() => page.evaluate(() => {
    const blog = document.getElementById('blog')
    return blog ? Math.abs(blog.getBoundingClientRect().top - 110) < 4 : false
  })).toBe(true)

  await page.getByRole('button', { name: 'Inicio', exact: true }).click()
  await expect.poll(() => page.evaluate(() => window.scrollY)).toBe(0)

  await page.goto('/admin/login')
  await page.getByRole('link', { name: 'Volver al sitio público' }).click()
  await expect(page.getByRole('heading', { name: 'Asesoría Integral para tu Negocio' })).toBeVisible()
  await expect.poll(() => page.evaluate(() => window.scrollY)).toBe(0)
})

test('home remains at the top and manual scrolling works at desktop, tablet, and phone widths', async ({ page }) => {
  await page.goto('/')

  for (const width of [1440, 1280, 768, 390]) {
    await page.setViewportSize({ width, height: 800 })
    await expect.poll(() => page.evaluate(() => window.scrollY)).toBe(0)
  }

  await page.mouse.wheel(0, 600)
  await expect.poll(() => page.evaluate(() => window.scrollY)).toBeGreaterThan(0)
})
