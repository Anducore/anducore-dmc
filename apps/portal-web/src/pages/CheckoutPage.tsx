import { useEffect, useState } from "react";
import { CheckoutEventNames, initializePaddle, type Paddle } from "@paddle/paddle-js";
import { api, errorMessage } from "../lib/api";
import { usePortalLang } from "../lib/i18n";
import { Button } from "../components/ui";
import type { BillingCheckoutConfigResponse } from "../types";

type CheckoutStatus = "loading" | "ready" | "completed" | "error";

let paddlePromise: Promise<Paddle | undefined> | null = null;
let paddleToken = "";
let paddleLocale = "";
let paddleEventHandler: ((completed: boolean) => void) | null = null;
const openedTransactions = new Set<string>();

function paddleInstance(config: BillingCheckoutConfigResponse, locale: string, onEvent: (completed: boolean) => void) {
  paddleEventHandler = onEvent;
  // O Paddle.js é cacheado por token+locale: uma mudança de idioma entre
  // checkouts precisa reinicializar a instância.
  if (!paddlePromise || paddleToken !== config.paddle_client_token || paddleLocale !== locale) {
    paddleToken = config.paddle_client_token;
    paddleLocale = locale;
    paddlePromise = initializePaddle({
      token: config.paddle_client_token,
      environment: config.provider_environment === "sandbox" ? "sandbox" : "production",
      checkout: {
        settings: {
          displayMode: "overlay",
          theme: "light",
          locale,
          allowLogout: false,
        },
      },
      eventCallback(event) {
        if (event.name === CheckoutEventNames.CHECKOUT_COMPLETED) {
          paddleEventHandler?.(true);
        }
      },
    });
  }
  return paddlePromise;
}


function CheckoutNotice({ status, children }: { status: CheckoutStatus; children: string }) {
  const classes = {
    loading: "border-cyan-200 bg-cyan-50 text-cyan-950",
    ready: "border-cyan-200 bg-cyan-50 text-cyan-950",
    completed: "border-emerald-200 bg-emerald-50 text-emerald-950",
    error: "border-red-200 bg-red-50 text-red-950",
  }[status];
  return <div className={`rounded-lg border px-4 py-3 text-sm leading-6 ${classes}`}>{children}</div>;
}

const LOADING_MESSAGE = "Preparando o pagamento seguro no Paddle...";

export default function CheckoutPage() {
  const { t, lang } = usePortalLang();
  const [status, setStatus] = useState<CheckoutStatus>("loading");
  const [message, setMessage] = useState(t(LOADING_MESSAGE));
  const [paddle, setPaddle] = useState<Paddle | null>(null);
  const transactionID = new URLSearchParams(window.location.search).get("_ptxn") ?? "";

  useEffect(() => {
    let cancelled = false;
    async function openCheckout() {
      if (!transactionID) {
        setStatus("error");
        setMessage(t("Este link de pagamento está incompleto ou expirou. Crie um novo checkout na área de assinaturas."));
        return;
      }
      try {
        const config = await api<BillingCheckoutConfigResponse>("/billing/checkout-config");
        if (!config.checkout_available || !config.paddle_client_token) {
          throw new Error(config.checkout_unavailable_reason || t("A integração de pagamento não está disponível neste ambiente."));
        }
        const instance = await paddleInstance(config, lang === "en" ? "en-US" : "pt-BR", () => {
          setStatus("completed");
          setMessage(t("Pagamento concluído. O portal confirmará a assinatura pelo webhook do Paddle e aplicará a capacidade na próxima renovação de licença."));
        });
        if (!instance) {
          throw new Error(t("Não foi possível carregar o Paddle.js."));
        }
        if (cancelled) {
          return;
        }
        setPaddle(instance);
        if (!openedTransactions.has(transactionID)) {
          openedTransactions.add(transactionID);
          instance.Checkout.open({ transactionId: transactionID });
        }
        setStatus((current) => current === "completed" ? current : "ready");
        setMessage((current) => current === t(LOADING_MESSAGE) ? t("O checkout seguro do Paddle foi aberto. Se a janela não estiver visível, use o botão abaixo para reabri-la.") : current);
      } catch (cause) {
        if (!cancelled) {
          setStatus("error");
          setMessage(errorMessage(cause, t("Não foi possível abrir o checkout do Paddle.")));
        }
      }
    }
    void openCheckout();
    return () => {
      cancelled = true;
    };
    // O checkout abre uma vez por transação; troca de idioma exige novo link.
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [transactionID]);

  function reopenCheckout() {
    if (!paddle || !transactionID) {
      return;
    }
    openedTransactions.delete(transactionID);
    paddle.Checkout.open({ transactionId: transactionID });
  }

  return (
    <main className="mx-auto flex min-h-[62vh] w-full max-w-3xl items-center px-4 py-16">
      <section className="w-full rounded-2xl border border-cyan-100 bg-white/92 p-8 text-center shadow-xl shadow-cyan-950/8 backdrop-blur">
        <div className="mx-auto flex h-14 w-14 items-center justify-center rounded-2xl bg-cyan-600 text-white">
          <svg className="h-7 w-7" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="1.8" strokeLinecap="round" strokeLinejoin="round" aria-hidden="true">
            <rect x="4" y="6" width="16" height="13" rx="2" />
            <path d="M4 10h16M8 15h3" />
          </svg>
        </div>
        <h1 className="mt-5 text-2xl font-semibold tracking-tight text-slate-950">{t("Pagamento seguro")}</h1>
        <p className="mx-auto mt-3 max-w-xl text-sm leading-6 text-slate-600">
          {t("O pagamento é processado pelo Paddle, provedor responsável pela cobrança, impostos e renovação recorrente. O portal Anducore não recebe nem armazena dados do cartão.")}
        </p>
        <div className="mt-6">
          <CheckoutNotice status={status}>{message}</CheckoutNotice>
        </div>
        <div className="mt-6 flex flex-col justify-center gap-3 sm:flex-row">
          {status === "ready" ? <Button type="button" onClick={reopenCheckout}>{t("Reabrir pagamento")}</Button> : null}
          {status === "completed" ? <Button type="button" onClick={() => window.location.assign("/#/conta/assinaturas")}>{t("Ver assinaturas")}</Button> : null}
          {status === "error" ? <Button type="button" variant="secondary" onClick={() => window.location.assign("/#/conta/assinaturas")}>{t("Voltar às assinaturas")}</Button> : null}
          {status !== "error" && status !== "completed" ? <Button type="button" variant="secondary" onClick={() => window.location.assign("/#/conta/assinaturas")}>{t("Voltar depois")}</Button> : null}
        </div>
      </section>
    </main>
  );
}
