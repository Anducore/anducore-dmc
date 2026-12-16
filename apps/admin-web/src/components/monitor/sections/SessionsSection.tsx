import { formatTimestamp } from "../../../lib/format";
import { usePreferences } from "../../../lib/preferences";
import { userSessionCollectionStateLabelKey, userSessionDisplayName, userSessionStateLabelKey, userSessionTypeLabel } from "../../../lib/user-sessions";
import type { DeviceDetailResponse, DeviceUserSession } from "../../../types";
import { DataTable, StatusBadge, TableHead, TableRow, Td, Th } from "../../ui";
import { numericValue } from "../model";
import { DetailBlock, EmptyDetail } from "../shared";

function sessionStateTone(state: DeviceUserSession["state"]) {
  return {
    active: "success",
    disconnected: "warning",
    other: "neutral",
    unknown: "neutral",
  }[state ?? "unknown"] as "success" | "warning" | "neutral";
}

export default function SessionsSection({ detail }: { detail: DeviceDetailResponse }) {
  const { t } = usePreferences();
  const device = detail.device;
  const userSessions = detail.user_sessions ?? null;
  const sessions = userSessions?.sessions ?? [];
  const activeSessionCount = sessions.filter((session) => session.state === "active").length;
  const disconnectedSessionCount = sessions.filter((session) => session.state === "disconnected").length;

  return (
    <DetailBlock
      title={t("Usuários e sessões")}
      description={userSessions
        ? t("{active} ativa(s) • {disconnected} desconectada(s)", { active: activeSessionCount, disconnected: disconnectedSessionCount })
        : t("Sessões interativas reportadas pelo agente.")}
      actions={(
        <>
          {userSessions ? <StatusBadge tone={userSessions.collectionState === "ok" ? "success" : userSessions.collectionState === "partial" ? "warning" : "neutral"}>{t(userSessionCollectionStateLabelKey(userSessions.collectionState))}</StatusBadge> : null}
          {userSessions?.timestampMs ? <span className="text-xs text-slate-500">{t("Atualizado em {time}", { time: formatTimestamp(numericValue(userSessions.timestampMs)) })}</span> : null}
        </>
      )}
    >
      <dl className="grid gap-3 text-sm sm:grid-cols-2">
        <div className="rounded-md border border-slate-800 bg-slate-950/45 px-3 py-2.5">
          <dt className="text-xs uppercase tracking-wide text-slate-500">{t("Último usuário conhecido")}</dt>
          <dd className="mt-1 break-words text-slate-200">{userSessions?.lastLoggedInUser || device.last_logged_in_user || "—"}</dd>
        </div>
        <div className="rounded-md border border-slate-800 bg-slate-950/45 px-3 py-2.5">
          <dt className="text-xs uppercase tracking-wide text-slate-500">{t("Sessões desconectadas")}</dt>
          <dd className="mt-1 text-slate-200">
            {userSessions ? (userSessions.supportsDisconnectedSessions ? t("Suportadas neste sistema") : t("Não expostas por este sistema")) : "—"}
          </dd>
        </div>
      </dl>

      <div className="mt-4">
        {!userSessions ? (
          <EmptyDetail>{t("Nenhuma informação de sessão foi reportada ainda.")}</EmptyDetail>
        ) : sessions.length === 0 ? (
          <EmptyDetail>{t("Nenhuma sessão de usuário está ativa ou registrada no retrato atual.")}</EmptyDetail>
        ) : (
          <>
            {userSessions.collectionState !== "ok" ? (
              <p className="mb-3 rounded-lg border border-amber-500/30 bg-amber-500/10 px-3 py-2 text-xs text-amber-200">
                {t("A coleta de sessões está parcial ou indisponível; os dados abaixo podem estar incompletos.")}
              </p>
            ) : null}
            <DataTable minWidth="42rem">
              <TableHead>
                <tr>
                  <Th>{t("Usuário")}</Th>
                  <Th>{t("Sessão")}</Th>
                  <Th>{t("Estado")}</Th>
                  <Th>{t("Tipo")}</Th>
                  <Th>{t("Logon")}</Th>
                </tr>
              </TableHead>
              <tbody className="divide-y divide-slate-800">
                {sessions.map((session, index) => (
                  <TableRow key={`${session.sessionId ?? "session"}-${index}`}>
                    <Td className="break-words font-medium text-slate-100">{userSessionDisplayName(session)}</Td>
                    <Td className="font-mono text-xs text-slate-300">{session.sessionId || "—"}</Td>
                    <Td><StatusBadge tone={sessionStateTone(session.state)}>{t(userSessionStateLabelKey(session.state))}</StatusBadge></Td>
                    <Td className="text-slate-300">{userSessionTypeLabel(session.sessionType) || t("Desconhecido")}</Td>
                    <Td className="whitespace-nowrap text-xs text-slate-400">{numericValue(session.logonTimeMs) > 0 ? formatTimestamp(numericValue(session.logonTimeMs)) : "—"}</Td>
                  </TableRow>
                ))}
              </tbody>
            </DataTable>
          </>
        )}
      </div>
    </DetailBlock>
  );
}
