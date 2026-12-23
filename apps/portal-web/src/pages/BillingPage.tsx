import { FormEvent, useCallback, useEffect, useMemo, useState } from "react";
import { api, errorMessage } from "../lib/api";
import { billingCycleLabel, billingOrderStatusLabel, billingSubscriptionStatusLabel, formatUnixMillis, formatUsdCents } from "../lib/format";
import { usePortalLang } from "../lib/i18n";
import type { BillingCatalogResponse, BillingCheckoutResponse, BillingOverviewResponse, BillingPayment, BillingPaymentsResponse, BillingProduct, BillingSubscription, BillingSubscriptionChangeResponse, PromoGrantsResponse, PromoRedeemResponse } from "../types";
import { Alert, Badge, Button, LoadingBlock, Panel, SelectField, TextField } from "../components/ui";

function subscriptionTone(subscription: BillingSubscription) {
  if (subscription.status === "active" || subscription.status === "trialing") {
    return subscription.cancel_at_period_end ? "warning" as const : "success" as const;
  }
  if (subscription.status === "past_due") {
    return "warning" as const;
  }
  if (subscription.status === "canceled") {
    return "danger" as const;
  }
  return "neutral" as const;
}

function orderTone(status: string) {
  if (status === "completed" || status === "paid") {
    return "success" as const;
  }
  if (status === "payment_failed" || status === "checkout_failed" || status === "canceled") {
    return "danger" as const;
  }
  return "warning" as const;
}

function priceFor(product: BillingProduct | undefined, cycle: string, quantity: number) {
  if (!product || quantity < 1) {
    return 0;
  }
  return (cycle === "annual" ? product.annual_amount_cents : product.monthly_amount_cents) * quantity;
}

function CancelSubscriptionForm({ subscription, onCancel, onCompleted }: { subscription: BillingSubscription; onCancel: () => void; onCompleted: () => Promise<void> }) {
  const { t } = usePortalLang();
  const [totpCode, setTotpCode] = useState("");
  const [loading, setLoading] = useState(false);
  const [error, setError] = useState("");

  async function handleSubmit(event: FormEvent) {
    event.preventDefault();
    setError("");
    setLoading(true);
    try {
      await api(`/billing/subscriptions/${subscription.id}/cancel`, {
        method: "POST",
        body: { totp_code: totpCode.trim() },
      });
      onCancel();
      await onCompleted();
    } catch (cause) {
      setError(errorMessage(cause, t("Não foi possível cancelar a assinatura.")));
    } finally {
      setLoading(false);
    }
  }

  return (
    <form className="mt-4 space-y-3 rounded-xl border border-amber-500/30 bg-amber-500/8 p-4" onSubmit={handleSubmit}>
      <div className="text-sm font-semibold text-amber-100">{t("Cancelar renovação")}</div>
      <p className="text-sm leading-6 text-amber-100/85">
        {t("A assinatura não será renovada no próximo ciclo. A capacidade permanece disponível até o fim do período já pago; não há reembolso automático proporcional.")}
      </p>
      {error ? <Alert variant="error">{error}</Alert> : null}
      <div className="max-w-xs">
        <TextField label={t("Código MFA")} inputMode="numeric" autoComplete="one-time-code" required value={totpCode} onChange={(event) => setTotpCode(event.target.value)} />
      </div>
      <div className="flex flex-wrap gap-2">
        <Button size="sm" variant="danger" loading={loading} type="submit">{t("Confirmar cancelamento")}</Button>
        <Button size="sm" variant="secondary" type="button" onClick={onCancel}>{t("Voltar")}</Button>
      </div>
    </form>
  );
}

