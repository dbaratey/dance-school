<script setup>
import { ref, computed, onMounted, onUnmounted, watch } from "vue";
import { RefreshCw, Copy, Check, Landmark, QrCode } from "lucide-vue-next";
import { api, base, rub, today } from "./ui";
import SubscriptionLines from "./SubscriptionLines.vue";
import WelcomeGift from "./WelcomeGift.vue";
import PaymentQR from "./PaymentQR.vue";
const props = defineProps({ studio: Object });
const month = ref(today().slice(0, 7)),
  bill = ref(),
  error = ref(""),
  loading = ref(false),
  copied = ref(false),
  copyError = ref(false);
const transfer = computed(() => bill.value?.transfer);
const rows = computed(() => {
  const t = transfer.value;
  if (!t) return [];
  return [
    ["Получатель", t.recipient],
    ["ИНН", t.inn],
    ["КПП", t.kpp],
    ["Расчётный счёт", t.account],
    ["Банк", t.bank],
    ["БИК", t.bic],
    ["Корр. счёт", t.correspondent],
    ["Назначение", t.purpose],
    ["Сумма", rub(bill.value.due / 100)],
  ].filter(([, v]) => v);
});
let seq = 0,
  timer,
  copyTimer;
async function load(reset = false) {
  const id = ++seq;
  if (reset) bill.value = null;
  if (!/^\d{4}-(0[1-9]|1[0-2])$/.test(month.value)) {
    error.value = "Выберите расчётный месяц";
    loading.value = false;
    return;
  }
  loading.value = true;
  try {
    const result = await api(
      base(props.studio.id) + "/subscription?month=" + month.value,
    );
    if (id !== seq) return;
    bill.value = result;
    error.value = "";
  } catch (e) {
    if (id !== seq) return;
    bill.value = null;
    error.value =
      e.status === 404 ? "За этот месяц нет данных о подписке." : e.message;
  } finally {
    if (id === seq) loading.value = false;
  }
}
watch(month, () => load(true), { immediate: true });
watch(
  () => transfer.value?.payload,
  () => {
    copied.value = false;
    copyError.value = false;
  },
);
function check() {
  if (!document.hidden && !loading.value) load();
}
onMounted(() => {
  window.addEventListener("focus", check);
  document.addEventListener("visibilitychange", check);
  timer = setInterval(check, 15000);
});
onUnmounted(() => {
  ++seq;
  clearInterval(timer);
  clearTimeout(copyTimer);
  window.removeEventListener("focus", check);
  document.removeEventListener("visibilitychange", check);
});
async function copy() {
  try {
    await navigator.clipboard.writeText(
      rows.value.map(([k, v]) => k + ": " + v).join("\n"),
    );
    copyError.value = false;
    copied.value = true;
    clearTimeout(copyTimer);
    copyTimer = setTimeout(() => (copied.value = false), 2600);
  } catch {
    copyError.value = true;
  }
}
</script>
<template>
  <div class="scroll billing">
    <div class="spread wrap bar">
      <h2>{{ studio.name }}</h2>
      <div class="row">
        <input
          type="month"
          min="2000-01"
          max="9998-12"
          aria-label="Расчётный месяц"
          v-model="month"
        />
        <button
          aria-label="Обновить расчёт"
          title="Обновить расчёт"
          @click="load()"
          :disabled="loading"
        >
          <RefreshCw :size="16" />
        </button>
      </div>
    </div>
    <p v-if="error" role="alert" class="panel">{{ error }}</p>
    <div v-else-if="bill" class="columns">
      <div class="stack">
        <section class="panel stack">
          <div class="spread wrap">
            <h3>Расчёт за месяц</h3>
            <span class="mode">{{
              bill.rates.mode === "daily" ? "Подневный тариф" : "Месячный тариф"
            }}</span>
          </div>
          <SubscriptionLines :units="bill" :rates="bill.rates" />
          <div class="spread line">
            <span>Начислено</span><strong>{{ rub(bill.total / 100) }}</strong>
          </div>
          <div class="spread" v-if="bill.giftUsed">
            <span>Списано из подарка</span
            ><strong>−{{ rub(bill.giftUsed / 100) }}</strong>
          </div>
          <div class="spread">
            <span>Оплачено</span><strong>{{ rub(bill.paid / 100) }}</strong>
          </div>
          <div class="spread total">
            <strong>{{
              bill.credit ? "Переплата" : "К оплате"
            }}</strong><strong>{{
              rub((bill.credit || bill.due) / 100)
            }}</strong>
          </div>
          <WelcomeGift :bill="bill" />
          <small v-if="bill.rates.mode !== 'daily'"
            >Брони учитываются по дате аренды. Отменённые брони не входят в
            расчёт.</small
          >
        </section>
        <section v-if="transfer" class="panel stack details">
          <h3 class="row"><Landmark :size="18" />Реквизиты для перевода</h3>
          <dl>
            <div v-for="[label, value] in rows" :key="label">
              <dt>{{ label }}</dt>
              <dd>{{ value }}</dd>
            </div>
          </dl>
          <button @click="copy">
            <component :is="copied ? Check : Copy" :size="16" />{{
              copied ? "Скопировано" : "Скопировать реквизиты"
            }}
          </button>
          <small v-if="copyError"
            >Выделите и скопируйте реквизиты вручную.</small
          >
        </section>
      </div>
      <section v-if="transfer" class="panel stack payment">
        <h3 class="row"><QrCode :size="19" />Оплата по QR-коду</h3>
        <PaymentQR :payload="transfer.payload" :due="bill.due" :month="month" />
        <div class="payee stack tight">
          <strong>{{ transfer.recipient }}</strong><small
            >Счёт •••• {{ transfer.account.slice(-4) }}</small
          >
        </div>
        <p>
          Откройте QR-код в приложении банка. Перед переводом сверьте
          получателя, счёт и сумму.
        </p>
        <small
          >Администратор платформы подтвердит оплату после поступления денег.
          Если вы уже перевели деньги, дождитесь подтверждения.</small
        >
      </section>
      <section v-else class="panel stack">
        <h3 v-if="bill.due">Реквизиты ещё не заданы</h3>
        <h3 v-else class="row success">
          <Check :size="18" />{{
            bill.giftUsed && !bill.paid
              ? "Покрыто подарком"
              : bill.total
                ? "Подписка оплачена"
                : "К оплате 0 ₽"
          }}
        </h3>
        <p v-if="bill.due">
          Для оплаты по QR-коду обратитесь к администратору платформы.
        </p>
        <p v-else>За выбранный месяц перевод не требуется.</p>
      </section>
    </div>
    <p v-else>Загружаем расчёт…</p>
  </div>
