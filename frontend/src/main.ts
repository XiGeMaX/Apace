import { createApp } from "vue";
import { createPinia } from "pinia";
import App from "./App.vue";
import { currentLocale, i18n, t } from "./i18n";
import "./styles.css";

document.documentElement.lang = currentLocale();
document.title = t("app.title");

createApp(App).use(createPinia()).use(i18n).mount("#app");
