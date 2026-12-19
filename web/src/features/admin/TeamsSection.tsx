import { type FormEvent, useState } from 'react';
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import { Bot, Pencil, Plus, Trash2, User, UserPlus, Users } from 'lucide-react';
import { useTranslation } from 'react-i18next';
import { api } from '@/api/endpoints';
import { formatApiError } from '@/api/errors';
import { queryKeys } from '@/api/queries';
import type { AuthMeResponse, TeamDTO, TeamMemberDTO } from '@/api/types';
import { Alert } from '@/components/ui/Alert';
import { Badge } from '@/components/ui/Badge';
import { Button } from '@/components/ui/Button';
import { ConfirmDialog, Dialog } from '@/components/ui/Dialog';
import { Field, Input, Select } from '@/components/ui/Input';
import { COMMON_TIMEZONES } from '@/lib/format';

interface TeamsSectionProps {
  me: AuthMeResponse;
}

export function TeamsSection({ me }: TeamsSectionProps) {
  const { t } = useTranslation();
  const queryClient = useQueryClient();
  const isGlobalAdmin = me.account.is_global_admin;

  const [createOpen, setCreateOpen] = useState(false);
  const [editTeam, setEditTeam] = useState<TeamDTO | null>(null);
  const [membersTeam, setMembersTeam] = useState<TeamDTO | null>(null);

  const [name, setName] = useState('');
  const [timezone, setTimezone] = useState('Asia/Shanghai');
  const [adminAccountId, setAdminAccountId] = useState(me.account.id);
  const [formError, setFormError] = useState<string | null>(null);

  const teamsQuery = useQuery({
    queryKey: queryKeys.teams,
    queryFn: () => api.listTeams(),
  });

  const activeHumansQuery = useQuery({
    queryKey: queryKeys.accounts({ kind: 'human', status: 'active' }),
    queryFn: () => api.listAccounts({ kind: 'human', status: 'active' }),
    enabled: isGlobalAdmin && (createOpen || Boolean(editTeam)),
  });

  const createMutation = useMutation({
    mutationFn: api.createTeam,
    onSuccess: async () => {
      setCreateOpen(false);
      setFormError(null);
      await queryClient.invalidateQueries({ queryKey: queryKeys.teams });
      await queryClient.invalidateQueries({ queryKey: queryKeys.me });
    },
    onError: (err) => setFormError(formatApiError(err, t)),
  });

  const updateMutation = useMutation({
    mutationFn: ({ id, data }: { id: string; data: Parameters<typeof api.updateTeam>[1] }) =>
      api.updateTeam(id, data),
    onSuccess: async () => {
      setEditTeam(null);
      setFormError(null);
      await queryClient.invalidateQueries({ queryKey: queryKeys.teams });
      await queryClient.invalidateQueries({ queryKey: queryKeys.me });
    },
    onError: (err) => setFormError(formatApiError(err, t)),
  });

  function openCreateDialog() {
    setName('');
    setTimezone('Asia/Shanghai');
    setAdminAccountId(me.account.id);
    setFormError(null);
    setCreateOpen(true);
  }

  function openEditDialog(team: TeamDTO) {
    setName(team.name);
    setTimezone(team.timezone);
    setAdminAccountId(team.admin_account_id);
    setFormError(null);
    setEditTeam(team);
  }

  function handleCreateSubmit(e: FormEvent) {
    e.preventDefault();
    setFormError(null);
    createMutation.mutate({
      name: name.trim(),
      timezone,
      admin_account_id: adminAccountId || undefined,
    });
  }

  function handleEditSubmit(e: FormEvent) {
    e.preventDefault();
    if (!editTeam) return;
    setFormError(null);
    updateMutation.mutate({
      id: editTeam.id,
      data: {
        name: name.trim(),
        timezone,
        ...(isGlobalAdmin ? { admin_account_id: adminAccountId } : {}),
      },
    });
  }

  const allTeams = teamsQuery.data?.teams ?? [];
  const manageableTeams = isGlobalAdmin
    ? allTeams
    : allTeams.filter((team) => me.admin_team_ids.includes(team.id));

  const humanAccounts = activeHumansQuery.data?.accounts ?? [];
  const tzOptions = COMMON_TIMEZONES.includes(timezone)
    ? COMMON_TIMEZONES
    : [timezone, ...COMMON_TIMEZONES];

  return (
    <section className="space-y-4">
      <div className="flex flex-wrap items-start justify-between gap-3">
        <div className="space-y-1">
          <h2 className="text-[16px] font-semibold text-[var(--ink-primary)]">
            {t('admin.teams.title')}
          </h2>
          <p className="text-[13px] text-[var(--ink-secondary)]">{t('admin.teams.subtitle')}</p>
        </div>
        {isGlobalAdmin && (
          <Button variant="primary" size="sm" onClick={openCreateDialog}>
            <Plus className="h-3.5 w-3.5" />
            {t('admin.teams.createButton')}
          </Button>
        )}
      </div>

      {teamsQuery.isError && <Alert tone="error">{formatApiError(teamsQuery.error, t)}</Alert>}

      <div className="overflow-x-auto rounded-[var(--radius-md)] border border-[var(--border-default)] bg-[var(--surface-primary)]">
        <table className="w-full border-collapse text-left text-[13px]">
          <thead>
            <tr className="border-b border-[var(--border-subtle)] bg-[var(--surface-subtle)] text-[12px] font-medium text-[var(--ink-secondary)]">
              <th className="px-4 py-2.5">{t('admin.teams.nameLabel')}</th>
              <th className="px-4 py-2.5">{t('admin.teams.adminLabel')}</th>
              <th className="px-4 py-2.5">{t('admin.teams.timezoneLabel')}</th>
              <th className="px-4 py-2.5">{t('common.members')}</th>
              <th className="px-4 py-2.5 text-right">{t('common.actions')}</th>
            </tr>
          </thead>
          <tbody className="divide-y divide-[var(--border-subtle)]">
            {teamsQuery.isLoading ? (
              <tr>
                <td colSpan={5} className="px-4 py-8 text-center text-[var(--ink-muted)]">
                  {t('app.loading')}
                </td>
              </tr>
            ) : manageableTeams.length === 0 ? (
              <tr>
                <td colSpan={5} className="px-4 py-10 text-center text-[var(--ink-muted)]">
                  {t('admin.teams.empty')}
                </td>
              </tr>
            ) : (
              manageableTeams.map((team) => (
                <tr key={team.id} className="hover:bg-[var(--surface-canvas)]/70">
                  <td className="px-4 py-3 font-medium text-[var(--ink-primary)]">{team.name}</td>
                  <td className="px-4 py-3 text-[var(--ink-secondary)]">
                    {team.admin_display_name}
                  </td>
                  <td className="px-4 py-3 font-mono-code text-[12px] text-[var(--ink-secondary)]">
                    {team.timezone}
                  </td>
                  <td className="px-4 py-3 tabular-nums text-[var(--ink-secondary)]">
                    {team.member_count}
                  </td>
                  <td className="px-4 py-3">
                    <div className="flex items-center justify-end gap-1.5">
                      <Button
                        variant="secondary"
                        size="sm"
                        onClick={() => setMembersTeam(team)}
                      >
                        <Users className="h-3.5 w-3.5" />
                        {t('admin.teams.membersButton')}
                      </Button>
                      <Button
                        variant="ghost"
                        size="sm"
                        onClick={() => openEditDialog(team)}
                      >
                        <Pencil className="h-3.5 w-3.5" />
                        {t('common.edit')}
                      </Button>
                    </div>
                  </td>
                </tr>
              ))
            )}
          </tbody>
        </table>
      </div>

      {/* Create Team Dialog (Global Admin) */}
      <Dialog
        open={createOpen}
        onOpenChange={setCreateOpen}
        title={t('admin.teams.createButton')}
      >
        <form onSubmit={handleCreateSubmit} className="space-y-4">
          {formError && <Alert tone="error">{formError}</Alert>}
          <Field label={t('admin.teams.nameLabel')} htmlFor="team-name" required>
            <Input
              id="team-name"
              value={name}
              onChange={(e) => setName(e.target.value)}
              placeholder={t('admin.teams.namePlaceholder')}
              autoFocus
              required
            />
          </Field>
          <Field label={t('admin.teams.timezoneLabel')} htmlFor="team-tz" required>
            <Select
              id="team-tz"
              value={timezone}
              onChange={(e) => setTimezone(e.target.value)}
            >
              {tzOptions.map((tz) => (
                <option key={tz} value={tz}>
                  {tz}
                </option>
              ))}
            </Select>
          </Field>
          <Field label={t('admin.teams.adminLabel')} htmlFor="team-admin">
            <Select
              id="team-admin"
              value={adminAccountId}
              onChange={(e) => setAdminAccountId(e.target.value)}
            >
              {humanAccounts.length === 0 ? (
                <option value={me.account.id}>{me.account.display_name}</option>
              ) : (
                humanAccounts.map((acc) => (
                  <option key={acc.id} value={acc.id}>
                    {acc.display_name} (@{acc.username})
                  </option>
                ))
              )}
            </Select>
          </Field>
          <div className="flex justify-end gap-2 pt-2">
            <Button variant="secondary" onClick={() => setCreateOpen(false)}>
              {t('common.cancel')}
            </Button>
            <Button type="submit" variant="primary" loading={createMutation.isPending}>
              {createMutation.isPending ? t('common.creating') : t('common.create')}
            </Button>
          </div>
        </form>
      </Dialog>

      {/* Edit Team Dialog */}
      <Dialog
        open={Boolean(editTeam)}
        onOpenChange={(open) => {
          if (!open) setEditTeam(null);
        }}
        title={t('admin.teams.editButton')}
      >
        <form onSubmit={handleEditSubmit} className="space-y-4">
          {formError && <Alert tone="error">{formError}</Alert>}
          <Field label={t('admin.teams.nameLabel')} htmlFor="edit-team-name" required>
            <Input
              id="edit-team-name"
              value={name}
              onChange={(e) => setName(e.target.value)}
              required
            />
          </Field>
          <Field label={t('admin.teams.timezoneLabel')} htmlFor="edit-team-tz" required>
            <Select
              id="edit-team-tz"
              value={timezone}
              onChange={(e) => setTimezone(e.target.value)}
            >
              {tzOptions.map((tz) => (
                <option key={tz} value={tz}>
                  {tz}
                </option>
              ))}
            </Select>
          </Field>
          {isGlobalAdmin && (
            <Field label={t('admin.teams.adminLabel')} htmlFor="edit-team-admin">
              <Select
                id="edit-team-admin"
                value={adminAccountId}
                onChange={(e) => setAdminAccountId(e.target.value)}
              >
                {humanAccounts.map((acc) => (
                  <option key={acc.id} value={acc.id}>
                    {acc.display_name} (@{acc.username})
                  </option>
                ))}
              </Select>
            </Field>
          )}
          <div className="flex justify-end gap-2 pt-2">
            <Button variant="secondary" onClick={() => setEditTeam(null)}>
              {t('common.cancel')}
            </Button>
            <Button type="submit" variant="primary" loading={updateMutation.isPending}>
              {updateMutation.isPending ? t('common.saving') : t('common.save')}
            </Button>
          </div>
        </form>
      </Dialog>

      {/* Team Members Dialog */}
      {membersTeam && (
        <TeamMembersDialog
          team={membersTeam}
          open={Boolean(membersTeam)}
          onOpenChange={(open) => {
            if (!open) setMembersTeam(null);
          }}
        />
      )}
    </section>
  );
}

