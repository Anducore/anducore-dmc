import { useEffect, useState } from "react";
import { api } from "../lib/api";
import { usePreferences } from "../lib/preferences";
import type { DevicesResponse, EnrollmentCodesResponse, User } from "../types";
import { Alert, Card } from "../components/ui";

interface DashboardPageProps {
  user: User;
}

export default function DashboardPage({ user }: DashboardPageProps) {
  const { t } = usePreferences();
  const [deviceCount, setDeviceCount] = useState(0);
  const [onlineCount, setOnlineCount] = useState(0);
  const [pendingCount, setPendingCount] = useState(0);
  const [activeCodeCount, setActiveCodeCount] = useState(0);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState("");

  async function loadData(showLoading = false) {
    if (showLoading) {
      setLoading(true);
    }
    try {
      const [devicesResponse, codesResponse] = await Promise.all([
        api<DevicesResponse>("/devices"),
        api<EnrollmentCodesResponse>("/enrollment-codes"),
      ]);
      const now = Date.now();
      setDeviceCount(devicesResponse.devices.length);
      setOnlineCount(devicesResponse.devices.filter((device) => device.status === "online").length);
      setPendingCount(devicesResponse.devices.filter((device) => device.status === "pending").length);
      setActiveCodeCount(codesResponse.enrollment_codes.filter((code) => !code.revoked_at && code.expires_at > now && code.use_count < code.max_uses).length);
      setError("");
    } catch (cause) {
      setError(cause instanceof Error ? cause.message : t("Não foi possível carregar o painel."));
    } finally {
      setLoading(false);
    }
  }

  useEffect(() => {
    let cancelled = false;
    async function initialLoad() {
      if (!cancelled) {
        await loadData(true);
      }
    }
    void initialLoad();
    const interval = window.setInterval(() => {
      if (!cancelled) {
        void loadData(false);
      }
    }, 5000);
    return () => {
      cancelled = true;
      window.clearInterval(interval);
    };
  }, []);

  return (
    <div className="space-y-6 sm:space-y-8">
      <div>
        <p className="text-sm font-medium uppercase tracking-[0.3em] text-cyan-400">{t("Visão geral")}</p>
        <h1 className="mt-3 text-2xl font-semibold sm:text-3xl">{t("Bem-vindo, {name}", { name: user.display_name })}</h1>
        <p className="mt-2 text-sm text-slate-400 sm:text-base">{t("Resumo do estado atual do servidor. Use o menu lateral para gerenciar cada área.")}</p>
      </div>

      {error ? <Alert variant="error">{error}</Alert> : null}
      {loading ? <Alert variant="info">{t("Carregando dados do servidor...")}</Alert> : null}

      <div className="grid gap-4 md:grid-cols-2 xl:grid-cols-4">
        <Card className="p-5">
          <div className="text-sm text-slate-400">{t("Dispositivos registrados")}</div>
          <div className="mt-2 text-3xl font-semibold">{deviceCount}</div>
        </Card>
        <Card className="p-5">
          <div className="text-sm text-slate-400">{t("Online")}</div>
          <div className="mt-2 text-3xl font-semibold text-emerald-300">{onlineCount}</div>
        </Card>
        <Card className="p-5">
          <div className="text-sm text-slate-400">{t("Aguardando autorização")}</div>
          <div className="mt-2 text-3xl font-semibold text-amber-300">{pendingCount}</div>
        </Card>
        <Card className="p-5">
          <div className="text-sm text-slate-400">{t("Códigos de ativação ativos")}</div>
          <div className="mt-2 text-3xl font-semibold text-cyan-300">{activeCodeCount}</div>
        </Card>
      </div>

      {pendingCount > 0 ? (
        <Alert variant="info">
          {t("Há {count} dispositivo(s) aguardando autorização.", { count: pendingCount })}{" "}
          <a className="font-semibold underline underline-offset-2 hover:text-cyan-200" href="#/dispositivos">
            {t("Abrir gerenciamento de dispositivos")}
          </a>
        </Alert>
      ) : null}

      <div className="grid gap-4 md:grid-cols-3">
        <a href="#/dispositivos" className="block rounded-xl border border-slate-800 bg-slate-900/40 p-5 transition hover:border-slate-600 hover:bg-slate-900">
          <h2 className="font-semibold text-slate-100">{t("Dispositivos")}</h2>
          <p className="mt-2 text-sm text-slate-400">{t("Aprove autorregistros, remova dispositivos e atualize agentes compatíveis.")}</p>
        </a>
        <a href="#/codigos" className="block rounded-xl border border-slate-800 bg-slate-900/40 p-5 transition hover:border-slate-600 hover:bg-slate-900">
          <h2 className="font-semibold text-slate-100">{t("Gerenciamento de códigos")}</h2>
          <p className="mt-2 text-sm text-slate-400">{t("Crie códigos de ativação para enrollment de agentes e gerencie validade e revogação.")}</p>
        </a>
        <a href="#/avancado" className="block rounded-xl border border-slate-800 bg-slate-900/40 p-5 transition hover:border-slate-600 hover:bg-slate-900">
          <h2 className="font-semibold text-slate-100">{t("Avançado")}</h2>
          <p className="mt-2 text-sm text-slate-400">{t("Exporte backups criptografados, verifique integridade e restaure o banco do servidor.")}</p>
        </a>
      </div>
    </div>
  );
}
