type ThemeMode = 'auto' | 'light' | 'dark';
const nextMode = { auto: 'light', light: 'dark', dark: 'auto' } as const;
const icons = { auto: 'ri-contrast-2-line', light: 'ri-sun-line', dark: 'ri-moon-line' };

// 旧版 theme 同时记录自动切换的结果，无法作为用户偏好使用。
const mode = ref<ThemeMode>('auto');
const isDark = ref(false);

export function useDarkMode() {
  const themeLabel = computed(() =>
    $t('nav.themeMode', {
      current: $t(`nav.${mode.value}`),
      next: $t(`nav.${nextMode[mode.value]}`),
    })
  );
  const themeIcon = computed(() => icons[mode.value]);

  const toggleTheme = () => {
    mode.value = nextMode[mode.value];
    try {
      localStorage.setItem('theme-mode', mode.value);
    } catch {
      // 禁用持久化存储时仍允许本次访问切换。
    }
  };

  return { mode, isDark, toggleTheme, themeLabel, themeIcon };
}
