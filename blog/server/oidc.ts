// 将主站公开的 OIDC 端点映射至 API，仅传递协议需要的头部和表单。
const endpoints: Record<string, string> = {
  'GET /.well-known/openid-configuration': '/oidc/discovery',
  'GET /oidc/jwks': '/oidc/jwks',
  'POST /oidc/token': '/oidc/token',
  'GET /oidc/userinfo': '/oidc/userinfo',
  'POST /oidc/userinfo': '/oidc/userinfo',
};

export default defineEventHandler(async event => {
  const endpoint = endpoints[`${event.method} ${getRequestURL(event).pathname}`];
  if (!endpoint) throw createError({ statusCode: 405 });
  const headers = new Headers();
  for (const name of ['authorization', 'content-type']) {
    const value = getRequestHeader(event, name);
    if (value) headers.set(name, value);
  }
  const body = event.method === 'POST' ? await readRawBody(event) : undefined;
  const result = await $fetch.raw(endpoint, {
    baseURL: useRuntimeConfig(event).public.apiUrl,
    headers,
    method: event.method,
    body,
    redirect: 'error',
    retry: 0,
    ignoreResponseError: true,
    timeout: 10000,
  });
  setResponseStatus(event, result.status);
  setResponseHeader(event, 'Cache-Control', 'no-store');
  const challenge = result.headers.get('WWW-Authenticate');
  if (challenge) setResponseHeader(event, 'WWW-Authenticate', challenge);
  return result._data;
});
