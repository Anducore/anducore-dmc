import UserManagementPanel from "../components/UserManagementPanel";
import { PageHeader } from "../components/ui";
import { usePreferences } from "../lib/preferences";

export default function LocalUsersPage({ currentUserId }: { currentUserId: string }) {
  const { t } = usePreferences();
  return (
    <div className="space-y-5">
      <PageHeader
        title={t("Usuários locais")}
        description={t("Criação e administração de contas locais, papéis, senhas e MFA.")}
      />
      <UserManagementPanel currentUserId={currentUserId} />
    </div>
  );
}
