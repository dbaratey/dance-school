<script setup>
import { computed, ref, onMounted } from "vue";
import {
  X,
  ArrowUpRight,
  Pause,
  Play,
  Check,
  Phone,
  MapPin,
} from "lucide-vue-next";
import SubscriptionLines from "./SubscriptionLines.vue";
import WelcomeGift from "./WelcomeGift.vue";
import BankAccount from "./BankAccount.vue";
import { api, rub, tel } from "./ui";

const props = defineProps({ studio: Object, month: String });
const emit = defineEmits(["close", "saved", "expired"]);
const dialog = ref(),
  panel = ref("Тариф"),
  busy = ref(false),
  error = ref(""),
  message = ref("");
const account = computed(() => props.studio);
const path = "platform/businesses/" + props.studio.id;
const mode = ref(props.studio.rates.mode);
const daily = computed(() => mode.value === "daily");
const drafts = ref(
  Object.fromEntries(
    [props.studio.rates, props.studio.otherRates].map((r) => [
      r.mode,
      { base: r.base / 100, perRoom: r.perRoom / 100 },
    ]),
  ),
);
const bookingFee = ref(props.studio.rates.perBooking / 100);
const cents = (n) => Math.round(Number(n) * 100);
const rates = computed(() => ({
  mode: mode.value,
  base: cents(drafts.value[mode.value].base),
  perRoom: cents(drafts.value[mode.value].perRoom),
  perBooking: cents(bookingFee.value),
}));
function switchMode(value) {
  mode.value = value;
  error.value = "";
  message.value = "";
}
const payments = ref([]),
  amount = ref(""),
  note = ref("");
