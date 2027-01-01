// 仅接管匹配已启用密钥的根目录验证文件，其他路径仍由站点自身处理。
export default defineEventHandler(async event => {
  if (event.method !== 'GET' && event.method !== 'HEAD') return;
  const key = /^\/([a-zA-Z0-9-]{8,128})\.txt(?:\?|$)/.exec(event.path)?.[1];
  if (!key) return;

  const result = await $fetch.raw('/indexnow', {
    baseURL: useRuntimeConfig(event).public.apiUrl,
    headers: { 'X-IndexNow-Key': key },
    redirect: 'error',
    retry: 0,
    timeout: 5000,
    ignoreResponseError: true,
  });
  if (result.status !== 204) return;

  setResponseHeaders(event, {
    'Content-Type': 'text/plain; charset=utf-8',
    'Cache-Control': 'no-store',
  });
  return key;
});