interface TeamMembersDialogProps {
  team: TeamDTO;
  open: boolean;
  onOpenChange: (open: boolean) => void;
}

function TeamMembersDialog({ team, open, onOpenChange }: TeamMembersDialogProps) {
  const { t } = useTranslation();
  const queryClient = useQueryClient();
  const [selectedAccountId, setSelectedAccountId] = useState('');
  const [actionError, setActionError] = useState<string | null>(null);
  const [removeTarget, setRemoveTarget] = useState<TeamMemberDTO | null>(null);

  const membersQuery = useQuery({
    queryKey: queryKeys.teamMembers(team.id),
    queryFn: () => api.listTeamMembers(team.id),
    enabled: open,
  });

  const activeAccountsQuery = useQuery({
    queryKey: queryKeys.accounts({ status: 'active' }),
    queryFn: () => api.listAccounts({ status: 'active' }),
    enabled: open,
  });

  const addMutation = useMutation({
    mutationFn: (accountId: string) => api.addTeamMember(team.id, accountId),
    onSuccess: async () => {
      setSelectedAccountId('');
      setActionError(null);
      await queryClient.invalidateQueries({ queryKey: queryKeys.teamMembers(team.id) });
      await queryClient.invalidateQueries({ queryKey: queryKeys.teams });
    },
    onError: (err) => setActionError(formatApiError(err, t)),
  });

  const removeMutation = useMutation({
    mutationFn: (accountId: string) => api.removeTeamMember(team.id, accountId),
    onSuccess: async () => {
      setRemoveTarget(null);
      setActionError(null);
      await queryClient.invalidateQueries({ queryKey: queryKeys.teamMembers(team.id) });
      await queryClient.invalidateQueries({ queryKey: queryKeys.teams });
    },
    onError: (err) => {
      setRemoveTarget(null);
      setActionError(formatApiError(err, t));
    },
  });

  const members = membersQuery.data?.members ?? [];
  const memberIds = new Set(members.map((m) => m.account_id));
  const candidates = (activeAccountsQuery.data?.accounts ?? []).filter(
    (acc) => !memberIds.has(acc.id),
  );

  return (
    <>
      <Dialog
        open={open}
        onOpenChange={onOpenChange}
        title={t('admin.teams.membersTitle', { team: team.name })}
        maxWidthClassName="max-w-xl"
      >
        <div className="space-y-4">
          {actionError && <Alert tone="error">{actionError}</Alert>}

          <form
            onSubmit={(e) => {
              e.preventDefault();
              if (selectedAccountId) {
                addMutation.mutate(selectedAccountId);
              }
            }}
            className="flex flex-col sm:flex-row gap-2"
          >
            <Select
              value={selectedAccountId}
              onChange={(e) => setSelectedAccountId(e.target.value)}
              aria-label={t('admin.teams.selectAccount')}
              className="flex-1"
            >
              <option value="">{t('admin.teams.selectAccount')}</option>
              {candidates.map((acc) => (
                <option key={acc.id} value={acc.id}>
                  {acc.display_name} (@{acc.username}) — {t(`common.${acc.kind}`)}
                </option>
              ))}
            </Select>
            <Button
              type="submit"
              variant="primary"
              disabled={!selectedAccountId}
              loading={addMutation.isPending}
            >
              <UserPlus className="h-3.5 w-3.5" />
              {t('admin.teams.addMember')}
            </Button>
          </form>

          <div className="divide-y divide-[var(--border-subtle)] rounded-[var(--radius-md)] border border-[var(--border-default)]">
            {membersQuery.isLoading ? (
              <p className="p-4 text-center text-[13px] text-[var(--ink-muted)]">
                {t('app.loading')}
              </p>
            ) : members.length === 0 ? (
              <p className="p-4 text-center text-[13px] text-[var(--ink-muted)]">
                {t('common.noData')}
              </p>
            ) : (
              members.map((member) => (
                <div
                  key={member.account_id}
                  className="flex items-center justify-between gap-3 px-3.5 py-2.5"
                >
                  <div className="flex items-center gap-2.5 min-w-0">
                    {member.kind === 'agent' ? (
                      <Bot className="h-4 w-4 shrink-0 text-[var(--accent-brand)]" />
                    ) : (
                      <User className="h-4 w-4 shrink-0 text-[var(--ink-muted)]" />
                    )}
                    <div className="min-w-0">
                      <div className="flex items-center gap-2 flex-wrap">
                        <span className="text-[13.5px] font-medium text-[var(--ink-primary)] truncate">
                          {member.display_name}
                        </span>
                        <Badge tone={member.kind === 'agent' ? 'brand' : 'neutral'}>
                          {t(`common.${member.kind}`)}
                        </Badge>
                        {member.is_team_admin && (
                          <Badge tone="warning">{t('roles.team_admin')}</Badge>
                        )}
                      </div>
                      <p className="font-mono-code text-[12px] text-[var(--ink-muted)] truncate">
                        @{member.username}
                      </p>
                    </div>
                  </div>

                  <Button
                    variant="ghost"
                    size="sm"
                    disabled={member.is_team_admin}
                    title={member.is_team_admin ? t('admin.teams.adminProtectedHint') : undefined}
                    onClick={() => setRemoveTarget(member)}
                    className="text-[var(--status-danger)] hover:bg-[var(--status-danger-subtle)]"
                  >
                    <Trash2 className="h-3.5 w-3.5" />
                    {t('common.remove')}
                  </Button>
                </div>
              ))
            )}
          </div>
        </div>
      </Dialog>

      <ConfirmDialog
        open={Boolean(removeTarget)}
        onOpenChange={(isOpen) => {
          if (!isOpen) setRemoveTarget(null);
        }}
        title={t('common.remove')}
        description={
          removeTarget
            ? t('admin.teams.removeMemberConfirm', {
                name: removeTarget.display_name,
                team: team.name,
              })
            : ''
        }
        confirmLabel={t('common.remove')}
        cancelLabel={t('common.cancel')}
        destructive
        loading={removeMutation.isPending}
        onConfirm={() => {
          if (removeTarget) {
            removeMutation.mutate(removeTarget.account_id);
          }
        }}
      />
    </>
  );
}
