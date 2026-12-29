<script setup>
import { ref, computed, watch } from "vue";
import { Landmark } from "lucide-vue-next";
import PaymentQR from "./PaymentQR.vue";
const props = defineProps({ studio: Object, busy: Boolean, month: String });
const emit = defineEmits(["change"]);
const fields = [
  ["recipient", "Получатель", "Название организации или ИП", 160],
  ["inn", "ИНН", "10 или 12 цифр", 12],
  ["kpp", "КПП", "Если есть", 9],
  ["account", "Расчётный счёт", "20 цифр", 20],
  ["bank", "Банк получателя", "Название банка", 45],
  ["bic", "БИК", "9 цифр", 9],
  ["correspondent", "Корреспондентский счёт", "20 цифр", 20],
];
const form = ref({});
const saved = computed(() => props.studio.bankAccount);
function init() {
  form.value = Object.fromEntries(
    fields.map(([key]) => [key, saved.value?.[key] || ""]),
  );
}
watch(() => JSON.stringify(saved.value), init, { immediate: true });
const changed = computed(() =>
  fields.some(([k]) => form.value[k] !== (saved.value?.[k] || "")),
);
function submit() {
  if (!changed.value || props.busy) return;
  const a = form.value;
  if (
    !confirm(
      "Сохранить реквизиты для «" +
        props.studio.name +
        "»?\n" +
        a.recipient +
        "\nСчёт " +
        a.account +
        "\nБанк " +
        a.bank +
        ", БИК " +
        a.bic +
        "\nОни будут использоваться для всех неоплаченных периодов этой студии.",
    )
  )
    return;
  emit("change", { bankAccount: a }, "Реквизиты сохранены");
}
function remove() {
  if (
    confirm(
      "Удалить реквизиты и отключить оплату по QR для «" +
        props.studio.name +
        "»?",
    )
  )
    emit("change", { remove: true }, "Реквизиты удалены");
}
</script>
<template>
  <form class="stack" @submit.prevent="submit">
    <div class="stack tight">
      <h3 class="row"><Landmark :size="18" />Банковский перевод</h3>
      <small
        >Платежи за подписку студии «{{ studio.name }}» за любой месяц будут
        направлены на этот счёт. Проверьте данные получателя по банковским
        реквизитам.</small
      >
    </div>
    <div class="fields">
      <label
        v-for="[key, label, hint, limit] in fields"
        :key="key"
        :class="{ wide: !['inn', 'kpp'].includes(key) }"
      >
        {{ label }}
        <input
          v-model.trim="form[key]"
          :required="key !== 'kpp'"
          :maxlength="limit"
          :inputmode="
            ['account', 'inn', 'bic', 'correspondent'].includes(key)
              ? 'numeric'
              : 'text'
          "
          :placeholder="hint"
          autocomplete="off"
          :disabled="busy"
        />
      </label>
    </div>
    <button class="primary" :disabled="busy || !changed">
      Сохранить реквизиты
    </button>
    <template v-if="saved && !changed">
      <details v-if="studio.qr">
        <summary>Показать QR-код для проверки</summary>
        <PaymentQR :payload="studio.qr" :due="studio.due" :month="month" />
      </details>
      <small v-else
        >QR-код появится, когда у студии будет остаток к оплате.</small
      >
    </template>
    <button
      v-if="saved"
      type="button"
      class="danger"
      @click="remove"
      :disabled="busy"
    >
      Удалить реквизиты
    </button>
  </form>
</template>
<style scoped>
.fields {
  display: grid;
  grid-template-columns: repeat(2, minmax(0, 1fr));
  gap: 12px;
}
.fields input {
  min-width: 0;
  width: 100%;
  font-variant-numeric: tabular-nums;
}
.wide {
  grid-column: span 2;
}
summary {
  cursor: pointer;
  color: var(--purple);
  font-weight: 600;
  font-size: 14px;
  padding: 4px 0 12px;
}
@media (max-width: 450px) {
  .fields input {
    padding: 9px;
    font-size: 14px;
  }
}
</style>
