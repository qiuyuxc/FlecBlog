import type { ApiResponse } from '../../types/request';

interface SitemapCollection {
  section: 'category' | 'tag' | 'archive';
  slug: string;
  lastmod: string;
}

export default defineEventHandler(async event => {
  const { code, data } = await $fetch<ApiResponse<SitemapCollection[]>>('/sitemap/collections', {
    baseURL: useRuntimeConfig(event).public.apiUrl,
    timeout: 6000,
  });
  if (code !== 0 || !Array.isArray(data)) throw createError({ statusCode: 502 });

  return data.map(({ section, slug, lastmod }) => ({
    // 分类和标签是单个路径段（例如 C#），归档则保留 YYYY/MM 的分隔符。
    loc: `/${section}/${section === 'archive' ? slug : encodeURIComponent(slug)}`,
    _encoded: true,
    lastmod,
  }));
});
