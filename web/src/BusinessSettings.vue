<script setup>
import { computed, ref, watch } from "vue";
import { ArrowUpRight, Building2, Eye } from "lucide-vue-next";
import { api, base, tel } from "./ui";
import StudioContacts from "./StudioContacts.vue";

const props = defineProps({ data: Object, link: String });
const emit = defineEmits(["saved", "refresh"]);
const form = ref({}),
  initial = ref({}),
  saving = ref(false),
  error = ref("");
const changed = computed(() =>
  ["name", "address", "contactPhone"].some(
    (k) => form.value[k] !== initial.value[k],
  ),
);
const outdated = computed(
  () => initial.value.profileVersion !== props.data.profileVersion,
);
const phone = computed(() => {
  const digits = form.value.contactPhone.replace(/[ ()-]/g, "");
  return /^(?:\+7|7|8)?\d{10}$/.test(digits) ? "+7" + digits.slice(-10) : "";
});
const invalidPhone = computed(
  () => form.value.contactPhone.trim() && !phone.value,
);
function reset() {
  const { name, address, contactPhone, profileVersion } = props.data;
  initial.value = {
    name,
    address,
    contactPhone: tel(contactPhone),
    profileVersion,
  };
  form.value = { ...initial.value };
  error.value = "";
}
watch(
  [() => props.data.profileVersion, saving],
  () => {
    if (outdated.value && !changed.value && !saving.value) reset();
  },
  { immediate: true },
);
async function save() {
  if (
    saving.value ||
    !changed.value ||
    outdated.value ||
    invalidPhone.value ||
    !form.value.name.trim()
  )
    return;
  saving.value = true;
  error.value = "";
  try {
    await api(
      base(props.data.id),
      { ...form.value, contactPhone: phone.value },
      "PUT",
    );
    initial.value = { ...form.value };
    emit("saved");
  } catch (e) {
    error.value = e.message;
    emit("refresh");
  } finally {
    saving.value = false;
  }
}
</script>
<template>
  <section class="scroll profile-layout">
    <form class="panel stack" @submit.prevent="save">
      <div class="row">
        <span class="building"><Building2 /></span>
        <h2>Данные студии</h2>
      </div>
      <p>Эти данные видны всем, у кого есть ссылка на запись.</p>
      <label
        >Название студии<input
          required
          v-model="form.name"
          maxlength="80"
          autocomplete="organization"
          :disabled="saving"
      /></label>
      <label
        >Адрес<input
          v-model="form.address"
          maxlength="300"
          autocomplete="street-address"
          placeholder="Город, улица, дом, этаж"
          :disabled="saving"
      /></label>
      <label
        >Контактный телефон<input
          v-model="form.contactPhone"
          type="tel"
          autocomplete="tel"
          maxlength="32"
          placeholder="+7 999 123-45-67"
          :disabled="saving"
          :aria-invalid="!!invalidPhone"
      /></label>
      <small v-if="invalidPhone" class="error"
        >Укажите номер в формате +7 999 123-45-67.</small
      >
      <small v-else
        >Пустые поля не видны клиентам. Номер для входа останется
        прежним.</small
      >
      <div v-if="outdated" role="alert" class="stack tight">
        <p class="error">
          Настройки изменились в другой вкладке. Ваши правки пока не сохранены.
        </p>
        <button type="button" @click="reset">
          Загрузить актуальные данные
        </button>
      </div>
      <p v-else-if="error" class="error" role="alert">{{ error }}</p>
      <div class="row wrap controls">
        <button
          class="primary"
          :disabled="
            !changed ||
            saving ||
            outdated ||
            !!invalidPhone ||
            !form.name.trim()
          "
        >
          {{ saving ? "Сохранение…" : "Сохранить изменения" }}
        </button>
        <button
          type="button"
          v-if="changed && !outdated"
          class="link"
          @click="reset"
          :disabled="saving"
        >
          Отменить
        </button>
      </div>
    </form>
    <section class="panel stack preview">
      <div class="row"><Eye :size="18" />Предпросмотр</div>
      <div class="stack tight sample">
        <h2>{{ form.name.trim() || "Название студии" }}</h2>
        <StudioContacts :address="form.address.trim()" :phone="phone" />
        <p>Выберите зал и время начала аренды. Время московское.</p>
      </div>
      <a class="link" :href="link" target="_blank" rel="noopener"
        >Открыть страницу записи <ArrowUpRight :size="16"
      /></a>
    </section>
  </section>
</template>
<style scoped>
.profile-layout {
  display: grid;
  grid-template-columns: minmax(0, 1.3fr) minmax(310px, 1fr);
  gap: 20px;
  align-items: start;
  max-width: 1100px;
  padding-bottom: 16px;
}
form {
  gap: 20px;
}
form h2 {
  font-size: 19px;
}
form p {
  margin-top: -6px;
}
form small {
  margin-top: -12px;
}
.controls {
  border-top: 1px solid var(--line);
  padding-top: 20px;
  gap: 18px;
}
.preview > .row {
  font-weight: 550;
  color: #646b81;
}
.preview > a {
  align-self: flex-start;
}
.sample {
  background: #f8f9fc;
  padding: 20px;
  border-radius: 12px;
}
.sample h2 {
  padding: 0;
}
@media (max-width: 1000px) {
  .profile-layout {
    grid-template-columns: minmax(0, 1fr);
  }
}
</style>
