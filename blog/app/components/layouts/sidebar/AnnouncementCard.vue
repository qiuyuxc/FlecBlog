<script setup lang="ts">
import DOMPurify from 'isomorphic-dompurify';

const ALLOWED_TAGS = [
  'a',
  'br',
  'strong',
  'b',
  'em',
  'i',
  'u',
  's',
  'del',
  'ins',
  'mark',
  'span',
  'sub',
  'sup',
  'p',
];
const ALLOWED_ATTR = ['style', 'href', 'target'];
const DANGEROUS_STYLE_RE = /(?:expression\s*\(|url\s*\(|javascript:|vbscript:|data:)/i;
const COLOR_VALUE_RE = /^(?:#[0-9a-f]{3,8}|(?:rgb|hsl)a?\(\s*[-\d.%\s,]+\)|[a-z]+)$/i;

const isAllowedStyleValue = (property: string, value: string) => {
  if (!value || DANGEROUS_STYLE_RE.test(value)) return false;
  return property === 'color' && COLOR_VALUE_RE.test(value);
};

const sanitizeInlineStyle = (styleText: string) =>
  styleText
    .split(';')
    .map(rule => rule.trim())
    .filter(Boolean)
    .map(rule => {
      const [property, value] = rule.split(':').map(s => s.trim());
      return !property || !value || !isAllowedStyleValue(property.toLowerCase(), value)
        ? ''
        : `${property.toLowerCase()}: ${value}`;
    })
    .filter(Boolean)
    .join('; ');

const renderAnnouncementHtml = (content: string) => {
  if (!content) return '';
  const sanitized = DOMPurify.sanitize(content, {
    ALLOWED_TAGS,
    ALLOWED_ATTR,
    ALLOW_DATA_ATTR: false,
  });
  return sanitized.replace(
    /\sstyle=(['"])(.*?)\1/gi,
    (_match, quote: string, styleText: string) => {
      const safeStyle = sanitizeInlineStyle(styleText);
      return safeStyle ? ` style=${quote}${safeStyle}${quote}` : '';
    }
  );
};

const props = defineProps<{ banner?: boolean }>();
const { themeConfig } = useTheme();
const announcementHtml = computed(() =>
  renderAnnouncementHtml(themeConfig.value.announcement?.trim() || '')
);
const preview = computed(() =>
  DOMPurify.sanitize(announcementHtml.value.replace(/<br\s*\/?>|<\/p>/gi, ' '), {
    ALLOWED_TAGS: [],
    ALLOWED_ATTR: [],
  })
    .replace(/&nbsp;|\u00a0/gi, ' ')
    .trim()
);
const open = ref(false);
const readKey = 'read-announcement';

onMounted(() => {
  if (!props.banner) return;
  watch(
    announcementHtml,
    html => {
      try {
        open.value = !!preview.value && localStorage.getItem(readKey) !== html;
      } catch {
        open.value = !!preview.value;
      }
    },
    { immediate: true }
  );
});

function close() {
  open.value = false;
  try {
    localStorage.setItem(readKey, announcementHtml.value);
  } catch {
    // 浏览器可能禁用了本地存储。
  }
}
</script>

<template>
  <div v-if="preview && banner" class="home-announcement">
    <button type="button" class="announcement-banner" @click="open = true">
      <i class="ri-megaphone-line announcement-icon" />
      <strong>{{ $t('nav.announcement') }}</strong>
      <!-- eslint-disable-next-line vue/no-v-html -- 预览已移除所有标签 -->
      <span v-html="preview" />
      <i class="ri-arrow-right-s-line" />
    </button>
    <UiBaseDialog
      :model-value="open"
      :title="$t('nav.announcement')"
      @update:model-value="close"
      @confirm="close"
    >
      <!-- eslint-disable-next-line vue/no-v-html -- 使用公告标签和样式白名单 -->
      <div class="announcement-content" v-html="announcementHtml" />
    </UiBaseDialog>
  </div>
  <div v-else-if="preview" class="card-widget">
    <div class="item-headline">
      <i class="ri-megaphone-line announcement-icon" />
      <span>{{ $t('nav.announcement') }}</span>
    </div>
    <!-- eslint-disable-next-line vue/no-v-html -- 使用公告标签和样式白名单 -->
    <div class="announcement-content" v-html="announcementHtml" />
  </div>
</template>

<style lang="scss" scoped>
@use '@/assets/css/mixins' as *;

.home-announcement {
  margin: 0 auto 20px;
  padding: 0 15px;
  max-width: 1200px;

  @media (max-width: 900px) {
    padding: 0 12px;
  }
}

.announcement-banner {
  @extend .cardHover;
  display: flex;
  align-items: center;
  gap: 10px;
  padding: 12px 20px;
  width: 100%;
  font: inherit;
  cursor: pointer;
  color: var(--font-color);

  span {
    flex: 1;
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
    text-align: left;
  }
}

.announcement-icon {
  color: #e03131;
  font-size: 1.2em;
}

.announcement-content {
  line-height: 1.8;
  color: var(--font-color);
  white-space: pre-line;
  overflow-wrap: anywhere;

  :deep(p) {
    margin: 0;
  }
  :deep(p + p) {
    margin-top: 0.45rem;
  }
  :deep(a) {
    color: var(--theme-color);
    text-decoration: underline;
    text-underline-offset: 2px;
  }
}
</style>
