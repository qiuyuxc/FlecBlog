/** 用 URL 保存列表页码，刷新和浏览器前进、后退时仍能定位到当前页。 */
export function usePageQuery() {
  const route = useRoute();
  const page = computed(() => {
    const raw = route.query.page;
    const value = Number(raw);
    return typeof raw === 'string' && Number.isSafeInteger(value) && value > 0 ? value : 1;
  });

  async function changePage(next: number) {
    await navigateTo({
      path: route.path,
      query: { ...route.query, page: next === 1 ? undefined : next },
    });
    scrollToTop();
  }

  return { page, changePage };
}
