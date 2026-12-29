<script setup>
import { ref } from "vue";
import { api, demoPhone, tel } from "./ui";
defineProps({ demo: Boolean, studio: Boolean });
const emit = defineEmits(["done"]);
const phone = ref(""),
  code = ref(""),
  step = ref(1),
  busy = ref(false),
  error = ref("");
async function login(isDemo = false) {
  if (busy.value) return;
  error.value = "";
  if (!isDemo && step.value === 1) {
    const n = phone.value.replace(/[^0-9]/g, "");
    if (!/^([78])?\d{10}$/.test(n)) {
      error.value = "Проверьте номер телефона";
      return;
    }
    phone.value = "+7" + n.slice(-10);
    step.value = 2;
    return;
  }
  busy.value = true;
  try {
    await api(
      "login",
      isDemo
        ? { phone: demoPhone, code: "0000" }
        : { phone: phone.value, code: code.value },
    );
    emit("done");
  } catch (e) {
    error.value = e.message;
  } finally {
    busy.value = false;
  }
}
</script>
<template>
  <form class="stack" @submit.prevent="login()">
    <h1 v-if="studio">
      {{ step === 1 ? "Панель студии" : "Подтвердите номер" }}
    </h1>
    <h2 v-else>
      {{ step === 1 ? "Вход и регистрация" : "Подтвердите номер" }}
    </h2>
    <template v-if="step === 1">
      <p v-if="studio" class="intro-text">
        Войдите по номеру администратора студии, чтобы управлять залами,
        тарифами и бронированиями.
      </p>
      <p v-else>Один номер для управления студией и личных бронирований.</p>
      <label
        >Телефон<input
          type="tel"
          v-model="phone"
          placeholder="+7 999 123-45-67"
          required
          autocomplete="tel"
      /></label>
    </template>
    <template v-else
      ><div class="spread">
        {{ tel(phone)
        }}<button
          type="button"
          class="link"
          @click="
            step = 1;
            error = '';
          "
        >
          Изменить
        </button>
      </div>
      <label
        >Тестовый код — 0000<input
          v-model="code"
          maxlength="4"
          placeholder="0000"
          inputmode="numeric"
          required
          autofocus /></label
    ></template>
    <p class="error" v-if="error">{{ error }}</p>
    <button class="primary" :disabled="busy">
      {{ step === 1 ? "Продолжить" : "Войти" }}
    </button>
    <button v-if="demo" type="button" @click="login(true)" :disabled="busy">
      Открыть демостудию
    </button>
  </form>
</template>
