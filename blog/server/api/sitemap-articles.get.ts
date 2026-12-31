import type { ApiResponse } from '../../types/request';

interface SitemapArticle {
  slug: string;
  lastmod: string;
}

export default defineEventHandler(async event => {
  const { apiUrl } = useRuntimeConfig(event).public;
  const { code, data } = await $fetch<ApiResponse<SitemapArticle[]>>('/sitemap', {
    baseURL: apiUrl,
    timeout: 6000,
  });
  if (code !== 0 || !Array.isArray(data)) throw createError({ statusCode: 502 });

  return data.map(({ slug, lastmod }) => ({
    // @nuxtjs/sitemap 在输出 XML 时统一编码路径，避免中文 slug 被重复编码。
    loc: `/posts/${slug}`,
    lastmod,
  }));
});
