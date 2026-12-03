interface Toast { id: number; text: string; kind: 'ok' | 'err' }

export function useToast() {
  const toasts = useState<Toast[]>('toasts', () => [])
  function push(text: string, kind: Toast['kind'] = 'ok') {
    const id = Date.now() + Math.random()
    toasts.value.push({ id, text, kind })
    setTimeout(() => { toasts.value = toasts.value.filter(t => t.id !== id) }, 4000)
  }
  return { toasts, ok: (t: string) => push(t, 'ok'), err: (t: string) => push(t, 'err') }
}
