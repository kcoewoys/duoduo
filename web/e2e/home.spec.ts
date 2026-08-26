import { expect, test } from '@playwright/test'

test('发布者不能领取，另一设备只能领取一次', async ({ browser }) => {
  const suffix = Date.now()
  const luckyCode = String(suffix).slice(-9).padStart(8, '0')
  const owner = await browser.newContext()
  await owner.route('**/api/**', route => route.continue({ headers: { ...route.request().headers(), 'x-fingerprint': `e2e-owner-${suffix}` } }))
  const ownerPage = await owner.newPage()
  await ownerPage.goto('/lucky-bag')
  await ownerPage.getByLabel('填写 8 或 9 位福袋码').fill(luckyCode)
  await ownerPage.getByRole('button', { name: '立即发布' }).click()
  await expect(ownerPage.getByText('发布成功')).toBeVisible()
  await expect(ownerPage.getByRole('button', { name: /我发布的/ })).toBeDisabled()

  const claimant = await browser.newContext()
  await claimant.route('**/api/**', route => route.continue({ headers: { ...route.request().headers(), 'x-fingerprint': `e2e-claimant-${suffix}` } }))
  await claimant.grantPermissions(['clipboard-read', 'clipboard-write'])
  const claimPage = await claimant.newPage()
  await claimPage.goto('/lucky-bag')
  await claimPage.getByRole('button', { name: new RegExp(`使用：${luckyCode}`) }).click()
  await expect(claimPage.getByText('已领取并复制福袋码')).toBeVisible()
  await expect.poll(() => claimPage.evaluate(() => navigator.clipboard.readText())).toBe(luckyCode)

  await claimPage.getByRole('button', { name: '记录' }).click()
  await claimPage.getByRole('button', { name: '使用过的' }).click()
  await expect(claimPage.getByRole('dialog')).toContainText(luckyCode)

  await owner.close()
  await claimant.close()
})
