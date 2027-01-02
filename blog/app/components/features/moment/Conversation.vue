<script setup lang="ts">
import type { Comment, GuestInfo, Moment } from '~~/types';
import { createComment, deleteComment } from '~/composables/api/comment';
import { setMomentLiked } from '~/composables/api/moment';

const props = defineProps<{ moment: Moment }>();
const active = defineModel<number | null>('active', { required: true });
const { userInfo } = useUser();
const { open: showLogin } = useLoginModal();
const toast = useToast();
const comments = ref<Comment[]>([]);
const likes = ref<NonNullable<Moment['likes']>>([]);
const liking = ref(false);
const liked = computed(() => likes.value.some(item => item.user_id === userInfo.value?.id));
const deleting = ref(false);
const deleteId = ref<number | null>(null);
const replyingToId = ref<number | null>(null);
const replyingToNickname = ref('');
const editing = computed(() => active.value === props.moment.id);

watch(
  () => props.moment,
  moment => {
    comments.value = [...(moment.comments ?? [])];
    likes.value = [...(moment.likes ?? [])];
  },
  { immediate: true }
);

const rows = computed(() =>
  comments.value.map(comment => ({
    comment,
    html: renderSimpleMarkdown(comment.content),
  }))
);

async function toggleLike() {
  const user = userInfo.value;
  if (!user) return showLogin();
  if (liking.value) return;
  const next = !liked.value;
  liking.value = true;
  try {
    await setMomentLiked(props.moment.id, next);
    if (next) likes.value.push({ user_id: user.id, nickname: user.nickname });
    else likes.value = likes.value.filter(item => item.user_id !== user.id);
  } catch (error) {
    toast.error((error as Error).message);
  } finally {
    liking.value = false;
  }
}

function cancelReply() {
  if (editing.value) active.value = null;
  replyingToId.value = null;
  replyingToNickname.value = '';
}

function startReply(id: number | null = null, nickname = '') {
  if (editing.value && replyingToId.value === id) return cancelReply();
  replyingToId.value = id;
  replyingToNickname.value = nickname;
  active.value = props.moment.id;
}

function replyFromText(event: MouseEvent, comment: Comment) {
  if ((event.target as Element).closest('a, img') || window.getSelection()?.toString()) return;
  startReply(comment.id, comment.user.nickname);
}

async function submit(content: string, guest?: GuestInfo, parentId?: number) {
  const comment = await createComment({
    target_type: 'moment',
    target_key: props.moment.id,
    content,
    parent_id: parentId,
    ...guest,
  });
  comments.value.push(comment);
  if ((parentId ?? null) === replyingToId.value) cancelReply();
}

async function withdraw(id: number) {
  await deleteComment(id);
  removeVisibleComment(comments.value, id);
  if (replyingToId.value === id) cancelReply();
}

async function confirmDelete() {
  if (!deleteId.value || deleting.value) return;
  deleting.value = true;
  try {
    await withdraw(deleteId.value);
    deleteId.value = null;
  } catch (error) {
    toast.error((error as Error).message);
  } finally {
    deleting.value = false;
  }
}

provideCommentContext({
  targetType: computed(() => 'moment' as const),
  targetKey: computed(() => props.moment.id),
  showLogin,
  addComment: submit,
  addReply: (id, content, guest) => submit(content, guest, id),
  deleteComment: withdraw,
  replyState: { replyingToId, replyingToNickname, startReply, cancelReply },
});
</script>

