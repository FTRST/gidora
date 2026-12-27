/** Show the host the browser will visit, even for an international name. */
export function webHost(address: string) {
  if (typeof address !== 'string' || !/^https?:\/\/[^/?#@]+(?:[/?#]|$)/i.test(address)
    || /[\s\\\u0000-\u001f]/.test(address) || [...address].length > 2048) return ''
  try {
    const url = new URL(address)
    return url.username || url.password ? '' : url.host
  } catch {
    return ''
  }
}

export const webTitle = (title: string) => typeof title === 'string' && !!title.trim() && !/[\r\n\0]/.test(title) && [...title].length <= 255
