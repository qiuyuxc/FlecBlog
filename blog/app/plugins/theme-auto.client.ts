const minutes = (time: string) => {
  const [hour, minute] = time.split(':').map(Number);
  return Number(hour) * 60 + Number(minute);
};

export default defineNuxtPlugin(() => {
  const { themeConfig } = useTheme();
  const { isDark, mode } = useDarkMode();
  const root = document.documentElement;
  const media = window.matchMedia('(prefers-color-scheme: dark)');
  let timer: ReturnType<typeof setTimeout> | undefined;

  const apply = () => {
    clearTimeout(timer);
    root.dataset.themeMode = mode.value;
    isDark.value = mode.value === 'dark';
    if (mode.value === 'auto') {
      const light = minutes(themeConfig.value.theme_light_start || '06:00');
      const dark = minutes(themeConfig.value.theme_dark_start || '18:00');
      if (light === dark || !Number.isFinite(light + dark)) {
        isDark.value = media.matches;
      } else {
        const now = siteNow();
        const current = now.hour() * 60 + now.minute();
        isDark.value =
          light < dark ? current < light || current >= dark : current >= dark && current < light;
        const until = (start: number) => (start - current + 1440) % 1440 || 1440;
        const delay = Math.min(until(light), until(dark)) * 60_000 - now.second() * 1000;
        timer = setTimeout(apply, delay);
      }
    }
    root.dataset.theme = isDark.value ? 'dark' : 'light';
  };

  const readMode = (value?: string | null) => {
    mode.value = value === 'dark' || value === 'light' ? value : 'auto';
  };
  readMode(root.dataset.themeMode);
  watch([themeConfig, mode], apply, { immediate: true });
  useEventListener(media, 'change', apply);
  useEventListener(document, 'visibilitychange', apply);
  useEventListener(window, 'storage', event => {
    if (event.key === 'theme-mode' || event.key === null) readMode(event.newValue);
  });
});
