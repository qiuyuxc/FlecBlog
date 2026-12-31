export function useTaxonomySlug(section: 'category' | 'tag') {
  const route = useRoute();
  const initialPath = route.path;
  // 初次请求从原始路径读出单个参数，防止 SSR 路由再次编码名称中的百分号。
  const segment = useRequestURL().pathname.replace(/\/$/, '').split('/').pop()!;
  let initialSlug: string;
  try {
    initialSlug = decodeURIComponent(segment);
  } catch {
    throw createError({ statusCode: 404, fatal: true });
  }
  const slug = () => (route.path === initialPath ? initialSlug : (route.params.slug as string));
  const canonical = withSiteUrl(computed(() => `/${section}/${encodeURIComponent(slug())}`));
  useHead({ link: [{ rel: 'canonical', href: canonical }] });
  useSeoMeta({ ogUrl: canonical });
  return slug;
}
