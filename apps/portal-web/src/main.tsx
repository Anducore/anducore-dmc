import { StrictMode } from "react";
import { createRoot } from "react-dom/client";
import App from "./App";
import { PortalLangProvider } from "./lib/i18n";
import "./styles.css";

createRoot(document.getElementById("root")!).render(
  <StrictMode>
    <PortalLangProvider>
      <App />
    </PortalLangProvider>
  </StrictMode>,
);
