import { FormEvent, useCallback, useEffect, useMemo, useState } from "react";
import { api, errorMessage } from "../lib/api";
import { billingCycleLabel, billingOrderStatusLabel, billingSubscriptionStatusLabel, formatUnixMillis, formatUsdCents } from "../lib/format";
import type { BillingCatalogResponse, BillingCheckoutResponse, BillingOverviewResponse, BillingProduct, BillingSubscription } from "../types";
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
      setError(errorMessage(cause, "Não foi possível cancelar a assinatura."));
    } finally {
      setLoading(false);
    }
  }

  return (
    <form className="mt-4 space-y-3 rounded-xl border border-amber-500/30 bg-amber-500/8 p-4" onSubmit={handleSubmit}>
      <div className="text-sm font-semibold text-amber-100">Cancelar renovação</div>
      <p className="text-sm leading-6 text-amber-100/85">
        A assinatura não será renovada no próximo ciclo. A capacidade permanece disponível até o fim do período já pago; não há reembolso automático proporcional.
      </p>
      {error ? <Alert variant="error">{error}</Alert> : null}
      <div className="max-w-xs">
        <TextField label="Código MFA" inputMode="numeric" autoComplete="one-time-code" required value={totpCode} onChange={(event) => setTotpCode(event.target.value)} />
      </div>
      <div className="flex flex-wrap gap-2">
        <Button size="sm" variant="danger" loading={loading} type="submit">Confirmar cancelamento</Button>
        <Button size="sm" variant="secondary" type="button" onClick={onCancel}>Voltar</Button>
      </div>
    </form>
  );
}

