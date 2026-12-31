import type { ThemeMenuItem, ThemePageItem } from '../../types/theme';
import { getThemeConfig } from './api/theme';

function hideStatsLinks(items: ThemeMenuItem[], links: Set<string>): ThemeMenuItem[] {
  const result: ThemeMenuItem[] = [];
  for (const item of items) {
    const path = item.url?.split(/[?#]/)[0]?.replace(/\/+$/, '') ?? '';
    if (!item.children?.length) {
      if (!links.has(path)) result.push(item);
      continue;
    }
    const children = hideStatsLinks(item.children, links);
    const url = links.has(path) ? '' : item.url;
    if (children.length || (url && url !== '#')) result.push({ ...item, url, children });
  }
  return result;
}

/**
 * 获取主题配置、菜单与页面文案（支持 SSR）
 * @returns themeConfig - 主题配置对象
 * @returns getMenus(type) - 按类型获取菜单项列表
 * @returns getPage(path) - 按路径获取页面项
 */
export function useTheme() {
  const { data } = useAsyncData('theme-fetch', () => getThemeConfig(), { dedupe: 'defer' });
  const { basicConfig, showVisitStats } = useSysConfig();

  const allMenus = computed(() => data.value?.menus ?? {});

  const allPages = computed(() => data.value?.pages ?? {});

  const themeConfig = computed(() => data.value?.config ?? {});

  const getMenus = (type: string): ThemeMenuItem[] => {
    const items = allMenus.value[type] ?? [];
    if (showVisitStats.value) return items;
    const blogUrl = basicConfig.value.blog_url?.replace(/\/+$/, '');
    const links = new Set(['/statistics', `${useRequestURL().origin}/statistics`]);
    if (blogUrl) links.add(`${blogUrl}/statistics`);
    return hideStatsLinks(items, links);
  };

  const getPage = (path: string): ThemePageItem | undefined => allPages.value[path];

  return {
    themeConfig,
    getMenus,
    getPage,
  };
}
