import { createApp } from "vue";
import { createPinia } from "pinia";
import App from "./App.vue";
import { i18n, syncLocaleEnvironment } from "./i18n";
import { initTheme } from "./lib/theme";
import "./styles.css";

initTheme();
syncLocaleEnvironment();

createApp(App).use(createPinia()).use(i18n).mount("#app");
