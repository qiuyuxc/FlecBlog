<script lang="ts" setup>
import type { DonationMethod } from '~~/types/theme';
import { getSettingGroup } from '~/composables/api/sysconfig';

defineProps<{ article: { id: number; tags: Array<{ id: number; name: string; url: string }> } }>();
const { themeConfig } = useTheme();
const { data: epay } = useAsyncData('epay', () => getSettingGroup('epay'));
const epayEnabled = computed(() => epay.value?.enabled === 'true');
const showModal = ref(false);
const methods = computed(() => {
  const items = parseJSON<DonationMethod[]>(themeConfig.value.donation_methods, []);
  if (!Array.isArray(items)) return [];
  return items.flatMap(item => {
    const qrcode = themeImage(item?.qrcode);
    const url = themeLink(item?.url);
    if (!qrcode && !url) return [];
    const name = item.name?.trim() || $t('article.reward');
    return [{ name, icon: item.icon, qrcode, url }];
  });
});
const demoEnabled = computed(
  () => parseJSON<boolean>(themeConfig.value.donation_demo_enabled, false) === true
);
const hasDonation = computed(
  () => methods.value.length > 0 || demoEnabled.value || epayEnabled.value
);
</script>

<template>
  <div v-if="article.tags?.length || hasDonation" class="wrapper">
    <div v-if="article.tags?.length" class="tags">
      <a v-for="tag in article.tags" :key="tag.id" :href="tag.url">{{ tag.name }}</a>
    </div>
    <button v-if="hasDonation" type="button" class="donate" @click="showModal = true">
      <i class="ri-heart-line" />
      <span>{{ $t('article.reward') }}</span>
    </button>
    <FeaturesModalsDonationModal
      v-if="showModal"
      v-model="showModal"
      :methods="methods"
      :demo-enabled="demoEnabled"
      :epay-enabled="epayEnabled"
      :article-id="article.id"
    />
  </div>
</template>

<style lang="scss" scoped>
.wrapper {
  display: flex;
  justify-content: space-between;
  align-items: center;
  gap: 16px;
  margin-top: 20px;
}
.tags {
  display: flex;
  flex-wrap: nowrap;
  gap: 10px;
  flex: 1;
  min-width: 0;
  overflow-x: auto;
  overflow-y: hidden;
  scrollbar-width: none;
  -webkit-overflow-scrolling: touch;
  &::-webkit-scrollbar {
    display: none;
  }
  a {
    flex: 0 0 auto;
    padding: 1px 8px;
    border: 1px solid var(--theme-color);
    border-radius: 8px;
    color: var(--theme-color);
    text-decoration: none;
    font-size: 0.85rem;
    white-space: nowrap;
    &:hover {
      background: var(--theme-color);
      color: #fff;
    }
  }
}
.donate {
  display: flex;
  align-items: center;
  gap: 4px;
  padding: 4px 12px;
  border: 1px solid #e74c3c;
  border-radius: 8px;
  background: transparent;
  color: #e74c3c;
  font-size: 0.85rem;
  cursor: pointer;
  transition: all 0.3s;
  flex-shrink: 0;
  i {
    font-size: 1rem;
  }
  &:hover {
    background: #e74c3c;
    color: #fff;
  }
}
@media (max-width: 600px) {
  .wrapper {
    gap: 10px;
  }
  .donate {
    padding-inline: 10px;
  }
}
</style>
