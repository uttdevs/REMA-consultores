export class ApiError extends Error {
  constructor(public status: number, public code: string, message: string) { super(message) }
}

/** Cliente único para el contrato: baseURL /api/v1, cookie de sesión, errores { error: { code, message } }. */
export function useApi() {
  const config = useRuntimeConfig()
  // En SSR reenviamos la cookie del navegador a la API
  const ssrHeaders = import.meta.server ? useRequestHeaders(['cookie']) : undefined

  async function api<T = any>(path: string, opts: Record<string, any> = {}): Promise<T> {
    try {
      return await $fetch<T>(path, {
        baseURL: config.public.apiBase,
        credentials: 'include',
        ...opts,
        headers: { ...ssrHeaders, ...opts.headers },
      })
    } catch (e: any) {
      // Go devuelve { error }, Nitro (mocks) lo envuelve en data.data
      const err = e?.data?.error ?? e?.data?.data?.error
      throw new ApiError(e?.statusCode ?? e?.status ?? 500, err?.code ?? 'desconocido', err?.message ?? 'Ocurrió un error inesperado.')
    }
  }
  return { api }
}
