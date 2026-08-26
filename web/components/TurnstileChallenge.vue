<script setup lang="ts">
const emit = defineEmits<{ verified: [token: string] }>()
const config = useRuntimeConfig()
const target = ref<HTMLElement | null>(null)

declare global {
  interface Window {
    turnstile?: { render: (target: HTMLElement, options: Record<string, unknown>) => string }
  }
}

onMounted(() => {
  const render = () => {
    if (!target.value || !window.turnstile) return
    window.turnstile.render(target.value, {
      sitekey: config.public.turnstileSiteKey,
      callback: (token: string) => emit('verified', token),
      'expired-callback': () => emit('verified', '')
    })
  }
  if (window.turnstile) return render()
  const script = document.createElement('script')
  script.src = 'https://challenges.cloudflare.com/turnstile/v0/api.js?render=explicit'
  script.async = true
  script.defer = true
  script.onload = render
  document.head.appendChild(script)
})
</script>

<template>
  <div class="rounded-2xl bg-slate-50 p-3">
    <p class="mb-2 text-center text-xs text-slate-500">请完成人机验证后继续发布</p>
    <div ref="target" class="flex min-h-[65px] justify-center" />
  </div>
</template>
