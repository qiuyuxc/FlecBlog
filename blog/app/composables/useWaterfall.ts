import { onUnmounted, ref } from 'vue';
import { useEventListener } from '@vueuse/core';

export interface WaterfallOptions {
  containerSelector: string;
  columns?: number;
  gap?: number;
  debounceDelay?: number;
  breakpoints?: { mobile: number; tablet: number };
}

export function useWaterfall(options: WaterfallOptions) {
  const {
    containerSelector,
    columns = 3,
    gap = 15,
    debounceDelay = 150,
    breakpoints = { mobile: 768, tablet: 1200 },
  } = options;
  const isLayoutReady = ref(false);
  let timer: ReturnType<typeof setTimeout> | undefined;
  let observer: ResizeObserver | undefined;

  function layout() {
    const container = document.querySelector<HTMLElement>(containerSelector);
    if (!container || !container.clientWidth) return;
    const items = Array.from(container.children) as HTMLElement[];
    const width = window.innerWidth;
    const cols = width <= breakpoints.mobile ? 1 : width <= breakpoints.tablet ? 2 : columns;
    const columnWidth = (container.clientWidth - gap * (cols - 1)) / cols;
    const heights = new Array<number>(cols).fill(0);

    // 先统一列宽再测量，封面由 CSS 预留比例，图片请求不参与排版。
    for (const item of items) item.style.width = `${columnWidth}px`;
    const sizes = items.map(item => item.offsetHeight);
    items.forEach((item, index) => {
      const top = Math.min(...heights);
      const column = heights.indexOf(top);
      item.style.position = 'absolute';
      item.style.left = `${column * (columnWidth + gap)}px`;
      item.style.top = `${top}px`;
      heights[column] = top + (sizes[index] ?? 0) + gap;
    });
    container.style.height = `${Math.max(...heights)}px`;
    isLayoutReady.value = true;
  }

  function scheduleLayout() {
    clearTimeout(timer);
    timer = setTimeout(layout, debounceDelay);
  }

  function waterfall() {
    observer?.disconnect();
    const container = document.querySelector(containerSelector);
    if (!container) return;
    layout();
    observer = new ResizeObserver(scheduleLayout);
    observer.observe(container);
    for (const item of container.children) observer.observe(item);
  }

  useEventListener('resize', scheduleLayout);
  onUnmounted(() => {
    clearTimeout(timer);
    observer?.disconnect();
  });

  return { waterfall, isLayoutReady };
}
