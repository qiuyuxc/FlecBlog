import type { ThemeConfigResponse, ThemeMenuItem, ThemePageItem } from '../../types/theme';

const menuPath = (url: string) => url?.split(/[?#]/)[0]?.replace(/\/+$/, '') ?? '';

function hideMenuLinks(items: ThemeMenuItem[], links: Set<string>): ThemeMenuItem[] {
  const result: ThemeMenuItem[] = [];
  for (const item of items) {
    const path = menuPath(item.url);
    if (!item.children?.length) {
      if (!links.has(path)) result.push(item);
      continue;
    }
    const children = hideMenuLinks(item.children, links);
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
  const { data } = useNuxtData<ThemeConfigResponse>('theme-fetch');
  const { basicConfig, showVisitStats } = useSysConfig();

  const allMenus = computed(() => data.value?.menus ?? {});

  const allPages = computed(() => data.value?.pages ?? {});

  const themeConfig = computed(() => data.value?.config ?? {});
  const radioEnabled = computed(() => {
    const config: Record<string, unknown> = themeConfig.value;
    return config.music_radio_enabled === true;
  });

  const origin = useRequestURL().origin;
  const localLinks = (path: string) => {
    const site = basicConfig.value.blog_url?.replace(/\/+$/, '');
    return new Set([path, origin + path, (site || '') + path]);
  };
  const radioLinks = computed(() => localLinks('/radio'));
  const hiddenLinks = computed(() => {
    const links = showVisitStats.value ? new Set<string>() : localLinks('/statistics');
    if (!radioEnabled.value) {
      for (const link of radioLinks.value) links.add(link);
    }
    return links;
  });
  const isHiddenLink = (url: string) => hiddenLinks.value.has(menuPath(url));
  const getPage = (path: string): ThemePageItem | undefined => allPages.value[path];

  const getMenus = (type: string): ThemeMenuItem[] => {
    const menus = allMenus.value[type] ?? [];
    const items = hiddenLinks.value.size ? hideMenuLinks(menus, hiddenLinks.value) : menus;
    if (type !== 'navigation' || !radioEnabled.value) return items;

    // 站长已在导航菜单中安排了入口时，沿用其位置和标题。
    const hasRadio = (item: ThemeMenuItem): boolean =>
      radioLinks.value.has(menuPath(item.url)) || !!item.children?.some(hasRadio);
    if (items.some(hasRadio)) return items;
    return [
      ...items,
      {
        id: -1,
        url: '/radio',
        title: getPage('/radio')?.title || $t('radio.title'),
        icon: 'ri-radio-2-line',
        sort: items.length + 1,
      },
    ];
  };

  return {
    themeConfig,
    radioEnabled,
    isHiddenLink,
    getMenus,
    getPage,
  };
}
