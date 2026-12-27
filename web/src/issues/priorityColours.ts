/** A neutral grey for a new priority. */
export const neutralColour = '#667085'

/** Whether a colour is 3 or 6 hex digits with #. */
export const isPriorityColour = (text: string) => /^#([0-9a-f]{3}|[0-9a-f]{6})$/i.test(text)

function channels(colour: string) {
  const hex = colour.slice(1)
  const full = hex.length === 3 ? [...hex].map((c) => c + c).join('') : hex
  return [0, 2, 4].map((at) => parseInt(full.slice(at, at + 2), 16) / 255)
}

/** The relative luminance of a colour, as WCAG defines it. */
export function luminance(colour: string) {
  const [r, g, b] = channels(colour) as [number, number, number]
  const linear = (c: number) => (c <= 0.03928 ? c / 12.92 : ((c + 0.055) / 1.055) ** 2.4)
  return 0.2126 * linear(r) + 0.7152 * linear(g) + 0.0722 * linear(b)
}

/** Black or white, whichever reads better on the colour. One of them always passes 4.5:1. */
export function contrastInk(colour: string): '#000000' | '#ffffff' {
  const l = luminance(colour)
  return 1.05 / (l + 0.05) >= (l + 0.05) / 0.05 ? '#ffffff' : '#000000'
}
