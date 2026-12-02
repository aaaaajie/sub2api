<template>
  <section id="referral-campaign" ref="section" class="campaign-hero scroll-mt-20" :aria-labelledby="titleId">
    <div class="campaign-main">
      <div class="campaign-intro">
        <p class="campaign-status">
          <span class="campaign-status-dot" aria-hidden="true" />
          {{ t(`campaigns.statuses.${campaign.status}`) }}
        </p>
        <h3 :id="titleId">{{ campaign.name }}</h3>
        <p class="campaign-description">{{ t('campaigns.card.description') }}</p>
        <button class="campaign-action" type="button" @click="emit('copyInviteLink')">
          <Icon name="link" size="sm" aria-hidden="true" />
          {{ t('campaigns.card.copyInviteLink') }}
          <Icon name="arrowRight" size="sm" class="campaign-action-arrow" aria-hidden="true" />
        </button>
      </div>

      <div class="campaign-reward-art">
        <dl class="campaign-tickets">
          <div class="campaign-ticket">
            <dt><Icon name="user" size="sm" aria-hidden="true" />{{ t('campaigns.card.yourReward') }}</dt>
            <dd><strong>{{ rewardAmount }}</strong><span>{{ t('campaigns.card.siteCredit') }}</span></dd>
          </div>
          <div class="campaign-ticket">
            <dt><Icon name="userPlus" size="sm" aria-hidden="true" />{{ t('campaigns.card.friendReward') }}</dt>
            <dd><strong>{{ rewardAmount }}</strong><span>{{ t('campaigns.card.siteCredit') }}</span></dd>
          </div>
        </dl>
        <span class="campaign-ticket-join" aria-hidden="true"><Icon name="link" size="sm" /></span>
      </div>
    </div>

    <ol class="campaign-steps" :aria-label="t('campaigns.entryLabel')">
      <li v-for="step in steps" :key="step.key">
        <span class="campaign-step-icon"><Icon :name="step.icon" size="sm" aria-hidden="true" /></span>
        <div>
          <p>{{ t(`campaigns.card.steps.${step.key}.title`) }}</p>
          <span>{{ t(`campaigns.card.steps.${step.key}.description`) }}</span>
        </div>
      </li>
    </ol>

    <div
      v-if="personalDeadline || rewards.length"
      class="campaign-activity"
      :class="{ 'campaign-activity-split': personalDeadline && rewards.length }"
    >
      <div v-if="personalDeadline" class="campaign-personal">
        <span class="campaign-step-icon"><Icon name="clock" size="sm" aria-hidden="true" /></span>
        <div>
          <h4>{{ t('campaigns.personal') }}</h4>
          <p>{{ t('campaigns.personalDeadline', { time: formatCampaignTime(personalDeadline) }) }}</p>
        </div>
      </div>
      <div v-if="rewards.length" class="min-w-0">
        <h4 :id="rewardsTitleId">{{ t('campaigns.card.recentRewards') }}</h4>
        <div
          class="campaign-reward-history"
          :class="{ 'campaign-reward-scroll': rewards.length > 4 }"
          :role="rewards.length > 4 ? 'region' : undefined"
          :aria-labelledby="rewards.length > 4 ? rewardsTitleId : undefined"
          :tabindex="rewards.length > 4 ? 0 : undefined"
        >
          <AffiliateCampaignRewardList :rewards="rewards" compact />
        </div>
      </div>
    </div>

    <footer class="campaign-details">
      <p>
        <Icon name="calendar" size="sm" aria-hidden="true" />
        <span>{{ t('campaigns.schedule', { start: formatCampaignTime(campaign.starts_at), end: formatCampaignTime(campaign.ends_at) }) }} · {{ t('campaigns.timeZone') }}</span>
      </p>
      <p>
        <Icon name="shield" size="sm" aria-hidden="true" />
        <span>{{ t(`campaigns.rules.${campaign.type}.refundNotice`) }}</span>
      </p>
    </footer>
  </section>
</template>

<script setup lang="ts">
import { onMounted, ref, useId } from 'vue'
import { useI18n } from 'vue-i18n'
import type { Campaign, CampaignReward } from '@/api/campaigns'
import Icon from '@/components/icons/Icon.vue'
import { formatCampaignTime } from '@/utils/campaignTime'
import AffiliateCampaignRewardList from './AffiliateCampaignRewardList.vue'

defineProps<{ campaign: Campaign; personalDeadline?: string; rewards: CampaignReward[] }>()
const emit = defineEmits<{ copyInviteLink: [] }>()
const { t } = useI18n()
const section = ref<HTMLElement | null>(null)
const titleId = useId()
const rewardsTitleId = useId()
const rewardAmount = '$0.30'
const steps = [
  { key: 'share', icon: 'link' },
  { key: 'signup', icon: 'userPlus' },
  { key: 'topup', icon: 'creditCard' }
] as const

onMounted(() => {
  const target = section.value
  if (target && window.location.hash === `#${target.id}`) {
    target.scrollIntoView({ block: 'start' })
  }
})
</script>

