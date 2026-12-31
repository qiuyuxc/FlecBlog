// 将主站公开的 OIDC 端点映射至 API，仅传递协议需要的头部和表单。
const endpoints: Record<string, { path: string; methods: string[] }> = {
  '/.well-known/openid-configuration': { path: '/oidc/discovery', methods: ['GET'] },
  '/oidc/jwks': { path: '/oidc/jwks', methods: ['GET'] },
  '/oidc/token': { path: '/oidc/token', methods: ['POST'] },
  '/oidc/userinfo': { path: '/oidc/userinfo', methods: ['GET', 'POST'] },
};

export default defineEventHandler(async event => {
  const endpoint = endpoints[getRequestURL(event).pathname];
  if (!endpoint) throw createError({ statusCode: 404 });

  // 这四个协议端点只接受显式传入的凭据，授权页和登录 Cookie 不参与跨域请求。
  setResponseHeaders(event, {
    'Access-Control-Allow-Origin': '*',
    'Access-Control-Expose-Headers': 'WWW-Authenticate',
    'Cache-Control': 'no-store',
  });
  const methods = [...endpoint.methods, 'OPTIONS'].join(', ');
  if (event.method === 'OPTIONS') {
    setResponseHeaders(event, {
      'Access-Control-Allow-Methods': methods,
      'Access-Control-Allow-Headers':
        'Authorization, Content-Type, Accept, Cache-Control, Pragma, X-Requested-With',
      'Access-Control-Max-Age': '600',
    });
    return sendNoContent(event);
  }
  if (!endpoint.methods.includes(event.method)) {
    setResponseHeader(event, 'Allow', methods);
    setResponseStatus(event, 405);
    return { error: 'invalid_request' };
  }

  const headers = new Headers();
  for (const name of ['authorization', 'content-type']) {
    const value = getRequestHeader(event, name);
    if (value) headers.set(name, value);
  }
  const body = event.method === 'POST' ? await readRawBody(event) : undefined;
  const result = await $fetch.raw(endpoint.path, {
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
  const challenge = result.headers.get('WWW-Authenticate');
  if (challenge) setResponseHeader(event, 'WWW-Authenticate', challenge);
  return result._data;
});
