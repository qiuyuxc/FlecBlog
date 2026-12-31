import type { ApiResponse } from '../../types/request';

// /statistics 是内置路由，是否公开由运行时设置决定。
export default defineNitroPlugin(nitro => {
  nitro.hooks.hook('sitemap:resolved', async ctx => {
    const result = await $fetch<ApiResponse<Record<string, string>>>('/settings/basic', {
      baseURL: useRuntimeConfig(ctx.event).public.apiUrl,
      timeout: 6000,
    }).catch(() => null);
    if (result?.code === 0 && result.data?.show_visit_stats !== 'false') return;
    const base = getRequestURL(ctx.event);
    ctx.urls = ctx.urls.filter(
      ({ loc }) => new URL(loc, base).pathname.replace(/\/$/, '') !== '/statistics'
    );
  });
});
