import { createApp } from "vue";
import "@fontsource-variable/inter";
import App from "./App.vue";
import Platform from "./Platform.vue";
import "./style.css";
const platform = /^\/platform\/?$/.test(location.pathname);
if (platform) document.title = "Такт · Администратор платформы";
createApp(platform ? Platform : App).mount("#app");
