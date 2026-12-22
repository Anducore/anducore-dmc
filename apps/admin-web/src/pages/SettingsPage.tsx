import ProfileSettingsPanel from "../components/ProfileSettingsPanel";
import UserManagementPanel from "../components/UserManagementPanel";
import UserPreferencesSettings from "../components/settings/UserPreferencesSettings";
import ServerGeneralSettingsPanel from "../components/settings/ServerGeneralSettingsPanel";
import ServerUpdatesPanel from "../components/settings/ServerUpdatesPanel";
import { Icon, type IconName } from "../components/icons";
import { Alert, PageHeader } from "../components/ui";
import { usePreferences } from "../lib/preferences";

export type SettingsSection = "preferences" | "account" | "users" | "server" | "updates";

export const settingsSectionPaths: Record<SettingsSection, string> = {
  preferences: "preferencias",
  account: "conta",
  users: "usuarios",
  server: "servidor",
  updates: "atualizacoes",
};

export function settingsSectionFromPath(path: string): SettingsSection | undefined {
  return (Object.entries(settingsSectionPaths) as [SettingsSection, string][]).find(([, value]) => value === path)?.[0];
}

interface SettingsArea {
  section: SettingsSection;
  title: string;
  description: string;
  icon: IconName;
  adminOnly: boolean;
}

function SettingsAreaCard({ area }: { area: SettingsArea }) {
  return (
    <a
      href={`#/configuracoes/${settingsSectionPaths[area.section]}`}
      className="group flex min-h-32 flex-col rounded-lg border border-slate-800 bg-slate-900/70 p-4 transition hover:border-cyan-500/45 hover:bg-slate-900 focus:outline-none focus:ring-2 focus:ring-cyan-300/60"
    >
      <div className="flex items-start justify-between gap-3">
        <span className="flex h-10 w-10 shrink-0 items-center justify-center rounded-md border border-cyan-400/25 bg-cyan-400/10 text-cyan-300">
          <Icon name={area.icon} size={19} />
        </span>
        <Icon name="chevron-right" size={16} className="mt-1 text-slate-600 transition group-hover:translate-x-0.5 group-hover:text-cyan-300" />
      </div>
      <span className="mt-4 block text-sm font-semibold text-slate-100">{area.title}</span>
      <span className="mt-1 block text-xs leading-5 text-slate-400">{area.description}</span>
    </a>
  );
}

function BackToSettingsButton() {
  const { t } = usePreferences();
  return (
    <a
      href="#/configuracoes"
      className="inline-flex min-h-10 w-fit items-center gap-1.5 rounded-md border border-slate-700 bg-slate-900 px-3 py-2 text-xs font-medium text-slate-200 transition hover:border-slate-500 hover:bg-slate-800 focus:outline-none focus:ring-2 focus:ring-cyan-300/60"
    >
      <Icon name="chevron-left" size={15} />
      {t("Voltar para configurações")}
    </a>
  );
}

function isAdminOnlySection(section: SettingsSection) {
  return section === "users" || section === "server" || section === "updates";
}

export default function SettingsPage({ isAdmin, currentUserId, section }: { isAdmin: boolean; currentUserId: string; section?: SettingsSection }) {
  const { t } = usePreferences();

  if (!section) {
    const areas: SettingsArea[] = [
      {
        section: "preferences",
        title: t("Preferências do usuário"),
        description: t("Idioma e tema da interface administrativa."),
        icon: "settings",
        adminOnly: false,
      },
      {
        section: "account",
        title: t("Conta local"),
        description: t("Dados do perfil e alteração de senha do usuário logado."),
        icon: "user",
        adminOnly: false,
      },
      {
        section: "users",
        title: t("Usuários locais"),
        description: t("Criação e administração de contas locais, papéis, senhas e MFA."),
        icon: "groups",
        adminOnly: true,
      },
      {
        section: "server",
        title: t("Configurações do servidor"),
        description: t("Consentimento local, proteção contra desinstalação e operação do serviço."),
        icon: "server",
        adminOnly: true,
      },
      {
        section: "updates",
        title: t("Atualizações"),
        description: t("Atualização automática de agentes e novas versões do servidor."),
        icon: "activity",
        adminOnly: true,
      },
    ];

    return (
      <div className="space-y-5">
        <PageHeader
          title={t("Configurações")}
          description={t("Escolha uma área de configuração para ver somente as opções relacionadas.")}
        />
        <div className="grid gap-3 sm:grid-cols-2 xl:grid-cols-3">
          {areas.filter((area) => !area.adminOnly || isAdmin).map((area) => <SettingsAreaCard key={area.section} area={area} />)}
        </div>
      </div>
    );
  }

  let content;
  if (!isAdmin && isAdminOnlySection(section)) {
    content = <Alert variant="error">{t("Esta área de configuração está disponível somente para administradores.")}</Alert>;
  } else if (section === "preferences") {
    content = <UserPreferencesSettings />;
  } else if (section === "account") {
    content = <ProfileSettingsPanel />;
  } else if (section === "users") {
    content = <UserManagementPanel currentUserId={currentUserId} />;
  } else if (section === "server") {
    content = <ServerGeneralSettingsPanel />;
  } else {
    content = <ServerUpdatesPanel />;
  }

  return (
    <div className="space-y-5">
      <BackToSettingsButton />
      {content}
    </div>
  );
}
