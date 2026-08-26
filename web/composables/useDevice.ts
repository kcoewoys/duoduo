import FingerprintJS from '@fingerprintjs/fingerprintjs'

let pending: Promise<void> | null = null

export function useDevice() {
  const fingerprint = useState<string>('fingerprint', () => '')
  const deviceId = useState<string>('device-id', () => '')
  const recoverable = useState<boolean>('device-recoverable', () => true)
  const ready = computed(() => Boolean(fingerprint.value && deviceId.value))

  async function initialize() {
    if (!import.meta.client || ready.value) return
    if (pending) return pending
    pending = (async () => {
      try {
        const agent = await FingerprintJS.load()
        fingerprint.value = (await agent.get()).visitorId
        recoverable.value = true
      } catch {
        const key = 'duoduo-temporary-device'
        let value = localStorage.getItem(key)
        if (!value) {
          value = crypto.randomUUID()
          localStorage.setItem(key, value)
        }
        fingerprint.value = `tmp:${value}`
        recoverable.value = false
      }
      const result = await $fetch<{ id: string; recoverable: boolean }>('/api/device', {
        method: 'POST',
        headers: { 'X-Fingerprint': fingerprint.value }
      })
      deviceId.value = result.id
      recoverable.value = result.recoverable
    })().finally(() => { pending = null })
    return pending
  }

  function api<T>(url: string, options: Record<string, unknown> = {}) {
    return $fetch<T>(url, {
      ...options,
      headers: {
        ...((options.headers as Record<string, string>) || {}),
        'X-Fingerprint': fingerprint.value
      }
    })
  }

  return { fingerprint, deviceId, recoverable, ready, initialize, api }
}
