import { createApp } from "vue";
import "@fontsource-variable/inter";
import "./style.css";
import "./workspace.css";
import App from "./App.vue";
import { dismiss } from "./dismiss";
import { installConnectionInterceptor } from "./lib/connection";
import { installExternalLinkInterceptor } from "./lib/externalLinks";
import { registerPwaServiceWorker, syncThemeColorMeta } from "./lib/pwa";

installConnectionInterceptor();
installExternalLinkInterceptor();
syncThemeColorMeta(localStorage.theme || "auto");
void registerPwaServiceWorker();

const app = createApp(App);
app.config.errorHandler = (err, _instance, info) => {
  console.error("[ALECE] Erro inesperado na interface:", info, err);
};
app.directive("dismiss", dismiss).mount("#app");