// Mudança de assinatura: upgrades/aumentos de quantidade são cobrados na hora
// com proration pelo Paddle; downgrades/reduções vigoram ao fim do período já
// pago (o Paddle não agenda mudanças de itens — o portal aplica perto do fim).
function ChangeSubscriptionForm({ subscription, products, onCancel, onCompleted }: { subscription: BillingSubscription; products: BillingProduct[]; onCancel: () => void; onCompleted: () => Promise<void> }) {
  const { t } = usePortalLang();
  const [productCode, setProductCode] = useState(subscription.product_code);
  const [billingCycle, setBillingCycle] = useState(subscription.billing_cycle);
  const [quantity, setQuantity] = useState(subscription.quantity);
  const [totpCode, setTotpCode] = useState("");
  const [loading, setLoading] = useState(false);
  const [error, setError] = useState("");
  const [result, setResult] = useState<"immediately" | "scheduled" | "">("");

  const currentProduct = products.find((product) => product.code === subscription.product_code);
  const nextProduct = products.find((product) => product.code === productCode);
  const currentAmount = priceFor(currentProduct, subscription.billing_cycle, subscription.quantity);
  const nextAmount = priceFor(nextProduct, billingCycle, quantity);
  const identical = productCode === subscription.product_code && billingCycle === subscription.billing_cycle && quantity === subscription.quantity;
  const immediate = nextAmount > currentAmount;

  async function handleSubmit(event: FormEvent) {
    event.preventDefault();
    setError("");
    setLoading(true);
    try {
      const response = await api<BillingSubscriptionChangeResponse>(`/billing/subscriptions/${subscription.id}/change`, {
        method: "POST",
        body: { product_code: productCode, billing_cycle: billingCycle, quantity, totp_code: totpCode.trim() },
      });
      setResult(response.applied);
      await onCompleted();
    } catch (cause) {
      setError(errorMessage(cause, t("Não foi possível alterar a assinatura.")));
    } finally {
      setLoading(false);
    }
  }

  if (result) {
    return (
      <div className="mt-4 space-y-3 rounded-xl border border-emerald-500/30 bg-emerald-500/8 p-4">
        <Alert variant="success">
          {result === "immediately"
            ? t("Alteração aplicada e cobrada imediatamente com valor proporcional. O e-mail de confirmação já foi enviado.")
            : t("Alteração agendada para o fim do período já pago. O e-mail de confirmação já foi enviado.")}
        </Alert>
        <Button size="sm" variant="secondary" type="button" onClick={onCancel}>{t("Fechar")}</Button>
      </div>
    );
  }

  return (
    <form className="mt-4 space-y-3 rounded-xl border border-cyan-500/25 bg-cyan-500/6 p-4" onSubmit={handleSubmit}>
      <div className="text-sm font-semibold text-cyan-100">{t("Alterar assinatura")}</div>
      {error ? <Alert variant="error">{error}</Alert> : null}
      <div className="grid gap-4 sm:grid-cols-3">
        <SelectField label={t("Produto")} value={productCode} onChange={(event) => setProductCode(event.target.value)}>
          {products.map((product) => <option key={product.code} value={product.code}>{product.unlimited ? product.name : `${product.name} (+${product.unit_capacity})`}</option>)}
        </SelectField>
        <SelectField label={t("Cobrança")} value={billingCycle} onChange={(event) => setBillingCycle(event.target.value)}>
          <option value="monthly">{t("Mensal")}</option>
          <option value="annual">{t("Anual")}</option>
        </SelectField>
        <TextField label={t("Quantidade")} type="number" min={1} max={nextProduct?.max_quantity ?? 1} required disabled={nextProduct?.unlimited} value={nextProduct?.unlimited ? 1 : quantity} onChange={(event) => setQuantity(Number(event.target.value))} hint={nextProduct && !nextProduct.unlimited ? t("Máximo {max}", { max: nextProduct.max_quantity }) : undefined} />
      </div>
      {!identical ? (
        <div className="rounded-lg border border-slate-800 bg-slate-950/50 px-3 py-2.5 text-sm leading-6 text-slate-300">
          <span className="text-slate-400">{t("Novo valor recorrente:")}</span> <span className="font-semibold text-cyan-200">{formatUsdCents(nextAmount)}</span>
          {" · "}
          {immediate
            ? t("upgrade — cobrado agora com valor proporcional ao restante do período")
            : t("redução — vigora ao fim do período já pago, sem cobrança agora")}
        </div>
      ) : null}
      <div className="max-w-xs">
        <TextField label={t("Código MFA")} inputMode="numeric" autoComplete="one-time-code" required value={totpCode} onChange={(event) => setTotpCode(event.target.value)} />
      </div>
      <div className="flex flex-wrap gap-2">
        <Button size="sm" loading={loading} disabled={identical} type="submit">{t("Confirmar alteração")}</Button>
        <Button size="sm" variant="secondary" type="button" onClick={onCancel}>{t("Voltar")}</Button>
      </div>
    </form>
  );
}