const monthLabel = new Date(props.month + "-01").toLocaleDateString("ru-RU", {
  year: "numeric",
  month: "long",
  timeZone: "UTC",
});
function date(v) {
  return new Date(v).toLocaleString("ru-RU", {
    timeZone: "Europe/Moscow",
    dateStyle: "short",
    timeStyle: "short",
  });
}
async function ledger() {
  payments.value = await api(path + "/payments?month=" + props.month);
}
onMounted(async () => {
  dialog.value.showModal();
  try {
    await ledger();
  } catch (e) {
    error.value = e.message;
  }
});
async function change(action, data, method, msg) {
  if (busy.value) return;
  busy.value = true;
  error.value = "";
  message.value = "";
  try {
    await api(
      path + action,
      { ...data, version: account.value.version },
      method,
    );
    if (action.startsWith("/payments")) {
      amount.value = "";
      note.value = "";
    }
    await propsReload();
    message.value = msg;
  } catch (e) {
    error.value = e.message;
    if (e.status === 401) emit("expired");
  } finally {
    busy.value = false;
  }
}
const propsReload = async () => {
  const result = await api("platform/businesses?month=" + props.month);
  emit("saved", result.businesses);
  await ledger();
};
async function saveRates() {
  await change(
    "/rates",
    {
      month: props.month,
      ...rates.value,
    },
    "PUT",
    "Тариф сохранён",
  );
  dialog.value?.scrollTo({ top: 0 });
}
function record() {
  change(
    "/payments",
    { month: props.month, amount: cents(amount.value), note: note.value },
    "POST",
    "Оплата учтена",
  );
}
function revoke(p) {
  if (
    confirm(
      "Аннулировать запись об оплате на " +
        rub(p.amount / 100) +
        "? Запись останется в журнале. Возврат денег не выполняется.",
    )
  )
    change(
      "/payments/" + p.id + "/void",
      { month: props.month },
      "POST",
      "Запись аннулирована",
    );
}
async function saveBank(data, msg) {
  await change("/bank-account", data, "PUT", msg);
  dialog.value?.scrollTo({ top: 0 });
}
function toggle() {
  const pause = !account.value.suspended;
  if (
    confirm(
      (pause
        ? "Приостановить новые записи для «"
        : "Возобновить приём записей для «") +
        account.value.name +
        "»?",
    )
  )
    change(
      "/connection",
      { suspended: pause },
      "PUT",
      pause ? "Приём записей приостановлен" : "Приём записей возобновлён",
    );
}
</script>
<template>
  <dialog
    ref="dialog"
    class="subscription"
    aria-labelledby="account-title"
    @cancel.prevent="!busy && emit('close')"
  >
    <div class="stack">
      <div class="spread">
        <div class="stack tight">
          <small
            >{{ monthLabel }} ·
            {{
              account.suspended ? "Запись приостановлена" : "Подключено"
            }}</small
          >
          <h2 id="account-title">{{ account.name }}</h2>
        </div>
        <button
          class="icon"
          aria-label="Закрыть"
          :disabled="busy"
          @click="emit('close')"
        >
          <X />
        </button>
      </div>
      <section class="balance">
        <div>
          <small>Начислено</small
          ><strong>{{ rub(account.total / 100) }}</strong>
        </div>
        <div>
          <small>Оплачено</small><strong>{{ rub(account.paid / 100) }}</strong>
        </div>
        <div>
          <small>{{
            account.credit ? "Переплата" : "Остаток"
          }}</small><strong>{{
            rub((account.credit || account.due) / 100)
          }}</strong>
        </div>
      </section>
      <WelcomeGift :bill="account" />
      <div class="tabs">
        <button
          v-for="name in ['Тариф', 'Платежи', 'Реквизиты', 'Подключение']"
          :key="name"
          :class="{ active: panel === name }"
          @click="
            panel = name;
            message = '';
            error = '';
          "
          :disabled="busy"
        >
          {{ name }}
        </button>
      </div>
      <p v-if="error" class="error" role="alert">{{ error }}</p>
      <p v-if="message" class="success" role="status">
        <Check :size="16" />{{ message }}
      </p>
      <template v-if="panel === 'Тариф'">
        <div class="spread wrap">
          <h3>Единицы учёта</h3>
          <small>Месяц аренды · МСК</small>
        </div>
        <div class="metrics">
          <div>
            <strong>{{ account.rooms }}</strong>Залов
          </div>
          <div>
            <strong>{{ account.bookings }}</strong>Броней
          </div>
          <div>
            <strong>{{ account.cancelled }}</strong>Отмен
          </div>
          <div>
            <strong>{{ account.minutes / 60 }}</strong>Часов
          </div>
          <div>
            <strong>{{ account.clients }}</strong>Клиентов
          </div>
        </div>
        <form
          class="stack rate-form"
          @input="message = ''"
          @submit.prevent="saveRates"
        >
          <h3>Стоимость подписки</h3>
          <div
            class="seg full billing-mode"
            role="group"
            aria-label="Период начисления"
          >
            <button
              type="button"
              :disabled="busy"
              :aria-pressed="!daily"
              :class="{ active: !daily }"
              @click="switchMode('monthly')"
            >
              За месяц
            </button>
            <button
              type="button"
              :disabled="busy"
              :aria-pressed="daily"
              :class="{ active: daily }"
              @click="switchMode('daily')"
            >
              За день
            </button>
          </div>
          <div class="rates" :key="mode">
            <label
              >{{ daily ? "База за день, ₽" : "Базовая плата, ₽"
              }}<input
                type="number"
                step="0.01"
                min="0"
                max="1000000"
                required
                :disabled="busy"
                v-model="drafts[mode].base"
            /></label>
            <label
              >{{ daily ? "Зал за день, ₽" : "За зал, ₽"
              }}<input
                type="number"
                step="0.01"
                min="0"
                max="1000000"
                required
                :disabled="busy"
                v-model="drafts[mode].perRoom"
            /></label>
            <label
              >За бронь, ₽<input
                type="number"
                step="0.01"
                min="0"
                max="1000000"
                required
                :disabled="busy"
                v-model="bookingFee"
            /></label>
          </div>
          <div class="stack tight calc">
            <SubscriptionLines :units="account" :rates="rates" preview />
          </div>
          <small
            >{{
              account.effective
                ? "Текущие ставки с " + account.effective + "."
                : "Тариф ещё не задан."
            }}
            Сохранение пересчитает выбранный месяц. Тариф действует до следующей
            смены.
            <template v-if="!daily"
              >Учитываются залы до конца месяца и брони без отмен.</template
            ></small
          >
          <button class="primary" :disabled="busy">Сохранить тариф</button>
        </form>
      </template>
      <template v-else-if="panel === 'Платежи'">
        <form class="stack" @submit.prevent="record">
          <h3>Полученная оплата подписки</h3>
          <div class="payrow">
            <label
              >Сумма, ₽<input
                type="number"
                min="0.01"
                step="0.01"
                required
                max="1000000000"
                v-model="amount"
            /></label>
            <button
              v-if="account.due"
              type="button"
              class="link"
              @click="amount = account.due / 100"
            >
              Весь остаток
            </button>
          </div>
          <label
            >Комментарий<input
              v-model="note"
              maxlength="200"
              placeholder="Например, номер счёта"
          /></label>
          <small
            >Запись о поступлении за {{ monthLabel }} Деньги со счёта студии не
            списываются.</small
          >
          <button class="primary" :disabled="busy || !amount">
            Учесть оплату
          </button>
        </form>
        <h3>Журнал платежей</h3>
        <p v-if="!payments.length">За этот месяц платежей нет.</p>
        <div class="payment spread wrap" v-for="p in payments" :key="p.id">
          <div class="stack tight">
            <strong>{{ rub(p.amount / 100) }}</strong><small
              >{{ date(p.recorded) }} МСК</small
            ><span v-if="p.note">{{ p.note }}</span>
          </div>
          <small v-if="p.voided">Аннулировано {{ date(p.voided) }}</small>
          <button v-else class="link" @click="revoke(p)" :disabled="busy">
            Аннулировать
          </button>
        </div>
      </template>
      <BankAccount
        v-else-if="panel === 'Реквизиты'"
        :studio="studio"
        :busy="busy"
        :month="month"
        @change="saveBank"
      />
      <template v-else>
        <h3>Статус подключения</h3>
        <p>
          Изменение применяется сразу ко всем датам. При паузе расписание
          остаётся доступным, существующие записи можно переносить, оплачивать и
          отменять. При подневном тарифе день приостановки не оплачивается, день
          возобновления учитывается. Месячная плата и разовая ставка за бронь
          сохраняются.
        </p>
        <button
          :disabled="busy"
          :class="account.suspended ? 'primary' : 'danger'"
          @click="toggle"
        >
          <component :is="account.suspended ? Play : Pause" :size="16" />{{
            account.suspended ? "Возобновить запись" : "Приостановить запись"
          }}
        </button>
        <div class="stack tight calc">
          <strong>Данные студии</strong>
          <p v-if="account.address" class="row">
            <MapPin :size="16" />{{ account.address }}
          </p>
          <p v-if="account.contactPhone" class="row">
            <Phone :size="16" />{{ tel(account.contactPhone) }}
          </p>
          <small>Подключена {{ date(account.created) }} МСК</small>
          <a
            :href="'/b/' + account.id"
            class="link"
            target="_blank"
            rel="noopener"
            >Страница записи <ArrowUpRight :size="15"
          /></a>
        </div>
      </template>
    </div>
  </dialog>
