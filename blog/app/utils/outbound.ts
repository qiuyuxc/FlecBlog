export function externalDestination(value: unknown, origin: string) {
  if (typeof value !== 'string' || !URL.canParse(value)) return null;
  const url = new URL(value);
  if (
    !['https:', 'http:'].includes(url.protocol) ||
    url.username ||
    url.password ||
    url.origin === origin
  ) {
    return null;
  }
  return url;
}

export function outboundPath(url: string) {
  return `/go?url=${encodeURIComponent(url)}`;
}