</template>
<style scoped>
.mode {
  background: #f3f1ff;
  color: #5943bc;
  border-radius: 8px;
  padding: 5px 9px;
  font-weight: 600;
  font-size: 12px;
}
.billing {
  width: 100%;
  max-width: 1120px;
  padding: 2px 6px 24px 2px;
  font-size: 14px;
}
.bar {
  margin-bottom: 20px;
  gap: 12px;
}
.bar h2 {
  overflow-wrap: anywhere;
  font-size: 20px;
}
.columns {
  display: grid;
  grid-template-columns: minmax(0, 1.3fr) minmax(320px, 1fr);
  gap: 20px;
  align-items: start;
}
.columns .stack {
  min-width: 0;
}
.line {
  border-top: 1px solid var(--line);
  padding-top: 16px;
}
.total {
  background: #f3f1ff;
  color: #5943bc;
  border-radius: 12px;
  padding: 15px;
  font-size: 18px;
}
.payment h3 {
  justify-content: center;
}
.payment p {
  line-height: 1.55;
}
.payee {
  text-align: center;
}
.success {
  color: #147258;
}
dl,
dd {
  margin: 0;
}
dl > div {
  display: grid;
  grid-template-columns: 125px minmax(0, 1fr);
  line-height: 1.5;
  margin: 6px 0;
}
dt {
  color: #676f84;
}
dd {
  font-variant-numeric: tabular-nums;
  user-select: all;
}
@media (max-width: 1100px) {
  dl > div {
    grid-template-columns: 1fr;
  }
}
@media (max-width: 920px) {
  .columns,
  .columns > .stack:first-child {
    display: flex;
    flex-direction: column;
    align-items: stretch;
  }
  .columns > .stack:first-child {
    display: contents;
  }
  .details {
    order: 2;
  }
  .billing {
    padding-right: 2px;
  }
  .bar .row {
    flex: 1 1 240px;
  }
  .bar input {
    width: 100%;
    min-width: 0;
  }
  .total {
    font-size: 16px;
  }
}
</style>
