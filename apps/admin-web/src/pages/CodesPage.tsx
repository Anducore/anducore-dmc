import { useEffect, useState } from "react";
import { api } from "../lib/api";
import { usePreferences } from "../lib/preferences";
import type { EnrollmentCode, EnrollmentCodeResponse, EnrollmentCodesResponse } from "../types";
import { Alert, Card, PrimaryButton, TextField } from "../components/ui";
import { formatTimestamp } from "../lib/format";

type EnrollmentCodeStatusFilter = "active" | "all" | "expired" | "revoked" | "exhausted";

function enrollmentCodeStatus(code: EnrollmentCode, t: (message: string) => string) {
  if (code.revoked_at) {
    return { key: "revoked", label: t("Revogado"), classes: "border-red-500/40 bg-red-500/10 text-red-200" };
  }
  if (code.expires_at <= Date.now()) {
    return { key: "expired", label: t("Expirado"), classes: "border-slate-500/40 bg-slate-500/10 text-slate-300" };
  }
  if (code.use_count >= code.max_uses) {
    return { key: "exhausted", label: t("Esgotado"), classes: "border-amber-500/40 bg-amber-500/10 text-amber-200" };
  }
  return { key: "active", label: t("Ativo"), classes: "border-emerald-500/40 bg-emerald-500/10 text-emerald-200" };
}