</template>
<style scoped>
.subscription {
  border: 0;
  border-radius: 20px;
  max-width: min(94vw, 560px);
  width: 100%;
  padding: 25px;
  max-height: 92dvh;
  color: var(--ink);
  box-shadow: 0 20px 70px #15233b30;
}
.subscription > .stack,
.rate-form {
  gap: 12px;
}
.subscription::backdrop {
  background: #12183360;
}
.balance,
.metrics,
.rates {
  display: grid;
  grid-template-columns: repeat(3, minmax(0, 1fr));
  gap: 10px;
}
.balance,
.calc {
  background: #f6f7fb;
  padding: 15px;
  border-radius: 12px;
}
.balance strong {
  display: block;
  margin-top: 3px;
  font-size: 17px;
  overflow-wrap: anywhere;
}
.balance > div:last-child strong {
  color: #5d45cf;
}
.tabs {
  display: flex;
  gap: 14px;
  border-bottom: 1px solid var(--line);
}
.tabs button {
  background: none;
  box-shadow: none;
  padding: 0 2px;
  border: 0;
  border-radius: 0;
  color: #62687d;
  border-bottom: 2px solid transparent;
}
.tabs button.active {
  border-color: var(--purple);
  color: var(--purple);
}
.metrics {
  grid-template-columns: repeat(5, minmax(0, 1fr));
  font-size: 12px;
  color: #686e82;
}
.metrics strong {
  display: block;
  font-size: 18px;
  color: var(--ink);
  margin-bottom: 3px;
}
.calc {
  font-size: 13px;
  overflow-wrap: anywhere;
}
.calc a {
  align-self: flex-start;
  margin-top: 10px;
}
.payment {
  border-top: 1px solid var(--line);
  padding-top: 12px;
  margin-top: 5px;
}
.billing-mode button.active {
  color: var(--purple);
}
.payrow {
  display: flex;
  align-items: flex-end;
  gap: 15px;
}
.payrow label {
  min-width: 0;
  flex: 1;
}
.payrow button {
  min-height: 40px;
}
.payment span {
  overflow-wrap: anywhere;
}
.success {
  color: #137259;
  display: flex;
  align-items: center;
  gap: 6px;
}
@media (max-width: 540px) {
  .subscription {
    padding: 17px;
  }
  .balance {
    padding: 10px;
    gap: 5px;
  }
  .balance strong {
    font-size: 13px;
  }
  .balance small,
  .metrics {
    font-size: 11px;
  }
  .rates {
    grid-template-columns: 1fr;
  }
  .rates label {
    display: grid;
    align-items: center;
    grid-template-columns: 1.3fr 1fr;
  }
  .tabs {
    display: grid;
    grid-template-columns: 1fr 1fr;
    gap: 4px;
  }
  .tabs button {
    font-size: 12px;
  }
  .metrics {
    gap: 5px;
    grid-template-columns: repeat(auto-fit, minmax(53px, 1fr));
  }
}
</style>