<template>
  <footer class="moment-bar">
    <time :datetime="moment.publish_time">{{ formatMomentTime(moment.publish_time) }}</time>
    <button
      type="button"
      :disabled="liking"
      :aria-pressed="liked"
      :aria-label="$t(liked ? 'moment.unlike' : 'moment.like')"
      @click="toggleLike"
    >
      <i :class="liked ? 'ri-heart-fill' : 'ri-heart-line'" />
      <span v-if="likes.length">{{ likes.length }}</span>
    </button>
    <button
      type="button"
      :aria-expanded="editing"
      :aria-label="$t('moment.commentThis')"
      @click="startReply()"
    >
      <i class="ri-chat-3-line" />
      <span v-if="rows.length">{{ rows.length }}</span>
    </button>
  </footer>
  <div v-if="likes.length || rows.length" class="conversation">
    <div v-if="likes.length" class="likes">
      <i class="ri-heart-line" />
      <span v-for="person in likes" :key="person.user_id">{{ person.nickname }}</span>
    </div>
    <div
      v-for="{ comment, html } in rows"
      :id="`comment-${comment.id}`"
      :key="comment.id"
      class="row"
    >
      <i v-if="comment.is_pinned" class="ri-pushpin-fill" />
      <button
        type="button"
        :aria-label="$t('comment.replyTo', { name: comment.user.nickname })"
        @click="startReply(comment.id, comment.user.nickname)"
      >
        {{ comment.user.nickname }}
      </button>
      <UiUserMedals :medals="comment.user.medals" />
      <template v-if="comment.reply_user">
        {{ $t('moment.reply') }} <strong>{{ comment.reply_user.nickname }}</strong>
      </template>
      <span>{{ $t('common.colon') }}</span>
      <!-- eslint-disable-next-line vue/no-v-html -- 评论内容经 renderSimpleMarkdown 白名单净化 -->
      <div class="body markdown-body" @click="replyFromText($event, comment)" v-html="html" />
      <button
        v-if="userInfo?.id === comment.user.id"
        type="button"
        class="delete"
        @click="deleteId = comment.id"
      >
        {{ $t('common.delete') }}
      </button>
    </div>
  </div>
  <div v-if="editing" class="composer">
    <FeaturesCommentInput
      :key="replyingToId ?? 0"
      :comment-id="replyingToId ?? undefined"
      :reply-to="replyingToNickname"
    />
  </div>
  <UiBaseDialog
    v-if="deleteId"
    :model-value="true"
    :title="$t('comment.deleteComment')"
    :confirm-text="$t('common.confirmDelete')"
    :loading="deleting"
    @update:model-value="deleteId = null"
    @confirm="confirmDelete"
  >
    {{ $t('comment.deleteConfirm') }}
  </UiBaseDialog>
</template>

<style scoped lang="scss">
button {
  padding: 0;
  background: none;
  border: 0;
  cursor: pointer;
  color: inherit;
  font: inherit;
}

.moment-bar {
  display: flex;
  align-items: center;
  margin-top: 6px;
  font-size: 0.82rem;
  color: var(--flec-moment-date);

  time {
    margin-right: auto;
  }
  button {
    display: inline-flex;
    align-items: center;
    gap: 4px;
    padding: 6px 9px;
    border-radius: 6px;
    i {
      font-size: 1.1rem;
    }
    &:hover,
    &[aria-expanded='true'] {
      color: var(--theme-color);
      background: var(--flec-moment-card-bg);
    }
    &[aria-pressed='true'] {
      color: #d95562;
    }
  }
}

.conversation {
  padding: 7px 12px;
  margin-top: 5px;
  border-radius: 6px;
  font-size: 0.92rem;
  line-height: 1.7;
  overflow-wrap: anywhere;
  background: var(--flec-moment-card-bg);
  color: var(--flec-moment-font);
}

.likes,
.row button,
.row strong {
  color: var(--theme-color);
  font-weight: 600;
}

.likes {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  column-gap: 8px;

  &:not(:last-child) {
    border-bottom: 1px solid var(--flec-moment-divider);
    padding-bottom: 6px;
    margin-bottom: 5px;
  }
}

.row {
  padding: 2px 0;
  scroll-margin-top: 90px;
  &:target {
    background: var(--flec-heavy-bg);
  }
  button:hover {
    text-decoration: underline;
  }
  .delete {
    margin-left: 8px;
    font-size: 0.8rem;
    font-weight: 400;
    color: var(--flec-moment-date);
  }
}

.body {
  display: inline;
  color: inherit;
  cursor: pointer;
  font: inherit;
  :deep(p) {
    margin: 0;
  }
  :deep(p:first-child) {
    display: inline;
  }
  :deep(img) {
    max-width: 100%;
    max-height: 260px;
  }
  :deep(pre) {
    overflow: auto;
  }
}

.composer :deep(.comment-input) {
  margin: 8px 0 0;
  padding: 10px;
  background: var(--flec-moment-card-bg);
}
</style>
