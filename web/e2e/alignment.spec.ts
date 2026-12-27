import { expect, test } from '@playwright/test'
import { misaligned } from './alignment'

test('only overlapping controls in the same row must line up', async ({ page }) => {
  await page.setContent(`
    <style>
      button, input, select { box-sizing: border-box; height: 44px; border: 1px solid }
      div, footer, label { display: flex; align-items: start }
    </style>
    <div data-form-row>
      <label>From <input type="date"></label>
      <div><select aria-label="Until"></select></div>
      <button hidden style="height:60px">Hidden</button>
    </div>
    <div><article><button>One</button></article><article><button style="height:60px">Two</button></article></div>
    <table><tr><td><button style="border:0">Text</button></td><td><button style="height:60px">Sort</button></td></tr></table>
    <footer><textarea></textarea><button>Save</button><button style="margin-top:1px">Close</button></footer>
    <div style="flex-direction:column"><button>Next</button><button style="height:60px">Last</button></div>
  `)
  expect(await misaligned(page)).toEqual([])
  await page.locator('select').evaluate(el => el.style.marginTop = '2px')
  await page.locator('footer button').last().evaluate(el => el.style.height = '46px')
  const problems = await misaligned(page)
  expect(problems).toHaveLength(2)
  expect(problems[0]).toContain('Until')
  expect(problems[1]).toContain('Close')
})
