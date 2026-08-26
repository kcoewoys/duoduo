import { beforeEach, describe, expect, it, vi } from 'vitest'
import { copyClaimedText } from '../utils/clipboard'

describe('copyClaimedText', () => {
  beforeEach(() => { vi.restoreAllMocks(); vi.unstubAllGlobals() })

  it('starts the Clipboard API while the click activation is still valid', async () => {
    let resolveBody!: (body: string) => void
    const body = new Promise<string>(resolve => { resolveBody = resolve })
    const write = vi.fn().mockResolvedValue(undefined)
    vi.stubGlobal('ClipboardItem', class { constructor(public data: Record<string, Promise<Blob>>) {} })
    Object.defineProperty(navigator, 'clipboard', { configurable: true, value: { write } })

    const copying = copyClaimedText(body)
    expect(write).toHaveBeenCalledOnce()
    resolveBody('领取内容')
    await copying
  })

  it('falls back when clipboard permission is denied', async () => {
    Object.defineProperty(navigator, 'clipboard', {
      configurable: true,
      value: { writeText: vi.fn().mockRejectedValue(new Error('NotAllowedError')) }
    })
    const execCommand = vi.fn().mockReturnValue(true)
    Object.defineProperty(document, 'execCommand', { configurable: true, value: execCommand })

    await copyClaimedText(Promise.resolve('领取内容'))

    expect(execCommand).toHaveBeenCalledWith('copy')
  })
})