function CancelScheduledChangeForm({ subscription, onCancel, onCompleted }: { subscription: BillingSubscription; onCancel: () => void; onCompleted: () => Promise<void> }) {
  const { t } = usePortalLang();
  const [totpCode, setTotpCode] = useState("");
  const [loading, setLoading] = useState(false);
  const [error, setError] = useState("");

  async function handleSubmit(event: FormEvent) {
    event.preventDefault();
    setError("");
    setLoading(true);
    try {
      await api(`/billing/subscriptions/${subscription.id}/change/cancel`, {
        method: "POST",
        body: { totp_code: totpCode.trim() },
      });
      onCancel();
      await onCompleted();
    } catch (cause) {
      setError(errorMessage(cause, t("Não foi possível cancelar a mudança agendada.")));
    } finally {
      setLoading(false);
    }
  }

  return (
    <form className="mt-3 space-y-3 rounded-xl border border-amber-500/30 bg-amber-500/8 p-4" onSubmit={handleSubmit}>
      <div className="text-sm font-semibold text-amber-100">{t("Cancelar mudança agendada")}</div>
      <p className="text-sm leading-6 text-amber-100/85">{t("A assinatura continuará na configuração atual na próxima renovação.")}</p>
      {error ? <Alert variant="error">{error}</Alert> : null}
      <div className="max-w-xs">
        <TextField label={t("Código MFA")} inputMode="numeric" autoComplete="one-time-code" required value={totpCode} onChange={(event) => setTotpCode(event.target.value)} />
      </div>
      <div className="flex flex-wrap gap-2">
        <Button size="sm" variant="danger" loading={loading} type="submit">{t("Confirmar cancelamento")}</Button>
        <Button size="sm" variant="secondary" type="button" onClick={onCancel}>{t("Voltar")}</Button>
      </div>
    </form>
  );
}

function paymentTone(status: string) {
  if (status === "completed" || status === "billed" || status === "paid") {
    return "success" as const;
  }
  return "neutral" as const;
}