export default function CodesPage() {
  const { t } = usePreferences();
  const [enrollmentCodes, setEnrollmentCodes] = useState<EnrollmentCode[]>([]);
  const [enrollmentCode, setEnrollmentCode] = useState<EnrollmentCodeResponse | null>(null);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState("");
  const [notice, setNotice] = useState("");
  const [label, setLabel] = useState(() => t("Instalação laboratório"));
  const [expiresInMinutes, setExpiresInMinutes] = useState("60");
  const [maxUses, setMaxUses] = useState("1");
  const [creatingCode, setCreatingCode] = useState(false);
  const [actionCodeID, setActionCodeID] = useState("");
  const [statusFilter, setStatusFilter] = useState<EnrollmentCodeStatusFilter>("active");

  const filteredEnrollmentCodes = enrollmentCodes.filter((code) => {
    const statusKey = enrollmentCodeStatus(code, t).key;
    if (statusFilter === "all") {
      return true;
    }
    return statusKey === statusFilter;
  });

  async function loadData(showLoading = false) {
    if (showLoading) {
      setLoading(true);
    }
    try {
      const codesResponse = await api<EnrollmentCodesResponse>("/enrollment-codes");
      setEnrollmentCodes(codesResponse.enrollment_codes);
      setError("");
    } catch (cause) {
      setError(cause instanceof Error ? cause.message : t("Não foi possível carregar os códigos de ativação."));
    } finally {
      setLoading(false);
    }
  }

  useEffect(() => {
    void loadData(true);
  }, []);

  async function createEnrollmentCode(event: React.FormEvent) {
    event.preventDefault();
    setCreatingCode(true);
    setError("");
    setNotice("");
    const expires = Number.parseInt(expiresInMinutes, 10);
    const uses = Number.parseInt(maxUses, 10);
    if (!Number.isFinite(expires) || expires < 5 || expires > 10080 || !Number.isFinite(uses) || uses < 1 || uses > 10000) {
      setError(t("Informe uma validade entre 5 e 10080 minutos e um número de usos entre 1 e 10000."));
      setCreatingCode(false);
      return;
    }
    try {
      const response = await api<EnrollmentCodeResponse>("/enrollment-codes", {
        method: "POST",
        body: { label, expires_in_minutes: expires, max_uses: uses },
      });
      setEnrollmentCode(response);
      setNotice(t("Código criado para {uses} uso(s). Ele será exibido apenas nesta tela.", { uses }));
      await loadData(false);
    } catch (cause) {
      setError(cause instanceof Error ? cause.message : t("Não foi possível criar o código de ativação."));
    } finally {
      setCreatingCode(false);
    }
  }

  async function extendEnrollmentCode(code: EnrollmentCode) {
    const input = window.prompt(t("Nova validade em minutos a partir de agora (5 a 10080):"), "60");
    if (input === null) {
      return;
    }
    const minutes = Number.parseInt(input, 10);
    if (!Number.isFinite(minutes) || minutes < 5 || minutes > 10080) {
      setError(t("Informe uma validade entre 5 e 10080 minutos."));
      return;
    }
    setActionCodeID(code.id);
    setError("");
    try {
      await api(`/enrollment-codes/${code.id}/extend`, { method: "POST", body: { expires_in_minutes: minutes } });
      setNotice(t("Validade do código{label} estendida.", { label: code.label ? ` "${code.label}"` : "" }));
      await loadData(false);
    } catch (cause) {
      setError(cause instanceof Error ? cause.message : t("Não foi possível estender a validade do código."));
    } finally {
      setActionCodeID("");
    }
  }

  async function revokeEnrollmentCode(code: EnrollmentCode) {
    if (!window.confirm(t("Revogar o código de ativação{label}? Ele não poderá mais ser usado em novos registros.", { label: code.label ? ` "${code.label}"` : "" }))) {
      return;
    }
    setActionCodeID(code.id);
    setError("");
    try {
      await api(`/enrollment-codes/${code.id}`, { method: "DELETE" });
      setNotice(t("Código{label} revogado.", { label: code.label ? ` "${code.label}"` : "" }));
      await loadData(false);
    } catch (cause) {
      setError(cause instanceof Error ? cause.message : t("Não foi possível revogar o código."));
    } finally {
      setActionCodeID("");
    }
  }

  return (
    <div className="space-y-6 sm:space-y-8">
      <div>
        <p className="text-sm font-medium uppercase tracking-[0.3em] text-cyan-400">{t("Gerenciamento de códigos")}</p>
        <h1 className="mt-3 text-2xl font-semibold sm:text-3xl">{t("Códigos de ativação")}</h1>
        <p className="mt-2 text-sm text-slate-400 sm:text-base">{t("Crie e gerencie os códigos usados no autorregistro de agentes.")}</p>
      </div>

      {error ? <Alert variant="error">{error}</Alert> : null}
      {notice ? <Alert variant="success">{notice}</Alert> : null}
      {loading ? <Alert variant="info">{t("Carregando códigos...")}</Alert> : null}

      <Card className="p-4 sm:p-6">
        <h2 className="text-lg font-semibold">{t("Gerar código de ativação")}</h2>
        <p className="mt-1 text-sm text-slate-400">{t("Use o código no instalador ou no comando de enrollment do agente. Para implantação em massa, gere um código reutilizável e distribua-o com o script/GPO.")}</p>
        <form className="mt-5 grid gap-4 md:grid-cols-[1fr_11rem_10rem_auto] md:items-end" onSubmit={createEnrollmentCode}>
          <TextField label={t("Identificação do código")} value={label} onChange={(event) => setLabel(event.target.value)} maxLength={120} />
          <TextField label={t("Validade (minutos)")} type="number" min={5} max={10080} inputMode="numeric" value={expiresInMinutes} onChange={(event) => setExpiresInMinutes(event.target.value)} hint={t("60 = 1h; 10080 = 7 dias")} />
          <TextField label={t("Número de usos")} type="number" min={1} max={10000} inputMode="numeric" value={maxUses} onChange={(event) => setMaxUses(event.target.value)} hint={t("1 a 10000")} />
          <PrimaryButton loading={creatingCode} className="md:w-56" type="submit">{t("Gerar código")}</PrimaryButton>
        </form>
        {enrollmentCode ? (
          <div className="mt-5 rounded-xl border border-cyan-500/30 bg-cyan-500/10 p-4">
            <div className="text-sm text-cyan-100">{t("Código de ativação")}</div>
            <code className="mt-2 block break-all rounded bg-slate-950 px-3 py-2 text-lg text-cyan-200">{enrollmentCode.code}</code>
            <p className="mt-3 text-sm text-slate-300">{t("Expira em {expires} e pode ser usado em até {max} dispositivo(s).", { expires: formatTimestamp(enrollmentCode.expires_at), max: enrollmentCode.max_uses })}</p>
            <p className="mt-2 text-xs text-slate-400">
              {t("Exemplo manual:")} dmc-agent.exe enroll --server-url http://SERVIDOR:8080 --code {enrollmentCode.code} --allow-insecure-http
            </p>
          </div>
        ) : null}
      </Card>

      <Card className="overflow-hidden">
        <div className="flex flex-col gap-4 border-b border-slate-800 px-4 py-4 sm:px-6 lg:flex-row lg:items-end lg:justify-between">
          <div>
            <h2 className="text-lg font-semibold">{t("Códigos criados")}</h2>
            <p className="mt-1 text-sm text-slate-400">{t("O valor do código nunca é armazenado nem exibido novamente. Revogue códigos não utilizados ou estenda a validade dos que ainda serão distribuídos.")}</p>
          </div>
          <label className="grid gap-1 text-sm text-slate-300 lg:w-56">
            {t("Exibir códigos")}
            <select
              className="min-h-11 rounded-lg border border-slate-700 bg-slate-950 px-3 py-2 text-slate-100 outline-none transition focus:border-cyan-500 md:min-h-10"
              value={statusFilter}
              onChange={(event) => setStatusFilter(event.target.value as EnrollmentCodeStatusFilter)}
            >
              <option value="active">{t("Ativos")}</option>
              <option value="all">{t("Todos")}</option>
              <option value="expired">{t("Expirados")}</option>
              <option value="revoked">{t("Revogados")}</option>
              <option value="exhausted">{t("Esgotados")}</option>
            </select>
          </label>
        </div>
        {enrollmentCodes.length === 0 ? (
          <div className="px-4 sm:px-6 py-8 text-center text-slate-400">{t("Nenhum código de ativação criado.")}</div>
        ) : filteredEnrollmentCodes.length === 0 ? (
          <div className="px-4 sm:px-6 py-8 text-center text-slate-400">{t("Nenhum código encontrado para o filtro selecionado.")}</div>
        ) : (
          <>
            <div className="divide-y divide-slate-800 md:hidden">
              {filteredEnrollmentCodes.map((code) => {
                const status = enrollmentCodeStatus(code, t);
                return (
                  <article key={code.id} className="space-y-3 px-4 py-4">
                    <div className="flex items-start justify-between gap-3">
                      <div className="min-w-0">
                        <h3 className="truncate font-medium text-slate-100">{code.label || t("Sem identificação")}</h3>
                        <p className="mt-1 text-xs text-slate-500">{t("Criado em {created}", { created: formatTimestamp(code.created_at) })}</p>
                      </div>
                      <span className={`shrink-0 rounded-full border px-2.5 py-1 text-xs ${status.classes}`}>{status.label}</span>
                    </div>
                    <dl className="grid gap-2 text-sm">
                      <div className="flex items-start justify-between gap-4">
                        <dt className="text-slate-500">{t("Expira em")}</dt>
                        <dd className="text-right text-slate-300">{formatTimestamp(code.expires_at)}</dd>
                      </div>
                      <div className="flex items-start justify-between gap-4">
                        <dt className="text-slate-500">{t("Usos")}</dt>
                        <dd className="text-right text-slate-300">{t("{used} de {max}", { used: code.use_count, max: code.max_uses })}</dd>
                      </div>
                    </dl>
                    {!code.revoked_at ? (
                      <div className="flex flex-wrap gap-2">
                        <button className="inline-flex min-h-11 items-center rounded bg-cyan-700 px-3 py-2 text-xs font-semibold text-white disabled:opacity-50 md:min-h-9" disabled={actionCodeID === code.id} onClick={() => void extendEnrollmentCode(code)}>
                          {t("Estender validade")}
                        </button>
                        <button className="inline-flex min-h-11 items-center rounded bg-red-700/80 px-3 py-2 text-xs font-semibold text-white disabled:opacity-50 md:min-h-9" disabled={actionCodeID === code.id} onClick={() => void revokeEnrollmentCode(code)}>
                          {t("Revogar")}
                        </button>
                      </div>
                    ) : null}
                  </article>
                );
              })}
            </div>
            <div className="hidden overflow-x-auto md:block">
              <table className="w-full min-w-[44rem] text-left text-sm">
                <thead className="bg-slate-950/70 text-xs uppercase tracking-wide text-slate-400">
                  <tr>
                    <th className="px-4 sm:px-6 py-3">{t("Identificação")}</th>
                    <th className="px-4 sm:px-6 py-3">{t("Status")}</th>
                    <th className="px-4 sm:px-6 py-3">{t("Usos")}</th>
                    <th className="px-4 sm:px-6 py-3">{t("Expira em")}</th>
                    <th className="px-4 sm:px-6 py-3">{t("Criado em")}</th>
                    <th className="px-4 sm:px-6 py-3">{t("Ações")}</th>
                  </tr>
                </thead>
                <tbody className="divide-y divide-slate-800">
                  {filteredEnrollmentCodes.map((code) => {
                    const status = enrollmentCodeStatus(code, t);
                    return (
                      <tr key={code.id}>
                        <td className="px-4 sm:px-6 py-4 font-medium">{code.label || t("Sem identificação")}</td>
                        <td className="px-4 sm:px-6 py-4">
                          <span className={`inline-flex rounded-full border px-2.5 py-1 text-xs ${status.classes}`}>{status.label}</span>
                        </td>
                        <td className="px-4 sm:px-6 py-4 text-slate-300">{t("{used} de {max}", { used: code.use_count, max: code.max_uses })}</td>
                        <td className="px-4 sm:px-6 py-4 text-slate-300">{formatTimestamp(code.expires_at)}</td>
                        <td className="px-4 sm:px-6 py-4 text-slate-300">{formatTimestamp(code.created_at)}</td>
                        <td className="px-4 sm:px-6 py-4">
                          {!code.revoked_at ? (
                            <div className="flex gap-2">
                              <button className="rounded bg-cyan-700 px-3 py-1.5 text-xs font-semibold text-white disabled:opacity-50" disabled={actionCodeID === code.id} onClick={() => void extendEnrollmentCode(code)}>
                                {t("Estender")}
                              </button>
                              <button className="rounded bg-red-700/80 px-3 py-1.5 text-xs font-semibold text-white disabled:opacity-50" disabled={actionCodeID === code.id} onClick={() => void revokeEnrollmentCode(code)}>
                                {t("Revogar")}
                              </button>
                            </div>
                          ) : null}
                        </td>
                      </tr>
                    );
                  })}
                </tbody>
              </table>
            </div>
          </>
        )}
      </Card>
    </div>
  );
}
