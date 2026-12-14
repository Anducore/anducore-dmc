import { useEffect, useState } from "react";
import { api } from "../lib/api";
import { usePreferences } from "../lib/preferences";
import type { EnrollmentCode, EnrollmentCodeResponse, EnrollmentCodesResponse, RevealedEnrollmentCodeResponse } from "../types";
import { Alert, Button, ConfirmDialog, DataTable, EmptyState, PageHeader, Panel, PrimaryButton, PromptDialog, StatusBadge, TableHead, TableRow, Td, TextField, Th } from "../components/ui";
import { formatTimestamp } from "../lib/format";

type EnrollmentCodeStatusFilter = "active" | "all" | "expired" | "revoked" | "exhausted";

type EnrollmentCodeDialogState =
  | { type: "extend"; code: EnrollmentCode }
  | { type: "revoke"; code: EnrollmentCode }
  | { type: "reveal"; code: EnrollmentCode }
  | { type: "revealed"; code: EnrollmentCode; plaintext: string };

function enrollmentCodeStatus(code: EnrollmentCode, t: (message: string) => string) {
  if (code.revoked_at) {
    return { key: "revoked", label: t("Revogado"), tone: "error" as const };
  }
  if (code.expires_at <= Date.now()) {
    return { key: "expired", label: t("Expirado"), tone: "neutral" as const };
  }
  if (code.use_count >= code.max_uses) {
    return { key: "exhausted", label: t("Esgotado"), tone: "warning" as const };
  }
  return { key: "active", label: t("Ativo"), tone: "success" as const };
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
  const [dialogState, setDialogState] = useState<EnrollmentCodeDialogState | null>(null);
  const [stepUpPassword, setStepUpPassword] = useState("");
  const [stepUpTOTP, setStepUpTOTP] = useState("");
  const [revealingCode, setRevealingCode] = useState(false);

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
      setNotice(t("Código criado para {uses} uso(s). Códigos novos podem ser exibidos novamente somente por administrador com senha e MFA.", { uses }));
      await loadData(false);
    } catch (cause) {
      setError(cause instanceof Error ? cause.message : t("Não foi possível criar o código de ativação."));
    } finally {
      setCreatingCode(false);
    }
  }

  function validateExtensionMinutes(value: string) {
    const minutes = Number(value);
    return Number.isInteger(minutes) && minutes >= 5 && minutes <= 10080 ? "" : t("Informe uma validade entre 5 e 10080 minutos.");
  }

  function extendEnrollmentCode(code: EnrollmentCode) {
    setDialogState({ type: "extend", code });
  }

  async function performExtendEnrollmentCode(code: EnrollmentCode, minutes: number) {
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

  function revealEnrollmentCode(code: EnrollmentCode) {
    setStepUpPassword("");
    setStepUpTOTP("");
    setDialogState({ type: "reveal", code });
  }

  async function performRevealEnrollmentCode(code: EnrollmentCode) {
    setRevealingCode(true);
    setError("");
    try {
      const response = await api<RevealedEnrollmentCodeResponse>(`/enrollment-codes/${code.id}/reveal`, {
        method: "POST",
        body: { current_password: stepUpPassword, totp_code: stepUpTOTP.trim() },
      });
      setDialogState({ type: "revealed", code, plaintext: response.code });
    } catch (cause) {
      setError(cause instanceof Error ? cause.message : t("Não foi possível exibir o código de ativação."));
      setDialogState(null);
    } finally {
      setRevealingCode(false);
      setStepUpPassword("");
      setStepUpTOTP("");
    }
  }

  function revokeEnrollmentCode(code: EnrollmentCode) {
    setDialogState({ type: "revoke", code });
  }

  async function performRevokeEnrollmentCode(code: EnrollmentCode) {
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
    <div className="space-y-5">
      <PageHeader
        title={t("Códigos de ativação")}
        description={t("Crie e gerencie os códigos usados no autorregistro de agentes.")}
      />

      {error ? <Alert variant="error">{error}</Alert> : null}
      {notice ? <Alert variant="success">{notice}</Alert> : null}
      {loading ? <Alert variant="info">{t("Carregando códigos...")}</Alert> : null}

      <Panel
        title={t("Gerar código de ativação")}
        description={t("Use o código no instalador ou no comando de enrollment do agente. Para implantação em massa, gere um código reutilizável e distribua-o com o script/GPO.")}
      >
        <form className="grid gap-4 md:grid-cols-[1fr_11rem_10rem_auto] md:items-end" onSubmit={createEnrollmentCode}>
          <TextField label={t("Identificação do código")} value={label} onChange={(event) => setLabel(event.target.value)} maxLength={120} />
          <TextField label={t("Validade (minutos)")} type="number" min={5} max={10080} inputMode="numeric" value={expiresInMinutes} onChange={(event) => setExpiresInMinutes(event.target.value)} hint={t("60 = 1h; 10080 = 7 dias")} />
          <TextField label={t("Número de usos")} type="number" min={1} max={10000} inputMode="numeric" value={maxUses} onChange={(event) => setMaxUses(event.target.value)} hint={t("1 a 10000")} />
          <PrimaryButton loading={creatingCode} className="md:w-56" type="submit">{t("Gerar código")}</PrimaryButton>
        </form>
        {enrollmentCode ? (
          <div className="mt-5 rounded-md border border-cyan-500/30 bg-cyan-500/10 p-4">
            <div className="text-xs font-medium uppercase tracking-wide text-cyan-200">{t("Código de ativação")}</div>
            <code className="mt-2 block break-all rounded border border-slate-800 bg-slate-950 px-3 py-2 font-mono text-lg tracking-wider text-cyan-200">{enrollmentCode.code}</code>
            <p className="mt-3 text-sm text-slate-300">{t("Expira em {expires} e pode ser usado em até {max} dispositivo(s).", { expires: formatTimestamp(enrollmentCode.expires_at), max: enrollmentCode.max_uses })}</p>
            <p className="mt-2 font-mono text-xs text-slate-400">
              {t("Exemplo manual:")} dmc-agent.exe enroll --server-url http://SERVIDOR:8080 --code {enrollmentCode.code} --allow-insecure-http
            </p>
          </div>
        ) : null}
      </Panel>

      <Panel
        title={t("Códigos criados")}
        description={t("Códigos novos têm uma cópia cifrada para exibição controlada por administrador com senha e MFA; códigos antigos permanecem irrecuperáveis. Revogue códigos não utilizados ou estenda a validade dos que ainda serão distribuídos.")}
        flush
        actions={
          <select
            aria-label={t("Exibir códigos")}
            className="rounded-md border border-slate-700 bg-slate-950 px-2.5 py-1.5 text-xs text-slate-100 outline-none transition focus:border-cyan-400 focus:ring-2 focus:ring-cyan-400/20"
            value={statusFilter}
            onChange={(event) => setStatusFilter(event.target.value as EnrollmentCodeStatusFilter)}
          >
            <option value="active">{t("Ativos")}</option>
            <option value="all">{t("Todos")}</option>
            <option value="expired">{t("Expirados")}</option>
            <option value="revoked">{t("Revogados")}</option>
            <option value="exhausted">{t("Esgotados")}</option>
          </select>
        }
      >
        {enrollmentCodes.length === 0 ? (
          <EmptyState title={t("Nenhum código de ativação criado.")} />
        ) : filteredEnrollmentCodes.length === 0 ? (
          <EmptyState title={t("Nenhum código encontrado para o filtro selecionado.")} />
        ) : (
          <>
            <div className="divide-y divide-slate-800 md:hidden">
              {filteredEnrollmentCodes.map((code) => {
                const status = enrollmentCodeStatus(code, t);
                return (
                  <article key={code.id} className="space-y-3 px-4 py-3.5">
                    <div className="flex items-start justify-between gap-3">
                      <div className="min-w-0">
                        <h3 className="truncate text-sm font-medium text-slate-100">{code.label || t("Sem identificação")}</h3>
                        <p className="mt-0.5 text-[11px] text-slate-500">{t("Criado em {created}", { created: formatTimestamp(code.created_at) })}</p>
                      </div>
                      <StatusBadge tone={status.tone}>{status.label}</StatusBadge>
                    </div>
                    <dl className="grid gap-1.5 text-xs">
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
                      <div className="flex flex-wrap gap-1.5">
                        {code.revealable && status.key === "active" ? (
                          <Button size="sm" variant="secondary" disabled={actionCodeID === code.id || revealingCode} onClick={() => revealEnrollmentCode(code)}>
                            {t("Exibir código")}
                          </Button>
                        ) : null}
                        <Button size="sm" variant="secondary" disabled={actionCodeID === code.id || revealingCode} onClick={() => void extendEnrollmentCode(code)}>
                          {t("Estender validade")}
                        </Button>
                        <Button size="sm" variant="ghost" className="text-red-300 hover:text-red-200" disabled={actionCodeID === code.id} onClick={() => void revokeEnrollmentCode(code)}>
                          {t("Revogar")}
                        </Button>
                      </div>
                    ) : null}
                  </article>
                );
              })}
            </div>
            <div className="hidden md:block">
              <DataTable minWidth="46rem">
                <TableHead>
                  <tr>
                    <Th>{t("Identificação")}</Th>
                    <Th>{t("Status")}</Th>
                    <Th>{t("Usos")}</Th>
                    <Th>{t("Expira em")}</Th>
                    <Th>{t("Criado em")}</Th>
                    <Th className="text-right">{t("Ações")}</Th>
                  </tr>
                </TableHead>
                <tbody className="divide-y divide-slate-800">
                  {filteredEnrollmentCodes.map((code) => {
                    const status = enrollmentCodeStatus(code, t);
                    return (
                      <TableRow key={code.id}>
                        <Td className="font-medium text-slate-100">{code.label || t("Sem identificação")}</Td>
                        <Td>
                          <StatusBadge tone={status.tone}>{status.label}</StatusBadge>
                        </Td>
                        <Td className="tabular-nums text-slate-300">{t("{used} de {max}", { used: code.use_count, max: code.max_uses })}</Td>
                        <Td className="whitespace-nowrap text-xs text-slate-400">{formatTimestamp(code.expires_at)}</Td>
                        <Td className="whitespace-nowrap text-xs text-slate-400">{formatTimestamp(code.created_at)}</Td>
                        <Td>
                          {!code.revoked_at ? (
                            <div className="flex justify-end gap-1.5">
                              {code.revealable && status.key === "active" ? (
                                <Button size="sm" variant="secondary" disabled={actionCodeID === code.id || revealingCode} onClick={() => revealEnrollmentCode(code)}>
                                  {t("Exibir")}
                                </Button>
                              ) : null}
                              <Button size="sm" variant="secondary" disabled={actionCodeID === code.id || revealingCode} onClick={() => void extendEnrollmentCode(code)}>
                                {t("Estender")}
                              </Button>
                              <Button size="sm" variant="ghost" className="text-red-300 hover:text-red-200" disabled={actionCodeID === code.id} onClick={() => void revokeEnrollmentCode(code)}>
                                {t("Revogar")}
                              </Button>
                            </div>
                          ) : null}
                        </Td>
                      </TableRow>
                    );
                  })}
                </tbody>
              </DataTable>
            </div>
          </>
        )}
      </Panel>

      {dialogState?.type === "reveal" ? (
        <ConfirmDialog
          title={t("Exibir código de ativação")}
          description={t("Confirme sua senha atual e o código MFA para exibir o código{label}. Esta ação será auditada.", { label: dialogState.code.label ? ` "${dialogState.code.label}"` : "" })}
          confirmLabel={t("Exibir código")}
          busy={revealingCode}
          onConfirm={() => void performRevealEnrollmentCode(dialogState.code)}
          onCancel={() => setDialogState(null)}
        >
          <div className="mt-4 space-y-3">
            <TextField label={t("Senha atual")} type="password" value={stepUpPassword} data-autofocus="true" autoComplete="current-password" onChange={(event) => setStepUpPassword(event.target.value)} />
            <TextField label={t("Código MFA")} value={stepUpTOTP} inputMode="numeric" autoComplete="one-time-code" onChange={(event) => setStepUpTOTP(event.target.value)} />
          </div>
        </ConfirmDialog>
      ) : null}
      {dialogState?.type === "revealed" ? (
        <ConfirmDialog
          title={t("Código de ativação")}
          description={t("Este código permanece visível apenas neste diálogo. Copie-o agora e feche a tela; a exibição foi auditada.")}
          confirmLabel={t("Fechar")}
          cancelLabel={t("Fechar")}
          onConfirm={() => setDialogState(null)}
          onCancel={() => setDialogState(null)}
        >
          <code className="mt-4 block break-all rounded border border-cyan-500/30 bg-slate-950 px-3 py-2 font-mono text-lg tracking-wider text-cyan-200">{dialogState.plaintext}</code>
          <div className="mt-3 flex justify-end">
            <Button type="button" size="sm" variant="secondary" onClick={() => void navigator.clipboard?.writeText(dialogState.plaintext)}>
              {t("Copiar código")}
            </Button>
          </div>
        </ConfirmDialog>
      ) : null}
      {dialogState?.type === "extend" ? (
        <PromptDialog
          title={t("Estender validade")}
          label={t("Nova validade em minutos a partir de agora")}
          hint={t("Use um valor entre 5 e 10080 minutos.")}
          initialValue="60"
          inputType="number"
          min={5}
          max={10080}
          confirmLabel={t("Estender")}
          validate={validateExtensionMinutes}
          onSubmit={(value) => {
            const code = dialogState.code;
            setDialogState(null);
            void performExtendEnrollmentCode(code, Number(value));
          }}
          onCancel={() => setDialogState(null)}
        />
      ) : null}
      {dialogState?.type === "revoke" ? (
        <ConfirmDialog
          title={t("Revogar código de ativação")}
          description={t("Revogar o código de ativação{label}? Ele não poderá mais ser usado em novos registros.", { label: dialogState.code.label ? ` "${dialogState.code.label}"` : "" })}
          confirmLabel={t("Revogar")}
          destructive
          onConfirm={() => {
            const code = dialogState.code;
            setDialogState(null);
            void performRevokeEnrollmentCode(code);
          }}
          onCancel={() => setDialogState(null)}
        />
      ) : null}
    </div>
  );
}
