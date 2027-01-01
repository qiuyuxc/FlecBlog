<script setup lang="ts">
import DOMPurify from 'isomorphic-dompurify';

const props = defineProps<{ content: string }>();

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

const html = computed(() => renderAnnouncementHtml(props.content));
</script>

<template>
  <!-- eslint-disable-next-line vue/no-v-html -- 使用公告标签和样式白名单 -->
  <div class="announcement-content" v-html="html" />
</template>

<style lang="scss" scoped>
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