<style scoped>
.campaign-hero {
  --campaign-surface: #f1f4f9;
  --campaign-card: #fbfcff;
  --campaign-ink: #151b2b;
  --campaign-muted: #4d596d;
  --campaign-line: #d7dfea;
  --campaign-accent: #2d528e;
  --campaign-credit: #1c3259;
  --campaign-halo: rgb(103 151 223 / 16%);
  --campaign-ticket-shadow: rgb(21 44 85 / 12%);
  --campaign-button: #19263e;
  --campaign-button-text: #f6f8ff;
  position: relative;
  isolation: isolate;
  overflow: hidden;
  border: 1px solid var(--campaign-line);
  border-radius: 1.5rem;
  background: var(--campaign-surface);
  color: var(--campaign-ink);
}

.dark .campaign-hero {
  --campaign-surface: #10141b;
  --campaign-card: #1b2432;
  --campaign-ink: #eff4ff;
  --campaign-muted: #a8b4c7;
  --campaign-line: #2c3647;
  --campaign-accent: #b2cdff;
  --campaign-credit: #e4efff;
  --campaign-halo: rgb(104 149 231 / 21%);
  --campaign-ticket-shadow: rgb(0 0 0 / 35%);
  --campaign-button: #e4eeff;
  --campaign-button-text: #121a29;
}

.campaign-main {
  display: grid;
  grid-template-columns: minmax(0, 1fr) minmax(0, 1fr);
  align-items: center;
  gap: clamp(1.25rem, 4vw, 4rem);
  padding: 2.15rem clamp(1rem, 3vw, 2.5rem);
}

.campaign-intro {
  position: relative;
  z-index: 1;
  min-width: 0;
}

.campaign-status {
  display: inline-flex;
  align-items: center;
  gap: 0.55rem;
  font-size: 0.75rem;
  font-weight: 650;
  color: var(--campaign-accent);
}

.campaign-status-dot {
  width: 0.4rem;
  height: 0.4rem;
  border-radius: 50%;
  background: currentColor;
  box-shadow: 0 0 0 4px var(--campaign-halo);
}

.campaign-intro h3 {
  margin-top: 0.55rem;
  font-size: clamp(1.6rem, 3.1vw, 2.55rem);
  font-weight: 750;
  line-height: 1.19;
  letter-spacing: -0.035em;
  overflow-wrap: anywhere;
}

.campaign-description {
  max-width: 37ch;
  margin-top: 0.75rem;
  font-size: 0.875rem;
  line-height: 1.7;
  color: var(--campaign-muted);
}

.campaign-action {
  display: inline-flex;
  min-height: 2.65rem;
  align-items: center;
  justify-content: center;
  gap: 0.5rem;
  margin-top: 1.2rem;
  padding: 0.55rem 0.75rem;
  border-radius: 0.7rem;
  background: var(--campaign-button);
  color: var(--campaign-button-text);
  font-size: 0.8125rem;
  font-weight: 650;
  transition: box-shadow 180ms ease;
}

.campaign-action:hover {
  box-shadow: 0 0 0 4px var(--campaign-halo);
}

.campaign-action:focus-visible {
  outline: 2px solid var(--campaign-accent);
  outline-offset: 3px;
}

.campaign-action-arrow {
  margin-left: 0.4rem;
}

.campaign-reward-art {
  position: relative;
  isolation: isolate;
  width: 100%;
  max-width: 32rem;
  margin-inline: auto;
}

.campaign-tickets {
  display: grid;
  grid-template-columns: minmax(0, 1fr) minmax(0, 1fr);
  gap: clamp(0.7rem, 1.6vw, 1.4rem);
}

.campaign-reward-art::before {
  position: absolute;
  z-index: -1;
  inset: -65% -18%;
  background: radial-gradient(ellipse, var(--campaign-halo), transparent 65%);
  content: '';
  pointer-events: none;
}

.campaign-reward-art::after {
  position: absolute;
  z-index: -1;
  inset: -1.35rem -1.1rem;
  border: 1px dashed var(--campaign-line);
  border-radius: 1.3rem;
  content: '';
  pointer-events: none;
}

.campaign-ticket {
  position: relative;
  min-width: 0;
  padding: clamp(0.75rem, 1.5vw, 1.15rem);
  border: 1px solid var(--campaign-line);
  border-radius: 1rem;
  background: var(--campaign-card);
  box-shadow: 0 0.9rem 1.65rem var(--campaign-ticket-shadow);
}

.campaign-ticket::before {
  position: absolute;
  top: 0;
  right: 0.85rem;
  left: 0.85rem;
  height: 1px;
  background: linear-gradient(90deg, transparent, var(--campaign-accent), transparent);
  opacity: 0.55;
  content: '';
}

.campaign-ticket::after {
  position: absolute;
  right: 0.75rem;
  bottom: 0.85rem;
  width: 1.8rem;
  height: 0.65rem;
  background: repeating-linear-gradient(90deg, currentColor 0 1px, transparent 1px 4px);
  color: var(--campaign-accent);
  opacity: 0.24;
  content: '';
}

.campaign-ticket dt {
  display: flex;
  align-items: center;
  gap: 0.4rem;
  padding-bottom: 0.7rem;
  border-bottom: 1px dashed var(--campaign-line);
  color: var(--campaign-accent);
  font-size: 0.75rem;
  font-weight: 650;
}

