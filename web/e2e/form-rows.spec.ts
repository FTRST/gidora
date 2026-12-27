import { expect, test, type Page } from '@playwright/test'
import { misaligned } from './alignment'
import { open } from './helpers'

// The point of FormRow: whatever shares a line has the same top and height.
interface Box { name: string; top: number; bottom: number; height: number }

async function lines(page: Page): Promise<Box[][]> {
  const rows = await page.locator('[data-form-row]').evaluateAll((all) =>
    all.map((row) =>
      [...row.querySelectorAll('input, select, button')].map((el) => {
        const { top, bottom, height } = el.getBoundingClientRect()
        return { name: `${el.tagName} ${el.textContent?.trim() ?? ''}`, top, bottom, height }
      }),
    ),
  )
  const found: Box[][] = []
  for (const row of rows) {
    for (const box of row) {
      const line = found.find((l) => row.includes(l[0]!) && l[0]!.top < box.bottom && box.top < l[0]!.bottom)
      if (line) line.push(box)
      else found.push([box])
    }
  }
  return found
}

function expectLevel(all: Box[][]) {
  for (const [first, ...rest] of all) {
    for (const box of rest) {
      expect(Math.abs(box.top - first!.top), `${box.name} is level with ${first!.name}`).toBeLessThan(0.6)
      expect(Math.abs(box.height - first!.height), `${box.name} is as tall as ${first!.name}`).toBeLessThan(0.6)
    }
  }
}

for (const locale of ['en', 'de', 'he']) {
  test(`${locale}: buttons stay level with inputs, with and without errors`, async ({ page, isMobile }) => {
    await open(page, '/components', locale)
    const before = await lines(page)
    expect(before.flat()).toHaveLength(6)
    expectLevel(before)
    // On a wide window each row is one line, so there is something to compare.
    if (!isMobile) expect(before.map((l) => l.length)).toEqual([4, 2])

    await page.locator('main').getByRole('button').first().click()
    await expect(page.locator('[aria-invalid=true]')).toHaveCount(1)
    expectLevel(await lines(page))
    await page.setViewportSize({ width: isMobile ? 320 : 768, height: 800 })
    // Keep the long label and force two lines even in the shortest translation.
    await page.locator('[data-form-row]').last().getByRole('button').evaluate(button => {
      button.style.whiteSpace = 'pre-line'
      button.textContent += '\n' + button.textContent
    })
    expect(await misaligned(page)).toEqual([])
    expect(await page.evaluate(() => document.documentElement.scrollWidth - innerWidth)).toBeLessThanOrEqual(0)
  })
}

test('a label, hint and error belong to their control', async ({ page }) => {
  await open(page, '/components')
  await page.getByRole('button', { name: 'Show errors' }).click()
  await expect(page.getByLabel('Search', { exact: true })).toHaveAccessibleDescription(/at least three characters/)
  await expect(page.getByLabel('Status')).toHaveAccessibleDescription(/Only issues with this status/)
})
