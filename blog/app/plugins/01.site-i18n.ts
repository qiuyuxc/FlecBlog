import { getThemeConfig } from '~/composables/api/theme';

/** 每次 SSR 请求并行加载站点与主题配置，组件和其他插件复用当前请求的结果。 */
export default defineNuxtPlugin(async () => {
  const [{ data }] = await Promise.all([
    useAsyncData('sysconfig-fetch', fetchAllGroups),
    useAsyncData('theme-fetch', getThemeConfig),
  ]);
  const meta = setLanguage(data.value?.basic?.site_language);
  setTimezone(data.value?.basic?.site_timezone);
  updateSiteConfig({ currentLocale: meta.language });
});