.campaign-ticket dt svg {
  flex-shrink: 0;
}

.campaign-ticket dd {
  display: grid;
  gap: 0.25rem;
  padding-top: 0.65rem;
}

.campaign-ticket strong {
  font-family: ui-monospace, 'SF Mono', 'Cascadia Mono', Menlo, monospace;
  font-size: clamp(1.45rem, 3.3vw, 2.85rem);
  font-weight: 650;
  line-height: 1.05;
  letter-spacing: -0.08em;
  color: var(--campaign-credit);
}

.campaign-ticket dd span {
  padding-right: 1.75rem;
  color: var(--campaign-muted);
  font-size: 0.6875rem;
}

.campaign-ticket-join {
  position: absolute;
  z-index: 1;
  top: 50%;
  left: 50%;
  display: grid;
  width: 1.8rem;
  height: 1.8rem;
  place-items: center;
  transform: translate(-50%, -50%);
  border: 1px solid var(--campaign-line);
  border-radius: 50%;
  background: var(--campaign-surface);
  color: var(--campaign-accent);
}

.campaign-steps {
  position: relative;
  display: grid;
  grid-template-columns: repeat(3, minmax(0, 1fr));
  gap: 0.5rem 1.25rem;
  margin-inline: clamp(1rem, 3vw, 2.5rem);
  padding-block: 0.95rem;
  border-block: 1px solid var(--campaign-line);
}

.campaign-steps li {
  display: flex;
  align-items: flex-start;
  gap: 0.65rem;
  min-width: 0;
}

.campaign-step-icon {
  display: grid;
  width: 1.85rem;
  height: 1.85rem;
  flex-shrink: 0;
  place-items: center;
  border: 1px solid var(--campaign-line);
  border-radius: 0.5rem;
  background: var(--campaign-card);
  color: var(--campaign-accent);
}

.campaign-steps li p {
  font-size: 0.8125rem;
  font-weight: 650;
}

.campaign-steps li div > span {
  display: block;
  margin-top: 0.1rem;
  color: var(--campaign-muted);
  font-size: 0.75rem;
  line-height: 1.5;
}

.campaign-activity {
  position: relative;
  display: grid;
  grid-template-columns: minmax(0, 1fr);
  gap: 1rem 2rem;
  margin-inline: clamp(1rem, 3vw, 2.5rem);
  padding-block: 1rem;
  border-bottom: 1px solid var(--campaign-line);
}

.campaign-activity h4 {
  font-size: 0.8125rem;
  font-weight: 650;
}

.campaign-personal {
  display: flex;
  align-items: flex-start;
  gap: 0.65rem;
}

.campaign-personal p {
  margin-top: 0.25rem;
  color: var(--campaign-muted);
  font-size: 0.75rem;
  line-height: 1.55;
}

.campaign-reward-history {
  margin-top: 0.12rem;
}

.campaign-reward-scroll {
  max-height: 12rem;
  overflow-y: auto;
}

.campaign-reward-scroll:focus-visible {
  outline: 2px solid var(--campaign-accent);
  outline-offset: 3px;
}

@media (min-width: 768px) {
  .campaign-activity-split {
    grid-template-columns: minmax(0, 1fr) minmax(0, 1.7fr);
  }
}

.campaign-details {
  position: relative;
  display: flex;
  flex-wrap: wrap;
  justify-content: space-between;
  gap: 0.55rem 1.25rem;
  padding: 0.9rem clamp(1rem, 3vw, 2.5rem) 1rem;
  color: var(--campaign-muted);
  font-size: 0.6875rem;
  line-height: 1.65;
}

.campaign-details p {
  display: flex;
  align-items: baseline;
  gap: 0.45rem;
}

.campaign-details svg {
  align-self: start;
  flex-shrink: 0;
  margin-top: 0.12rem;
  color: var(--campaign-accent);
}

@media (max-width: 767px) {
  .campaign-main {
    grid-template-columns: minmax(0, 1fr);
    gap: 1.85rem;
    padding-block: 1.4rem;
  }

  .campaign-reward-art {
    padding-inline: 0.25rem;
  }

  .campaign-reward-art::before {
    inset-inline: -0.6rem;
  }

  .campaign-reward-art::after {
    inset: -0.6rem -0.3rem;
    border-radius: 1rem;
  }
}

@media (max-width: 639px) {
  .campaign-steps {
    grid-template-columns: minmax(0, 1fr);
    gap: 0.75rem;
  }

  .campaign-action {
    min-height: 2.8rem;
  }
}

@media (prefers-reduced-motion: no-preference) {
  .campaign-ticket {
    animation: campaign-ticket-enter 460ms cubic-bezier(0.2, 0.75, 0.25, 1) both;
  }

  .campaign-ticket:last-child {
    animation-delay: 85ms;
  }
}

@keyframes campaign-ticket-enter {
  from {
    opacity: 0;
    transform: translateY(8px);
  }

  to {
    opacity: 1;
    transform: translateY(0);
  }
}
</style>
