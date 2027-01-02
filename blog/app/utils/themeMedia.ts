/** 主题里的跳转链接允许站内路径和 HTTP(S) 地址。 */
export function themeLink(value?: string): string {
  if (typeof value !== 'string') return '';
  const link = value.trim();
  if (!link || /[\\\r\n\t]/.test(link)) return '';
  if (/^\/(?!\/)/.test(link)) return link;
  if (!/^https?:\/\//i.test(link)) return '';
  try {
    const url = new URL(link);
    return url.username || url.password ? '' : link;
  } catch {
    return '';
  }
}

export function themeImage(value?: string): string {
  if (typeof value !== 'string') return '';
  const image = value.trim();
  if (/^data:image\/[\w.+-]+[;,]/i.test(image)) return image;
  if (image.startsWith('//')) return themeLink(`https:${image}`);
  if (/^[^:/?#\\]+(?:\/[^:?#\\]*)*\.(?:svg|png|jpe?g|gif|webp|ico|avif)(?:[?#]|$)/i.test(image)) {
    return image;
  }
  return themeLink(image);
}