export default function BillingPage() {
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
      setError(errorMessage(cause, "Não foi possível carregar assinaturas e capacidade."));
    } finally {
      setLoading(false);
    }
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
      setPurchaseError("Selecione uma instalação e um produto.");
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
      setPurchaseError(errorMessage(cause, "Não foi possível iniciar a compra."));
    } finally {
      setPurchasing(false);
    }
  }

  if (loading && !catalog && !overview) {
    return <LoadingBlock message="Carregando assinaturas e capacidade..." />;
  }

  return (
    <div className="space-y-6">
      {error ? <Alert variant="error">{error}</Alert> : null}
      {catalog && !catalog.checkout_available ? (
        <Alert variant="info">
          O catálogo comercial já está disponível, mas a integração Paddle não está configurada neste ambiente. A compra será habilitada quando as credenciais e os preços do provedor forem configurados.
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
              <Badge tone={installation.status === "active" ? "success" : "danger"}>{installation.status === "active" ? "Ativa" : "Revogada"}</Badge>
            </div>
            <div className="mt-5 grid grid-cols-3 gap-2 text-center">
              <div className="rounded-lg border border-slate-800 bg-slate-900/60 p-3">
                <div className="text-[11px] uppercase tracking-wide text-slate-500">Gratuita</div>
                <div className="mt-1 text-lg font-semibold text-slate-100">{installation.free_capacity}</div>
              </div>
              <div className="rounded-lg border border-slate-800 bg-slate-900/60 p-3">
                <div className="text-[11px] uppercase tracking-wide text-slate-500">Paga</div>
                <div className="mt-1 text-lg font-semibold text-cyan-200">{installation.unlimited ? "∞" : installation.commercial_capacity}</div>
              </div>
              <div className="rounded-lg border border-cyan-500/25 bg-cyan-500/8 p-3">
                <div className="text-[11px] uppercase tracking-wide text-cyan-200/70">Total</div>
                <div className="mt-1 text-lg font-semibold text-cyan-100">{installation.unlimited ? "Ilimitado" : installation.total_capacity}</div>
              </div>
            </div>
          </article>
        ))}
      </div>

      <Panel title="Comprar capacidade adicional" description="Licenças individuais e pacotes são assinaturas em dólar americano processadas pelo Paddle. A capacidade entra no token de licença após confirmação do pagamento e da assinatura.">
        {activeInstallations.length === 0 ? (
          <div className="rounded-xl border border-dashed border-slate-700 px-4 py-8 text-center text-sm text-slate-400">
            Ative uma instalação antes de comprar capacidade adicional.
          </div>
        ) : (
          <form className="space-y-5" onSubmit={handlePurchase}>
            {purchaseError ? <Alert variant="error">{purchaseError}</Alert> : null}
            {checkoutURL ? (
              <Alert variant="success">
                Checkout criado. <a className="font-semibold underline" href={checkoutURL} target="_blank" rel="noreferrer">Abrir pagamento seguro no Paddle</a>. Após a confirmação, a assinatura aparecerá nesta página e o servidor refletirá a nova capacidade na próxima renovação de licença.
              </Alert>
            ) : null}
            <div className="grid gap-4 lg:grid-cols-4">
              <SelectField label="Instalação" value={installationID} onChange={(event) => setInstallationID(event.target.value)}>
                {activeInstallations.map((installation) => <option key={installation.id} value={installation.id}>{installation.name}</option>)}
              </SelectField>
              <SelectField label="Produto" value={productCode} onChange={(event) => setProductCode(event.target.value)}>
                {products.map((product) => <option key={product.code} value={product.code}>{product.unlimited ? product.name : `${product.name} (+${product.unit_capacity})`}</option>)}
              </SelectField>
              <SelectField label="Cobrança" value={billingCycle} onChange={(event) => setBillingCycle(event.target.value)}>
                <option value="monthly">Mensal</option>
                <option value="annual">Anual com 20% de desconto</option>
              </SelectField>
              <TextField label="Quantidade" type="number" min={1} max={selectedProduct?.max_quantity ?? 1} required value={quantity} onChange={(event) => setQuantity(Number(event.target.value))} hint={selectedProduct ? `Máximo ${selectedProduct.max_quantity}` : undefined} />
            </div>
            {selectedProduct?.replaces_installation_subscriptions ? (
              <Alert variant="warning">
                Ao ativar a assinatura Ilimitado nesta instalação, {replaceableSubscriptions.length > 0
                  ? `as ${replaceableSubscriptions.length} assinatura(s) ativa(s) dela (${replaceableSubscriptions.map((subscription) => productNames.get(subscription.product_code) ?? subscription.product_code).join(", ")}) serão agendadas para cancelamento automático ao fim do período já pago`
                  : "as demais assinaturas ativas dela, se existirem, serão agendadas para cancelamento automático ao fim do período já pago"}. Não haverá novas cobranças dessas assinaturas após o período vigente, e não há reembolso automático proporcional. Assinaturas de outras instalações não são afetadas.
              </Alert>
            ) : null}
            <div className="flex flex-col gap-4 rounded-xl border border-slate-800 bg-slate-950/50 p-4 sm:flex-row sm:items-center sm:justify-between">
              <div className="text-sm leading-6 text-slate-400">
                <div>Capacidade adicional: <span className="font-semibold text-slate-100">{selectedProduct?.unlimited ? "ilimitada" : `${estimatedCapacity} dispositivos`}</span></div>
                <div>Valor recorrente {billingCycleLabel(billingCycle)}: <span className="font-semibold text-cyan-200">{formatUsdCents(estimatedPrice)}</span>{billingCycle === "annual" ? " por ano" : " por mês"}</div>
              </div>
              <Button type="submit" loading={purchasing} disabled={!catalog?.checkout_available}>Continuar para pagamento</Button>
            </div>
          </form>
        )}
      </Panel>

      <Panel title="Assinaturas" description="Estado comercial informado pelo Paddle e capacidade considerada no próximo token de licença." actions={<Button size="sm" variant="secondary" loading={loading} onClick={() => void load()}>Atualizar</Button>}>
        {!overview || overview.subscriptions.length === 0 ? (
          <div className="rounded-xl border border-dashed border-slate-700 px-4 py-8 text-center text-sm text-slate-400">Nenhuma assinatura contratada ainda.</div>
        ) : (
          <div className="space-y-4">
            {overview.subscriptions.map((subscription) => (
              <article key={subscription.id} className="rounded-xl border border-slate-800 bg-slate-950/50 p-5">
                <div className="flex flex-col gap-4 lg:flex-row lg:items-start lg:justify-between">
                  <div>
                    <div className="flex flex-wrap items-center gap-2">
                      <h3 className="font-semibold text-slate-100">{productNames.get(subscription.product_code) ?? subscription.product_code}</h3>
                      <Badge tone={subscriptionTone(subscription)}>{billingSubscriptionStatusLabel(subscription.status)}</Badge>
                      {subscription.cancel_at_period_end ? <Badge tone="warning">cancela ao fim do ciclo</Badge> : null}
                      {subscription.contributes_capacity ? <Badge tone="info">{subscription.product_code === "unlimited" ? "capacidade ilimitada" : `+${subscription.capacity} dispositivos`}</Badge> : <Badge tone="neutral">sem capacidade atual</Badge>}
                    </div>
                    <div className="mt-2 text-sm text-slate-400">
                      Instalação: <span className="text-slate-300">{installationNames.get(subscription.installation_id) ?? subscription.installation_id}</span> · cobrança {billingCycleLabel(subscription.billing_cycle)} · quantidade {subscription.quantity}
                    </div>
                  </div>
                  <div className="grid gap-3 text-sm sm:grid-cols-2 lg:min-w-[24rem]">
                    <div className="rounded-lg border border-slate-800 bg-slate-900/60 p-3">
                      <div className="text-xs uppercase tracking-wide text-slate-500">Período atual termina</div>
                      <div className="mt-1 text-slate-200">{formatUnixMillis(subscription.current_period_end)}</div>
                    </div>
                    <div className="rounded-lg border border-slate-800 bg-slate-900/60 p-3">
                      <div className="text-xs uppercase tracking-wide text-slate-500">ID Paddle</div>
                      <div className="mt-1 truncate font-mono text-xs text-slate-300">{subscription.provider_subscription_id ?? "—"}</div>
                    </div>
                  </div>
                </div>
                {(subscription.status === "active" || subscription.status === "trialing" || subscription.status === "past_due") && !subscription.cancel_at_period_end ? (
                  <div className="mt-4 border-t border-slate-800 pt-4">
                    <Button size="sm" variant="secondary" type="button" onClick={() => setCancelingID(subscription.id)}>Cancelar renovação</Button>
                  </div>
                ) : null}
                {cancelingID === subscription.id ? <CancelSubscriptionForm subscription={subscription} onCancel={() => setCancelingID("")} onCompleted={load} /> : null}
              </article>
            ))}
          </div>
        )}
      </Panel>

      <Panel title="Pedidos recentes" description="Checkouts criados e estado dos pagamentos iniciais conhecidos pelo portal.">
        {!overview || overview.orders.length === 0 ? (
          <div className="rounded-xl border border-dashed border-slate-700 px-4 py-8 text-center text-sm text-slate-400">Nenhum pedido criado.</div>
        ) : (
          <div className="overflow-x-auto">
            <table className="w-full min-w-[46rem] text-left text-sm">
              <thead className="text-xs uppercase tracking-wide text-slate-500">
                <tr>
                  <th className="pb-3 pr-4">Pedido</th>
                  <th className="pb-3 pr-4">Produto</th>
                  <th className="pb-3 pr-4">Valor</th>
                  <th className="pb-3 pr-4">Estado</th>
                  <th className="pb-3">Ação</th>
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
                    <td className="py-3 pr-4"><Badge tone={orderTone(order.status)}>{billingOrderStatusLabel(order.status)}</Badge></td>
                    <td className="py-3">
                      {order.checkout_url && (order.status === "checkout_created" || order.status === "pending_provider") ? <a className="text-sm font-medium text-cyan-300 hover:text-cyan-200" href={order.checkout_url} target="_blank" rel="noreferrer">Abrir checkout</a> : <span className="text-slate-600">—</span>}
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