function PaymentsPanel({ checkoutAvailable, productNames }: { checkoutAvailable: boolean; productNames: Map<string, string> }) {
  const { t } = usePortalLang();
  const [payments, setPayments] = useState<BillingPayment[]>([]);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState("");
  const [invoiceError, setInvoiceError] = useState("");
  const [invoiceLoadingID, setInvoiceLoadingID] = useState("");

  const load = useCallback(async () => {
    setLoading(true);
    setError("");
    try {
      const response = await api<BillingPaymentsResponse>("/billing/payments");
      setPayments(response.payments);
    } catch (cause) {
      setError(errorMessage(cause, t("Não foi possível carregar o histórico de pagamentos.")));
    } finally {
      setLoading(false);
    }
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, []);

  useEffect(() => {
    if (checkoutAvailable) {
      void load();
    } else {
      setLoading(false);
    }
  }, [checkoutAvailable, load]);

  async function openInvoice(transactionID: string) {
    setInvoiceError("");
    setInvoiceLoadingID(transactionID);
    try {
      const response = await api<{ invoice_url: string }>(`/billing/payments/${transactionID}/invoice`);
      window.open(response.invoice_url, "_blank", "noopener");
    } catch (cause) {
      setInvoiceError(errorMessage(cause, t("Não foi possível obter a fatura.")));
    } finally {
      setInvoiceLoadingID("");
    }
  }

  return (
    <Panel title={t("Histórico de pagamentos")} description={t("Cobranças concluídas consultadas diretamente no Paddle, com fatura fiscal em PDF emitida pelo provedor.")} actions={<Button size="sm" variant="secondary" loading={loading} onClick={() => void load()}>{t("Atualizar")}</Button>}>
      {error ? <div className="mb-4"><Alert variant="error">{error}</Alert></div> : null}
      {invoiceError ? <div className="mb-4"><Alert variant="error">{invoiceError}</Alert></div> : null}
      {!checkoutAvailable ? (
        <div className="rounded-xl border border-dashed border-slate-700 px-4 py-8 text-center text-sm text-slate-400">{t("O histórico fica disponível quando a integração de pagamento estiver configurada.")}</div>
      ) : !loading && payments.length === 0 ? (
        <div className="rounded-xl border border-dashed border-slate-700 px-4 py-8 text-center text-sm text-slate-400">{t("Nenhuma cobrança concluída ainda.")}</div>
      ) : (
        <div className="overflow-x-auto">
          <table className="w-full min-w-[44rem] text-left text-sm">
            <thead className="text-xs uppercase tracking-wide text-slate-500">
              <tr>
                <th className="pb-3 pr-4">{t("Data")}</th>
                <th className="pb-3 pr-4">{t("Descrição")}</th>
                <th className="pb-3 pr-4">{t("Valor")}</th>
                <th className="pb-3 pr-4">{t("Estado")}</th>
                <th className="pb-3">{t("Fatura")}</th>
              </tr>
            </thead>
            <tbody className="divide-y divide-slate-800">
              {payments.map((payment) => (
                <tr key={payment.id}>
                  <td className="py-3 pr-4 text-slate-300">{formatUnixMillis(payment.billed_at ?? payment.created_at)}</td>
                  <td className="py-3 pr-4">
                    <div className="text-slate-200">{payment.product_code ? `${productNames.get(payment.product_code) ?? payment.product_code} · ${t(billingCycleLabel(payment.billing_cycle ?? "monthly"))}` : "—"}</div>
                    <div className="mt-0.5 font-mono text-xs text-slate-500">{payment.invoice_number ?? payment.id}</div>
                  </td>
                  <td className="py-3 pr-4 text-slate-300">{formatUsdCents(payment.total_cents)}</td>
                  <td className="py-3 pr-4"><Badge tone={paymentTone(payment.status)}>{payment.status}</Badge></td>
                  <td className="py-3">
                    <Button size="sm" variant="secondary" loading={invoiceLoadingID === payment.id} onClick={() => void openInvoice(payment.id)}>PDF</Button>
                  </td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      )}
    </Panel>
  );
}

function grantTone(status: string) {
  if (status === "active") {
    return "success" as const;
  }
  if (status === "revoked") {
    return "danger" as const;
  }
  return "neutral" as const;
}

function grantStatusLabel(status: string) {
  if (status === "active") {
    return "Ativa";
  }
  if (status === "revoked") {
    return "Revogada";
  }
  return "Expirada";
}

function PromoGrantsPanel({ installations }: { installations: { id: string; name: string; status: string }[] }) {
  const { t } = usePortalLang();
  const [grants, setGrants] = useState<PromoGrantsResponse["grants"]>([]);
  const [code, setCode] = useState("");
  const [installationID, setInstallationID] = useState("");
  const [loading, setLoading] = useState(true);
  const [redeeming, setRedeeming] = useState(false);
  const [error, setError] = useState("");
  const [notice, setNotice] = useState("");
  const activeInstallations = installations.filter((installation) => installation.status === "active");

  const load = useCallback(async () => {
    setLoading(true);
    setError("");
    try {
      const response = await api<PromoGrantsResponse>("/promo-grants");
      setGrants(response.grants);
    } catch (cause) {
      setError(errorMessage(cause, t("Não foi possível carregar as concessões promocionais.")));
    } finally {
      setLoading(false);
    }
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, []);

  useEffect(() => {
    void load();
  }, [load]);

  useEffect(() => {
    if (installationID === "" && activeInstallations.length === 1) {
      setInstallationID(activeInstallations[0].id);
    }
  }, [activeInstallations, installationID]);

  async function handleRedeem(event: FormEvent) {
    event.preventDefault();
    setRedeeming(true);
    setError("");
    setNotice("");
    try {
      const response = await api<PromoRedeemResponse>("/promo-keys/redeem", {
        method: "POST",
        body: { code: code.trim(), installation_id: installationID },
      });
      setNotice(t("Concessão resgatada: {benefit}. A capacidade entra no próximo token de licença da instalação.", { benefit: response.benefit }));
      setCode("");
      await load();
    } catch (cause) {
      setError(errorMessage(cause, t("Não foi possível resgatar a chave promocional.")));
    } finally {
      setRedeeming(false);
    }
  }

  return (
    <Panel title={t("Concessões promocionais")} description={t("Chaves promocionais emitidas pela Anducore concedem capacidade temporária a uma instalação, sem assinatura nem cobrança.")} actions={<Button size="sm" variant="secondary" loading={loading} onClick={() => void load()}>{t("Atualizar")}</Button>}>
      {error ? <div className="mb-4"><Alert variant="error">{error}</Alert></div> : null}
      {notice ? <div className="mb-4"><Alert variant="success">{notice}</Alert></div> : null}
      <form className="grid gap-3 rounded-xl border border-slate-800 bg-slate-950/45 p-4 sm:grid-cols-[minmax(0,1fr)_minmax(0,16rem)_auto] sm:items-end" onSubmit={handleRedeem}>
        <TextField label={t("Chave promocional")} required value={code} onChange={(event) => setCode(event.target.value)} placeholder={t("Cole a chave recebida")} />
        <SelectField label={t("Instalação")} required value={installationID} onChange={(event) => setInstallationID(event.target.value)}>
          <option value="" disabled>{t("Escolha a instalação")}</option>
          {activeInstallations.map((installation) => (
            <option key={installation.id} value={installation.id}>{installation.name}</option>
          ))}
        </SelectField>
        <Button type="submit" loading={redeeming} disabled={code.trim() === "" || installationID === ""}>{t("Resgatar")}</Button>
      </form>
      {activeInstallations.length === 0 ? (
        <p className="mt-3 text-xs leading-5 text-slate-500">{t("O resgate exige ao menos uma instalação ativa na conta — ative o servidor DMC primeiro.")}</p>
      ) : null}
      {!loading && grants.length === 0 ? (
        <div className="mt-4 rounded-xl border border-dashed border-slate-700 px-4 py-8 text-center text-sm text-slate-400">{t("Nenhuma concessão resgatada nesta conta.")}</div>
      ) : null}
      {grants.length > 0 ? (
        <div className="mt-4 overflow-x-auto">
          <table className="w-full min-w-[42rem] text-left text-sm">
            <thead className="text-xs uppercase tracking-wide text-slate-500">
              <tr>
                <th className="pb-3 pr-4">{t("Benefício")}</th>
                <th className="pb-3 pr-4">{t("Instalação")}</th>
                <th className="pb-3 pr-4">{t("Capacidade")}</th>
                <th className="pb-3 pr-4">{t("Resgatada em")}</th>
                <th className="pb-3 pr-4">{t("Válida até")}</th>
                <th className="pb-3">{t("Estado")}</th>
              </tr>
            </thead>
            <tbody className="divide-y divide-slate-800">
              {grants.map((grant) => (
                <tr key={grant.id}>
                  <td className="py-3 pr-4 font-medium text-slate-200">{grant.benefit}</td>
                  <td className="py-3 pr-4 text-slate-300">{grant.installation_name || grant.installation_id}</td>
                  <td className="py-3 pr-4 text-cyan-200">{grant.unlimited ? t("Ilimitada") : grant.capacity}</td>
                  <td className="py-3 pr-4 text-slate-300">{formatUnixMillis(grant.redeemed_at)}</td>
                  <td className="py-3 pr-4 text-slate-300">{formatUnixMillis(grant.expires_at)}</td>
                  <td className="py-3"><Badge tone={grantTone(grant.status)}>{t(grantStatusLabel(grant.status))}</Badge></td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      ) : null}
    </Panel>
  );
}

export default function BillingPage() {
  const { t } = usePortalLang();
  const [catalog, setCatalog] = useState<BillingCatalogResponse | null>(null);
  const [overview, setOverview] = useState<BillingOverviewResponse | null>(null);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState("");
  const [installationID, setInstallationID] = useState("");
  const [productCode, setProductCode] = useState("device");
  const [billingCycle, setBillingCycle] = useState("monthly");
  const [quantity, setQuantity] = useState(1);
  const [purchasing, setPurchasing] = useState(false);
  const [purchaseError, setPurchaseError] = useState("");
  const [checkoutURL, setCheckoutURL] = useState("");
  const [cancelingID, setCancelingID] = useState("");
  const [changingID, setChangingID] = useState("");
  const [cancelingChangeID, setCancelingChangeID] = useState("");

  const load = useCallback(async () => {
    setLoading(true);
    setError("");
    try {
      const [catalogResponse, overviewResponse] = await Promise.all([
        api<BillingCatalogResponse>("/billing/catalog"),
        api<BillingOverviewResponse>("/billing/overview"),
      ]);
      setCatalog(catalogResponse);
      setOverview(overviewResponse);
      const firstActive = overviewResponse.installations.find((installation) => installation.status === "active");
      if (!installationID && firstActive) {
        setInstallationID(firstActive.id);
      }
    } catch (cause) {
      setError(errorMessage(cause, t("Não foi possível carregar assinaturas e capacidade.")));
    } finally {
      setLoading(false);
    }
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [installationID]);

  useEffect(() => {
    void load();
  }, [load]);

  const products = useMemo(() => catalog?.products ?? [], [catalog]);
  const selectedProduct = products.find((product) => product.code === productCode);
  const activeInstallations = overview?.installations.filter((installation) => installation.status === "active") ?? [];
  const installationNames = useMemo(() => new Map((overview?.installations ?? []).map((installation) => [installation.id, installation.name])), [overview]);
  const productNames = useMemo(() => new Map(products.map((product) => [product.code, product.name])), [products]);
  const estimatedPrice = priceFor(selectedProduct, billingCycle, quantity);
  const estimatedCapacity = (selectedProduct?.unit_capacity ?? 0) * quantity;
  const replaceableSubscriptions = useMemo(() => {
    if (!selectedProduct?.replaces_installation_subscriptions || !installationID) {
      return [];
    }
    return (overview?.subscriptions ?? []).filter((subscription) =>
      subscription.installation_id === installationID &&
      !subscription.cancel_at_period_end &&
      (subscription.status === "active" || subscription.status === "trialing" || subscription.status === "past_due"),
    );
  }, [selectedProduct, installationID, overview]);

  useEffect(() => {
    if (selectedProduct && quantity > selectedProduct.max_quantity) {
      setQuantity(selectedProduct.max_quantity);
    }
  }, [quantity, selectedProduct]);

  async function handlePurchase(event: FormEvent) {
    event.preventDefault();
    setPurchaseError("");
    setCheckoutURL("");
    if (!installationID || !selectedProduct) {
      setPurchaseError(t("Selecione uma instalação e um produto."));
      return;
    }
    setPurchasing(true);
    try {
      const response = await api<BillingCheckoutResponse>("/billing/checkouts", {
        method: "POST",
        body: { installation_id: installationID, product_code: productCode, billing_cycle: billingCycle, quantity },
      });
      setCheckoutURL(response.checkout_url);
      await load();
    } catch (cause) {
      setPurchaseError(errorMessage(cause, t("Não foi possível iniciar a compra.")));
    } finally {
      setPurchasing(false);
    }
  }

  if (loading && !catalog && !overview) {
    return <LoadingBlock message={t("Carregando assinaturas e capacidade...")} />;
  }

  return (
    <div className="space-y-6">
      {error ? <Alert variant="error">{error}</Alert> : null}
      {catalog && !catalog.checkout_available ? (
        <Alert variant="info">
          {t("O catálogo comercial já está disponível, mas a integração Paddle não está configurada neste ambiente. A compra será habilitada quando as credenciais e os preços do provedor forem configurados.")}
        </Alert>
      ) : null}

      <div className="grid gap-4 md:grid-cols-2 xl:grid-cols-3">
        {(overview?.installations ?? []).map((installation) => (
          <article key={installation.id} className="rounded-xl border border-slate-800 bg-slate-950/50 p-5">
            <div className="flex items-start justify-between gap-3">
              <div>
                <h2 className="font-semibold text-slate-100">{installation.name}</h2>
                <div className="mt-1 text-xs text-slate-500">{installation.id}</div>
              </div>
              <Badge tone={installation.status === "active" ? "success" : "danger"}>{installation.status === "active" ? t("Ativa") : t("Revogada")}</Badge>
            </div>
            <div className="mt-5 grid grid-cols-3 gap-2 text-center">
              <div className="rounded-lg border border-slate-800 bg-slate-900/60 p-3">
                <div className="text-[11px] uppercase tracking-wide text-slate-500">{t("Gratuita")}</div>
                <div className="mt-1 text-lg font-semibold text-slate-100">{installation.free_capacity}</div>
              </div>
              <div className="rounded-lg border border-slate-800 bg-slate-900/60 p-3">
                <div className="text-[11px] uppercase tracking-wide text-slate-500">{t("Paga")}</div>
                <div className="mt-1 text-lg font-semibold text-cyan-200">{installation.unlimited ? "∞" : installation.commercial_capacity}</div>
              </div>
              <div className="rounded-lg border border-cyan-500/25 bg-cyan-500/8 p-3">
                <div className="text-[11px] uppercase tracking-wide text-cyan-200/70">Total</div>
                <div className="mt-1 text-lg font-semibold text-cyan-100">{installation.unlimited ? t("Ilimitado") : installation.total_capacity}</div>
              </div>
            </div>
          </article>
        ))}
      </div>

      <Panel title={t("Comprar capacidade adicional")} description={t("Licenças individuais e pacotes são assinaturas em dólar americano processadas pelo Paddle. A capacidade entra no token de licença após confirmação do pagamento e da assinatura.")}>
        {activeInstallations.length === 0 ? (
          <div className="rounded-xl border border-dashed border-slate-700 px-4 py-8 text-center text-sm text-slate-400">
            {t("Ative uma instalação antes de comprar capacidade adicional.")}
          </div>
        ) : (
          <form className="space-y-5" onSubmit={handlePurchase}>
            {purchaseError ? <Alert variant="error">{purchaseError}</Alert> : null}
            {checkoutURL ? (
              <Alert variant="success">
                {t("Checkout criado.")} <a className="font-semibold underline" href={checkoutURL} target="_blank" rel="noreferrer">{t("Abrir pagamento seguro no Paddle")}</a>. {t("Após a confirmação, a assinatura aparecerá nesta página e o servidor refletirá a nova capacidade na próxima renovação de licença.")}
              </Alert>
            ) : null}
            <div className="grid gap-4 lg:grid-cols-4">
              <SelectField label={t("Instalação")} value={installationID} onChange={(event) => setInstallationID(event.target.value)}>
                {activeInstallations.map((installation) => <option key={installation.id} value={installation.id}>{installation.name}</option>)}
              </SelectField>
              <SelectField label={t("Produto")} value={productCode} onChange={(event) => setProductCode(event.target.value)}>
                {products.map((product) => <option key={product.code} value={product.code}>{product.unlimited ? product.name : `${product.name} (+${product.unit_capacity})`}</option>)}
              </SelectField>
              <SelectField label={t("Cobrança")} value={billingCycle} onChange={(event) => setBillingCycle(event.target.value)}>
                <option value="monthly">{t("Mensal")}</option>
                <option value="annual">{t("Anual com 20% de desconto")}</option>
              </SelectField>
              <TextField label={t("Quantidade")} type="number" min={1} max={selectedProduct?.max_quantity ?? 1} required value={quantity} onChange={(event) => setQuantity(Number(event.target.value))} hint={selectedProduct ? t("Máximo {max}", { max: selectedProduct.max_quantity }) : undefined} />
            </div>
            {selectedProduct?.replaces_installation_subscriptions ? (
              <Alert variant="warning">
                {t("Ao ativar a assinatura Ilimitado nesta instalação,")} {replaceableSubscriptions.length > 0
                  ? t("as {count} assinatura(s) ativa(s) dela ({names}) serão agendadas para cancelamento automático ao fim do período já pago", { count: replaceableSubscriptions.length, names: replaceableSubscriptions.map((subscription) => productNames.get(subscription.product_code) ?? subscription.product_code).join(", ") })
                  : t("as demais assinaturas ativas dela, se existirem, serão agendadas para cancelamento automático ao fim do período já pago")}. {t("Não haverá novas cobranças dessas assinaturas após o período vigente, e não há reembolso automático proporcional. Assinaturas de outras instalações não são afetadas.")}
              </Alert>
            ) : null}
            <div className="flex flex-col gap-4 rounded-xl border border-slate-800 bg-slate-950/50 p-4 sm:flex-row sm:items-center sm:justify-between">
              <div className="text-sm leading-6 text-slate-400">
                <div>{t("Capacidade adicional:")} <span className="font-semibold text-slate-100">{selectedProduct?.unlimited ? t("ilimitada") : t("{count} dispositivos", { count: estimatedCapacity })}</span></div>
                <div>{t("Valor recorrente {cycle}:", { cycle: t(billingCycleLabel(billingCycle)) })} <span className="font-semibold text-cyan-200">{formatUsdCents(estimatedPrice)}</span>{billingCycle === "annual" ? ` ${t("por ano")}` : ` ${t("por mês")}`}</div>
              </div>
              <Button type="submit" loading={purchasing} disabled={!catalog?.checkout_available}>{t("Continuar para pagamento")}</Button>
            </div>
          </form>
        )}
      </Panel>

      <Panel title={t("Assinaturas")} description={t("Estado comercial informado pelo Paddle e capacidade considerada no próximo token de licença.")} actions={<Button size="sm" variant="secondary" loading={loading} onClick={() => void load()}>{t("Atualizar")}</Button>}>
        {!overview || overview.subscriptions.length === 0 ? (
          <div className="rounded-xl border border-dashed border-slate-700 px-4 py-8 text-center text-sm text-slate-400">{t("Nenhuma assinatura contratada ainda.")}</div>
        ) : (
          <div className="space-y-4">
            {overview.subscriptions.map((subscription) => (
              <article key={subscription.id} className="rounded-xl border border-slate-800 bg-slate-950/50 p-5">
                <div className="flex flex-col gap-4 lg:flex-row lg:items-start lg:justify-between">
                  <div>
                    <div className="flex flex-wrap items-center gap-2">
                      <h3 className="font-semibold text-slate-100">{productNames.get(subscription.product_code) ?? subscription.product_code}</h3>
                      <Badge tone={subscriptionTone(subscription)}>{t(billingSubscriptionStatusLabel(subscription.status))}</Badge>
                      {subscription.cancel_at_period_end ? <Badge tone="warning">{t("cancela ao fim do ciclo")}</Badge> : null}
                      {subscription.contributes_capacity ? <Badge tone="info">{subscription.product_code === "unlimited" ? t("capacidade ilimitada") : t("+{count} dispositivos", { count: subscription.capacity })}</Badge> : <Badge tone="neutral">{t("sem capacidade atual")}</Badge>}
                    </div>
                    <div className="mt-2 text-sm text-slate-400">
                      {t("Instalação:")} <span className="text-slate-300">{installationNames.get(subscription.installation_id) ?? subscription.installation_id}</span> · {t("cobrança")} {t(billingCycleLabel(subscription.billing_cycle))} · {t("quantidade")} {subscription.quantity}
                    </div>
                  </div>
                  <div className="grid gap-3 text-sm sm:grid-cols-2 lg:min-w-[24rem]">
                    <div className="rounded-lg border border-slate-800 bg-slate-900/60 p-3">
                      <div className="text-xs uppercase tracking-wide text-slate-500">{t("Período atual termina")}</div>
                      <div className="mt-1 text-slate-200">{formatUnixMillis(subscription.current_period_end)}</div>
                    </div>
                    <div className="rounded-lg border border-slate-800 bg-slate-900/60 p-3">
                      <div className="text-xs uppercase tracking-wide text-slate-500">ID Paddle</div>
                      <div className="mt-1 truncate font-mono text-xs text-slate-300">{subscription.provider_subscription_id ?? "—"}</div>
                    </div>
                  </div>
                </div>
                {subscription.pending_change ? (
                  <div className="mt-4 rounded-xl border border-amber-500/25 bg-amber-500/8 px-4 py-3 text-sm leading-6 text-amber-100/90">
                    <div className="flex flex-wrap items-center justify-between gap-2">
                      <div>
                        <span className="font-semibold">{t("Mudança agendada:")}</span> {productNames.get(subscription.pending_change.product_code) ?? subscription.pending_change.product_code} · {t(billingCycleLabel(subscription.pending_change.billing_cycle))} · {t("quantidade")} {subscription.pending_change.quantity}
                        {subscription.pending_change.effective_at ? <> · {t("vigora aproximadamente em")} {formatUnixMillis(subscription.pending_change.effective_at)}</> : null}
                      </div>
                      <Button size="sm" variant="secondary" type="button" onClick={() => setCancelingChangeID(subscription.id)}>{t("Desfazer mudança")}</Button>
                    </div>
                  </div>
                ) : null}
                {cancelingChangeID === subscription.id ? <CancelScheduledChangeForm subscription={subscription} onCancel={() => setCancelingChangeID("")} onCompleted={load} /> : null}
                {(subscription.status === "active" || subscription.status === "trialing" || subscription.status === "past_due") && !subscription.cancel_at_period_end ? (
                  <div className="mt-4 flex flex-wrap gap-2 border-t border-slate-800 pt-4">
                    {subscription.status !== "past_due" && catalog?.checkout_available && !subscription.pending_change ? (
                      <Button size="sm" variant="secondary" type="button" onClick={() => setChangingID(subscription.id)}>{t("Alterar assinatura")}</Button>
                    ) : null}
                    <Button size="sm" variant="secondary" type="button" onClick={() => setCancelingID(subscription.id)}>{t("Cancelar renovação")}</Button>
                  </div>
                ) : null}
                {changingID === subscription.id ? <ChangeSubscriptionForm subscription={subscription} products={products} onCancel={() => setChangingID("")} onCompleted={async () => { setChangingID(""); await load(); }} /> : null}
                {cancelingID === subscription.id ? <CancelSubscriptionForm subscription={subscription} onCancel={() => setCancelingID("")} onCompleted={load} /> : null}
              </article>
            ))}
          </div>
        )}
      </Panel>

      <PromoGrantsPanel installations={overview?.installations ?? []} />

      <PaymentsPanel checkoutAvailable={catalog?.checkout_available ?? false} productNames={productNames} />

      <Panel title={t("Pedidos recentes")} description={t("Checkouts criados e estado dos pagamentos iniciais conhecidos pelo portal.")}>
        {!overview || overview.orders.length === 0 ? (
          <div className="rounded-xl border border-dashed border-slate-700 px-4 py-8 text-center text-sm text-slate-400">{t("Nenhum pedido criado.")}</div>
        ) : (
          <div className="overflow-x-auto">
            <table className="w-full min-w-[46rem] text-left text-sm">
              <thead className="text-xs uppercase tracking-wide text-slate-500">
                <tr>
                  <th className="pb-3 pr-4">{t("Pedido")}</th>
                  <th className="pb-3 pr-4">{t("Produto")}</th>
                  <th className="pb-3 pr-4">{t("Valor")}</th>
                  <th className="pb-3 pr-4">{t("Estado")}</th>
                  <th className="pb-3">{t("Ação")}</th>
                </tr>
              </thead>
              <tbody className="divide-y divide-slate-800">
                {overview.orders.map((order) => (
                  <tr key={order.id}>
                    <td className="py-3 pr-4">
                      <div className="font-mono text-xs text-slate-300">{order.id}</div>
                      <div className="mt-1 text-xs text-slate-500">{formatUnixMillis(order.created_at)}</div>
                    </td>
                    <td className="py-3 pr-4 text-slate-300">{productNames.get(order.product_code) ?? order.product_code} × {order.quantity}</td>
                    <td className="py-3 pr-4 text-slate-300">{formatUsdCents(order.amount_cents)}</td>
                    <td className="py-3 pr-4"><Badge tone={orderTone(order.status)}>{t(billingOrderStatusLabel(order.status))}</Badge></td>
                    <td className="py-3">
                      {order.checkout_url && (order.status === "checkout_created" || order.status === "pending_provider") ? <a className="text-sm font-medium text-cyan-300 hover:text-cyan-200" href={order.checkout_url} target="_blank" rel="noreferrer">{t("Abrir checkout")}</a> : <span className="text-slate-600">—</span>}
                    </td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        )}
      </Panel>
    </div>
  );
}
