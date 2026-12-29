<script setup>
import { computed, onMounted, ref } from "vue";
import { Gift, X } from "lucide-vue-next";
import { api, rub } from "./ui";

const props = defineProps({ value: Object });
const emit = defineEmits(["close", "saved", "expired"]);
const dialog = ref(),
  draft = ref({}),
  busy = ref(false),
  error = ref(""),
  stale = ref(false);
const amounts = [
  "monthlyBase",
  "monthlyPerRoom",
  "dailyBase",
  "dailyPerRoom",
  "perBooking",
  "gift",
];
const daily = computed(() => draft.value.mode === "daily");
function reset(data) {
  draft.value = { ...data };
  for (const field of amounts) draft.value[field] = data[field] / 100;
  error.value = "";
  stale.value = false;
}
reset(props.value);
onMounted(() => dialog.value.showModal());
const payload = computed(() => {
  const next = { ...draft.value };
  for (const field of amounts) {
    const value = next[field];
    const cents = Math.round(value * 100);
    if (
      typeof value !== "number" ||
      !Number.isFinite(value) ||
      value < 0 ||
      value > 1000000 ||
      Math.abs(value * 100 - cents) > 0.000001
    )
      return null;
    next[field] = cents;
  }
  return next;
});
const changed = computed(
  () =>
    payload.value &&
    Object.keys(payload.value).some((k) => payload.value[k] !== props.value[k]),
);
const giftInfo = computed(() => {
  const d = payload.value;
  if (!d) return "";
  if (!d.gift) return "Новые студии не получат подарок.";
  if (!d.perBooking)
    return "При нулевой ставке за бронь подарок останется на балансе.";
  const n = Math.floor(d.gift / d.perBooking),
    left = d.gift % d.perBooking;
  if (!n)
    return (
      "За первую бронь останется доплатить " +
      rub((d.perBooking - d.gift) / 100) +
      "."
    );
  const noun = { one: "бронь", few: "брони", many: "броней" }[
    new Intl.PluralRules("ru").select(n)
  ];
  return (
    "Подарок полностью покроет " +
    n.toLocaleString("ru-RU") +
    " " +
    noun +
    "." +
    (left ? " На следующую останется " + rub(left / 100) + "." : "")
  );
});
async function submit(reload = false) {
  if (busy.value || (!reload && (!changed.value || stale.value))) return;
  busy.value = true;
  error.value = "";
  try {
    if (reload) {
      const current = await api("platform/defaults");
      reset(current);
      emit("saved", current, false);
    } else {
      const saved = await api("platform/defaults", payload.value, "PUT");
      emit("saved", saved, true);
    }
  } catch (e) {
    if (e.status === 401) return emit("expired");
    if (e.status === 409) stale.value = true;
    error.value = stale.value
      ? "Другой администратор изменил условия. Загрузите новую версию и проверьте суммы."
      : e.message;
  } finally {
    busy.value = false;
  }
}
</script>
<template>
  <dialog
    ref="dialog"
    aria-labelledby="defaults-title"
    @cancel.prevent="!busy && emit('close')"
  >
    <form class="stack" @submit.prevent="submit()">
      <div class="spread">
        <h2 id="defaults-title">Тариф по умолчанию</h2>
        <button
          type="button"
          class="icon"
          aria-label="Закрыть"
          :disabled="busy"
          @click="emit('close')"
        >
          <X />
        </button>
      </div>
      <p>
        Новые условия получат только студии, которые подключатся после
        сохранения.
      </p>
      <fieldset class="stack" :disabled="busy">
        <div class="seg full" role="group" aria-label="Период начисления">
          <button
            type="button"
            :class="{ active: !daily }"
            :aria-pressed="!daily"
            @click="draft.mode = 'monthly'"
          >
            За месяц
          </button>
          <button
            type="button"
            :class="{ active: daily }"
            :aria-pressed="daily"
            @click="draft.mode = 'daily'"
          >
            За день
          </button>
        </div>
        <div class="rates" :key="draft.mode">
          <label
            >{{ daily ? "База за день, ₽" : "База за месяц, ₽"
            }}<input
              type="number"
              min="0"
              max="1000000"
              step="0.01"
              required
              v-model="draft[daily ? 'dailyBase' : 'monthlyBase']"
          /></label>
          <label
            >{{ daily ? "Зал за день, ₽" : "Зал за месяц, ₽"
            }}<input
              type="number"
              min="0"
              max="1000000"
              step="0.01"
              required
              v-model="draft[daily ? 'dailyPerRoom' : 'monthlyPerRoom']"
          /></label>
          <label
            >За бронь, ₽<input
              type="number"
              min="0"
              max="1000000"
              step="0.01"
              required
              v-model="draft.perBooking"
          /></label>
        </div>
        <small
          >Плата за бронь одинакова для двух режимов. Отменённые брони не
          учитываются.</small
        >
        <div class="present stack">
          <label
            ><span class="row"
              ><Gift :size="17" />Приветственный подарок, ₽</span
            ><input
              type="number"
              min="0"
              max="1000000"
              step="0.01"
              required
              v-model="draft.gift"
          /></label>
          <strong v-if="giftInfo">{{ giftInfo }}</strong>
          <small
            >Подарок выдаётся один раз. Остаток переходит на следующий месяц.
            Укажите 0, чтобы отключить подарок.</small
          >
        </div>
      </fieldset>
      <p class="error" role="alert" v-if="error">{{ error }}</p>
      <p class="error" role="alert" v-else-if="!payload">
        Проверьте суммы в обоих режимах. Укажите от 0 до 1 000 000 ₽ с точностью
        до копейки.
      </p>
      <div class="buttons row">
        <button type="button" @click="emit('close')" :disabled="busy">
          Отмена
        </button>
        <button
          v-if="stale"
          type="button"
          class="primary"
          :disabled="busy"
          @click="submit(true)"
        >
          Загрузить настройки
        </button>
        <button v-else class="primary" :disabled="busy || !changed">
          {{ busy ? "Сохранение…" : "Сохранить изменения" }}
        </button>
      </div>
    </form>
  </dialog>
</template>
<style scoped>
dialog[aria-labelledby="defaults-title"] {
  border: 0;
  border-radius: 20px;
  color: var(--ink);
  width: min(94vw, 560px);
  max-width: 94vw;
  max-height: 94dvh;
  padding: 25px;
}
dialog::backdrop {
  background: #12183360;
}
fieldset {
  border: 0;
  margin: 0;
  padding: 0;
  gap: 12px;
}
.rates {
  display: grid;
  grid-template-columns: repeat(3, minmax(0, 1fr));
  gap: 10px;
}
.rates label,
input {
  min-width: 0;
  width: 100%;
}
.present {
  background: #eaf8f1;
  color: #17654d;
  border-radius: 14px;
  padding: 16px;
  gap: 9px;
  font-size: 13px;
}
.present small {
  color: #346751;
}
.buttons {
  justify-content: flex-end;
  flex-wrap: wrap;
}
@media (max-width: 540px) {
  dialog[aria-labelledby="defaults-title"] {
    padding: 18px;
  }
  h2 {
    font-size: 19px;
    padding-right: 0;
  }
  .rates {
    grid-template-columns: repeat(2, minmax(0, 1fr));
  }
  .rates label:last-child {
    grid-column: span 2;
  }
  .buttons button {
    padding-inline: 10px;
  }
}
</style>
