import { useCallback, useEffect, useState } from "react";
import { api } from "../lib/api";
import { usePreferences } from "../lib/preferences";
import type { UninstallProtectionGlobalResponse } from "../types";
import { Alert } from "./ui";
import UninstallPasswordManager from "./UninstallPasswordManager";

// Seção das configurações do servidor com a senha global de desinstalação.
// A senha global é a chave-mestra: válida em todos os dispositivos protegidos,
// inclusive quando as senhas de grupo ou individuais forem alteradas ou
// esquecidas — deve ser guardada com o mesmo cuidado de uma senha de
// administrador.
export default function GlobalUninstallProtectionSection() {
  const { t } = usePreferences();
  const [data, setData] = useState<UninstallProtectionGlobalResponse | null>(null);
  const [loading, setLoading] = useState(true);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  const [feedback, setFeedback] = useState("");

  const load = useCallback(async () => {
    try {
      const response = await api<UninstallProtectionGlobalResponse>("/uninstall-protection");
      setData(response);
      setError("");
    } catch (cause) {
      setError(cause instanceof Error ? cause.message : t("Não foi possível carregar a proteção de desinstalação."));
    } finally {
      setLoading(false);
    }
  }, [t]);

  useEffect(() => {
    void load();
  }, [load]);

  async function setPassword(password: string) {
    setBusy(true);
    setFeedback("");
    try {
      await api<UninstallProtectionGlobalResponse>("/uninstall-protection/global", { method: "PUT", body: { password } });
      setFeedback(t("Senha global de desinstalação atualizada. Agentes online recebem a nova configuração imediatamente; os demais na próxima conexão."));
      await load();
      return true;
    } catch (cause) {
      setError(cause instanceof Error ? cause.message : t("Não foi possível definir a senha global de desinstalação."));
      return false;
    } finally {
      setBusy(false);
    }
  }

  async function removePassword() {
    setBusy(true);
    setFeedback("");
    try {
      await api<UninstallProtectionGlobalResponse>("/uninstall-protection/global", { method: "DELETE" });
      setFeedback(t("Senha global de desinstalação removida. Grupos e dispositivos com senha própria continuam protegidos."));
      await load();
    } catch (cause) {
      setError(cause instanceof Error ? cause.message : t("Não foi possível remover a senha global de desinstalação."));
    } finally {
      setBusy(false);
    }
  }

  return (
    <section className="py-4">
      <h3 className="text-sm font-medium text-slate-100">{t("Proteção contra desinstalação do agente")}</h3>
      <p className="mt-1 max-w-3xl text-xs leading-5 text-slate-400">
        {t("Quando há senha definida, os agentes exigem senha para serem desinstalados pelos fluxos normais da plataforma — inclusive offline, usando a última configuração recebida. A proteção efetiva de cada dispositivo é a união de três níveis independentes: a senha global definida aqui, as senhas dos grupos de dispositivos e a senha individual de cada dispositivo; qualquer uma válida autoriza a desinstalação. A senha global funciona como chave-mestra e é o caminho de recuperação quando as demais são esquecidas. Também é possível desinstalar remotamente pela página do dispositivo, sem senha, por decisão administrativa. Agentes anteriores a 0.7.0 não recebem a proteção.")}
      </p>
      {error ? <div className="mt-3"><Alert variant="error">{error}</Alert></div> : null}
      {feedback ? <div className="mt-3"><Alert variant="success">{feedback}</Alert></div> : null}
      {loading ? (
        <p className="mt-3 text-sm text-slate-400">{t("Carregando...")}</p>
      ) : data ? (
        <div className="mt-4 max-w-3xl">
          <UninstallPasswordManager view={data.global} busy={busy} onSet={setPassword} onRemove={removePassword} />
        </div>
      ) : null}
    </section>
  );
}
