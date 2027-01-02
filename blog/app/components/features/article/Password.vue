<script setup lang="ts">
import { unlockArticle } from '~/composables/api/article';
import type { Article } from '~~/types/article';

const props = defineProps<{ slug: string }>();
const emit = defineEmits<{ unlock: [article: Article] }>();
const password = ref('');
const busy = ref(false);
const error = ref('');

async function read() {
  if (busy.value || !password.value) return;
  busy.value = true;
  error.value = '';
  try {
    const article = await unlockArticle(props.slug, password.value);
    password.value = '';
    emit('unlock', article);
  } catch (err) {
    error.value = err instanceof Error ? err.message : $t('error.requestFailed');
  } finally {
    busy.value = false;
  }
}
</script>

<template>
  <form class="article-lock" @submit.prevent="read">
    <i class="ri-lock-2-line" aria-hidden="true" />
    <label for="post-password">{{ $t('post.protected') }}</label>
    <input
      id="post-password"
      v-model="password"
      type="password"
      autocomplete="off"
      :placeholder="$t('post.password')"
      :disabled="busy"
      required
    />
    <span v-if="error" role="alert">{{ error }}</span>
    <button type="submit" :disabled="busy || !password">
      {{ busy ? $t('common.processing') : $t('post.unlock') }}
    </button>
  </form>
</template>

<style scoped lang="scss">
.article-lock {
  width: min(100%, 320px);
  margin: 24px auto;
  display: grid;
  gap: 14px;
  text-align: center;

  i {
    font-size: 2rem;
    color: var(--theme-color);
    line-height: 1;

    [data-theme='dark'] & {
      color: var(--font-color);
    }
  }

  input,
  button {
    min-width: 0;
    padding: 10px 14px;
    font: inherit;
    line-height: 1.5;
    border-radius: 10px;
  }

  input {
    border: 1px solid var(--flec-border);
    color: inherit;
    background: var(--flec-page-bg);
  }

  [role='alert'] {
    font-size: 0.9rem;
    color: #d44747;
  }

  button {
    color: white;
    background: var(--flec-btn);

    &:disabled {
      cursor: default;
      opacity: 0.65;
    }
  }
}
</style>
