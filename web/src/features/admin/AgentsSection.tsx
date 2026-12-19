import { type FormEvent, useState } from 'react';
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import { Bot, KeyRound, Pencil, Plus, Power, ShieldOff, Users } from 'lucide-react';
import { useTranslation } from 'react-i18next';
import { useNavigate } from 'react-router-dom';
import { api } from '@/api/endpoints';
import { formatApiError } from '@/api/errors';
import { queryKeys } from '@/api/queries';
import type { AgentDTO, AuthMeResponse } from '@/api/types';
import { Alert } from '@/components/ui/Alert';
import { Badge } from '@/components/ui/Badge';
import { Button } from '@/components/ui/Button';
import { ConfirmDialog, Dialog } from '@/components/ui/Dialog';
import { Field, Input } from '@/components/ui/Input';

interface AgentsSectionProps {
  me: AuthMeResponse;
}

export function AgentsSection({ me }: AgentsSectionProps) {
  const { t } = useTranslation();
  const navigate = useNavigate();
  const queryClient = useQueryClient();

  const canManageTeam = (teamId: string) =>
    me.account.is_global_admin || me.admin_team_ids.includes(teamId);

  const [createOpen, setCreateOpen] = useState(false);
  const [editAgent, setEditAgent] = useState<AgentDTO | null>(null);
  const [teamsAgent, setTeamsAgent] = useState<AgentDTO | null>(null);
  const [toggleStatusTarget, setToggleStatusTarget] = useState<AgentDTO | null>(null);

  const [username, setUsername] = useState('');
  const [displayName, setDisplayName] = useState('');
  const [selectedTeamIds, setSelectedTeamIds] = useState<string[]>([]);
  const [formError, setFormError] = useState<string | null>(null);
  const [createdBanner, setCreatedBanner] = useState<string | null>(null);

  const agentsQuery = useQuery({
    queryKey: queryKeys.agents(true),
    queryFn: () => api.listAgents(true),
  });

  const teamsQuery = useQuery({
    queryKey: queryKeys.teams,
    queryFn: () => api.listTeams(),
  });

  const createMutation = useMutation({
    mutationFn: api.createAgent,
    onSuccess: async () => {
      setCreateOpen(false);
      setUsername('');
      setDisplayName('');
      setSelectedTeamIds([]);
      setFormError(null);
      setCreatedBanner(t('settings.agents.createdSuccess'));
      await queryClient.invalidateQueries({ queryKey: ['agents'] });
      await queryClient.invalidateQueries({ queryKey: queryKeys.teams });
    },
    onError: (err) => setFormError(formatApiError(err, t)),
  });

  const updateMutation = useMutation({
    mutationFn: ({ id, name }: { id: string; name: string }) => api.updateAgent(id, name),
    onSuccess: async () => {
      setEditAgent(null);
      setFormError(null);
      await queryClient.invalidateQueries({ queryKey: ['agents'] });
    },
    onError: (err) => setFormError(formatApiError(err, t)),
  });

  const toggleStatusMutation = useMutation({
    mutationFn: (agent: AgentDTO) =>
      agent.status === 'active' ? api.disableAgent(agent.id) : api.enableAgent(agent.id),
    onSuccess: async () => {
      setToggleStatusTarget(null);
      await queryClient.invalidateQueries({ queryKey: ['agents'] });
      await queryClient.invalidateQueries({ queryKey: ['accounts'] });
    },
  });

  function toggleInitialTeam(id: string) {
    setSelectedTeamIds((prev) =>
      prev.includes(id) ? prev.filter((tId) => tId !== id) : [...prev, id],
    );
  }

  function handleCreateSubmit(e: FormEvent) {
    e.preventDefault();
    setFormError(null);
    createMutation.mutate({
      username: username.trim(),
      display_name: displayName.trim(),
      team_ids: selectedTeamIds.length > 0 ? selectedTeamIds : undefined,
    });
  }

  function handleEditSubmit(e: FormEvent) {
    e.preventDefault();
    if (!editAgent) return;
    setFormError(null);
    updateMutation.mutate({ id: editAgent.id, name: displayName.trim() });
  }

  const agents = agentsQuery.data?.agents ?? [];
  const teams = teamsQuery.data?.teams ?? [];
  const manageableTeams = teams.filter((team) => canManageTeam(team.id));
  const hasNonAdminTeams = teams.some((team) => !canManageTeam(team.id));
  const teamNameMap = new Map(teams.map((team) => [team.id, team.name]));

  // Keep teamsAgent synchronized with latest query data
  const liveTeamsAgent = teamsAgent
    ? agents.find((a) => a.id === teamsAgent.id) ?? teamsAgent
    : null;

  return (
    <section className="space-y-4">
      <div className="flex flex-wrap items-start justify-between gap-3">
        <div className="space-y-1">
          <h2 className="text-[16px] font-semibold text-[var(--ink-primary)]">
            {t('settings.agents.title')}
          </h2>
          <p className="text-[13px] text-[var(--ink-secondary)]">
            {t('settings.agents.subtitle')}
          </p>
        </div>
        <Button
          variant="primary"
          size="sm"
          onClick={() => {
            setUsername('');
            setDisplayName('');
            setSelectedTeamIds([]);
            setFormError(null);
            setCreateOpen(true);
          }}
        >
          <Plus className="h-3.5 w-3.5" />
          {t('settings.agents.createButton')}
        </Button>
      </div>

      {createdBanner && <Alert tone="success">{createdBanner}</Alert>}
      {agentsQuery.isError && <Alert tone="error">{formatApiError(agentsQuery.error, t)}</Alert>}
      {toggleStatusMutation.isError && (
        <Alert tone="error">{formatApiError(toggleStatusMutation.error, t)}</Alert>
      )}

      <div className="overflow-x-auto rounded-[var(--radius-md)] border border-[var(--border-default)] bg-[var(--surface-primary)]">
        <table className="w-full border-collapse text-left text-[13px]">
          <thead>
            <tr className="border-b border-[var(--border-subtle)] bg-[var(--surface-subtle)] text-[12px] font-medium text-[var(--ink-secondary)]">
              <th className="px-4 py-2.5">{t('settings.agents.displayNameLabel')}</th>
              <th className="px-4 py-2.5">{t('settings.agents.teamsLabel')}</th>
              <th className="px-4 py-2.5">{t('common.status')}</th>
              <th className="px-4 py-2.5 text-right">{t('common.actions')}</th>
            </tr>
          </thead>
          <tbody className="divide-y divide-[var(--border-subtle)]">
            {agentsQuery.isLoading ? (
              <tr>
                <td colSpan={4} className="px-4 py-8 text-center text-[var(--ink-muted)]">
                  {t('app.loading')}
                </td>
              </tr>
            ) : agents.length === 0 ? (
              <tr>
                <td colSpan={4} className="px-4 py-10 text-center text-[var(--ink-muted)]">
                  <div className="flex flex-col items-center gap-2">
                    <Bot className="h-5 w-5 opacity-60" aria-hidden="true" />
                    <span>{t('settings.agents.empty')}</span>
                  </div>
                </td>
              </tr>
            ) : (
              agents.map((agent) => (
                <tr key={agent.id} className="hover:bg-[var(--surface-canvas)]/70">
                  <td className="px-4 py-3">
                    <div className="flex items-center gap-2.5">
                      <Bot className="h-4 w-4 shrink-0 text-[var(--accent-brand)]" />
                      <div>
                        <p className="font-medium text-[var(--ink-primary)]">
                          {agent.display_name}
                        </p>
                        <p className="font-mono-code text-[12px] text-[var(--ink-muted)]">
                          @{agent.username}
                        </p>
                      </div>
                    </div>
                  </td>
                  <td className="px-4 py-3">
                    <div className="flex flex-wrap gap-1">
                      {agent.team_ids.length === 0 ? (
                        <span className="text-[12px] text-[var(--ink-muted)]">
                          {t('common.none')}
                        </span>
                      ) : (
                        agent.team_ids.map((teamId) => (
                          <Badge key={teamId} tone="neutral">
                            {teamNameMap.get(teamId) ?? teamId.slice(0, 8)}
                          </Badge>
                        ))
                      )}
                    </div>
                  </td>
                  <td className="px-4 py-3">
                    <Badge tone={agent.status === 'active' ? 'success' : 'danger'}>
                      {t(`common.${agent.status}`)}
                    </Badge>
                  </td>
                  <td className="px-4 py-3">
                    <div className="flex flex-wrap items-center justify-end gap-1.5">
                      <Button
                        variant="secondary"
                        size="sm"
                        onClick={() => navigate(`/settings?tab=tokens&agent=${agent.id}`)}
                      >
                        <KeyRound className="h-3.5 w-3.5" />
                        {t('settings.tabs.tokens')}
                      </Button>
                      <Button
                        variant="secondary"
                        size="sm"
                        onClick={() => setTeamsAgent(agent)}
                      >
                        <Users className="h-3.5 w-3.5" />
                        {t('settings.agents.manageTeams')}
                      </Button>
                      <Button
                        variant="ghost"
                        size="sm"
                        onClick={() => {
                          setDisplayName(agent.display_name);
                          setFormError(null);
                          setEditAgent(agent);
                        }}
                      >
                        <Pencil className="h-3.5 w-3.5" />
                        {t('common.edit')}
                      </Button>
                      {agent.status === 'active' ? (
                        <Button
                          variant="danger-subtle"
                          size="sm"
                          onClick={() => setToggleStatusTarget(agent)}
                        >
                          <ShieldOff className="h-3.5 w-3.5" />
                          {t('settings.agents.disableButton')}
                        </Button>
                      ) : (
                        <Button
                          variant="secondary"
                          size="sm"
                          onClick={() => setToggleStatusTarget(agent)}
                        >
                          <Power className="h-3.5 w-3.5" />
                          {t('common.enable')}
                        </Button>
                      )}
                    </div>
                  </td>
                </tr>
              ))
            )}
          </tbody>
        </table>
      </div>

      {/* Create Agent Dialog */}
      <Dialog
        open={createOpen}
        onOpenChange={setCreateOpen}
        title={t('settings.agents.createButton')}
      >
        <form onSubmit={handleCreateSubmit} className="space-y-4">
          {formError && <Alert tone="error">{formError}</Alert>}
          <Field label={t('settings.agents.usernameLabel')} htmlFor="agent-username" required>
            <Input
              id="agent-username"
              value={username}
              onChange={(e) => setUsername(e.target.value)}
              placeholder={t('settings.agents.usernamePlaceholder')}
              autoFocus
              required
            />
          </Field>
          <Field
            label={t('settings.agents.displayNameLabel')}
            htmlFor="agent-display-name"
            required
          >
            <Input
              id="agent-display-name"
              value={displayName}
              onChange={(e) => setDisplayName(e.target.value)}
              placeholder={t('settings.agents.displayNamePlaceholder')}
              required
            />
          </Field>

          {teams.length > 0 && (
            <div className="space-y-2">
              <p className="text-[13px] font-medium text-[var(--ink-primary)]">
                {t('settings.agents.teamsLabel')}
              </p>
              {manageableTeams.length > 0 ? (
                <div className="space-y-1.5 rounded-[var(--radius-md)] border border-[var(--border-default)] p-2.5 max-h-40 overflow-y-auto">
                  {manageableTeams.map((team) => (
                    <label
                      key={team.id}
                      className="flex items-center gap-2.5 text-[13px] text-[var(--ink-primary)] cursor-pointer py-0.5"
                    >
                      <input
                        type="checkbox"
                        checked={selectedTeamIds.includes(team.id)}
                        onChange={() => toggleInitialTeam(team.id)}
                        className="rounded border-[var(--border-strong)]"
                      />
                      <span>{team.name}</span>
                    </label>
                  ))}
                </div>
              ) : null}
              {hasNonAdminTeams && (
                <p className="text-[12px] text-[var(--ink-muted)]">
                  {t('settings.agents.teamAdminOnlyHint')}
                </p>
              )}
            </div>
          )}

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

      {/* Edit Agent Dialog */}
      <Dialog
        open={Boolean(editAgent)}
        onOpenChange={(open) => {
          if (!open) setEditAgent(null);
        }}
        title={t('settings.agents.editButton')}
      >
        <form onSubmit={handleEditSubmit} className="space-y-4">
          {formError && <Alert tone="error">{formError}</Alert>}
          <Field
            label={t('settings.agents.displayNameLabel')}
            htmlFor="edit-agent-name"
            required
          >
            <Input
              id="edit-agent-name"
              value={displayName}
              onChange={(e) => setDisplayName(e.target.value)}
              required
            />
          </Field>
          <div className="flex justify-end gap-2 pt-2">
            <Button variant="secondary" onClick={() => setEditAgent(null)}>
              {t('common.cancel')}
            </Button>
            <Button type="submit" variant="primary" loading={updateMutation.isPending}>
              {updateMutation.isPending ? t('common.saving') : t('common.save')}
            </Button>
          </div>
        </form>
      </Dialog>

      {/* Agent Teams Dialog */}
      {liveTeamsAgent && (
        <AgentTeamsDialog
          me={me}
          agent={liveTeamsAgent}
          teams={teams}
          open={Boolean(liveTeamsAgent)}
          onOpenChange={(open) => {
            if (!open) setTeamsAgent(null);
          }}
        />
      )}

      {/* Disable / Enable Confirmation */}
      <ConfirmDialog
        open={Boolean(toggleStatusTarget)}
        onOpenChange={(open) => {
          if (!open) setToggleStatusTarget(null);
        }}
        title={
          toggleStatusTarget?.status === 'active'
            ? t('settings.agents.disableButton')
            : t('common.enable')
        }
        description={
          toggleStatusTarget
            ? toggleStatusTarget.status === 'active'
              ? t('settings.agents.disableConfirm', { name: toggleStatusTarget.display_name })
              : t('admin.accounts.enableConfirm', { name: toggleStatusTarget.display_name })
            : ''
        }
        confirmLabel={
          toggleStatusTarget?.status === 'active'
            ? t('settings.agents.disableButton')
            : t('common.enable')
        }
        cancelLabel={t('common.cancel')}
        destructive={toggleStatusTarget?.status === 'active'}
        loading={toggleStatusMutation.isPending}
        onConfirm={() => {
          if (toggleStatusTarget) {
            toggleStatusMutation.mutate(toggleStatusTarget);
          }
        }}
      />
    </section>
  );
}

interface AgentTeamsDialogProps {
  me: AuthMeResponse;
  agent: AgentDTO;
  teams: Array<{ id: string; name: string; timezone: string }>;
  open: boolean;
  onOpenChange: (open: boolean) => void;
}

function AgentTeamsDialog({ me, agent, teams, open, onOpenChange }: AgentTeamsDialogProps) {
  const { t } = useTranslation();
  const queryClient = useQueryClient();
  const [errorMsg, setErrorMsg] = useState<string | null>(null);
  const [pendingTeamId, setPendingTeamId] = useState<string | null>(null);

  const canManageTeam = (teamId: string) =>
    me.account.is_global_admin || me.admin_team_ids.includes(teamId);
  const hasReadOnlyTeams = teams.some((team) => !canManageTeam(team.id));

  const addMutation = useMutation({
    mutationFn: (teamId: string) => api.addTeamMember(teamId, agent.id),
    onMutate: (teamId) => {
      setPendingTeamId(teamId);
      setErrorMsg(null);
    },
    onSuccess: async () => {
      await queryClient.invalidateQueries({ queryKey: ['agents'] });
      await queryClient.invalidateQueries({ queryKey: queryKeys.teams });
    },
    onError: (err) => setErrorMsg(formatApiError(err, t)),
    onSettled: () => setPendingTeamId(null),
  });

  const removeMutation = useMutation({
    mutationFn: (teamId: string) => api.removeTeamMember(teamId, agent.id),
    onMutate: (teamId) => {
      setPendingTeamId(teamId);
      setErrorMsg(null);
    },
    onSuccess: async () => {
      await queryClient.invalidateQueries({ queryKey: ['agents'] });
      await queryClient.invalidateQueries({ queryKey: queryKeys.teams });
    },
    onError: (err) => setErrorMsg(formatApiError(err, t)),
    onSettled: () => setPendingTeamId(null),
  });

  const memberTeamIds = new Set(agent.team_ids);

  return (
    <Dialog
      open={open}
      onOpenChange={onOpenChange}
      title={`${agent.display_name} — ${t('settings.agents.teamsLabel')}`}
    >
      <div className="space-y-4">
        {errorMsg && <Alert tone="error">{errorMsg}</Alert>}
        {hasReadOnlyTeams && <Alert tone="info">{t('settings.agents.teamAdminOnlyHint')}</Alert>}

        {teams.length === 0 ? (
          <p className="text-[13px] text-[var(--ink-muted)]">{t('admin.teams.empty')}</p>
        ) : (
          <div className="divide-y divide-[var(--border-subtle)] rounded-[var(--radius-md)] border border-[var(--border-default)]">
            {teams.map((team) => {
              const inTeam = memberTeamIds.has(team.id);
              const busy = pendingTeamId === team.id;
              const editable = canManageTeam(team.id);
              return (
                <div
                  key={team.id}
                  className="flex items-center justify-between gap-3 px-3.5 py-2.5"
                >
                  <div className="min-w-0">
                    <p className="text-[13.5px] font-medium text-[var(--ink-primary)] truncate">
                      {team.name}
                    </p>
                    <p className="font-mono-code text-[11.5px] text-[var(--ink-muted)]">
                      {team.timezone}
                    </p>
                  </div>
                  {!editable ? (
                    <Badge tone={inTeam ? 'success' : 'neutral'}>
                      {inTeam
                        ? t('settings.agents.memberBadge')
                        : t('settings.agents.notInTeamBadge')}
                    </Badge>
                  ) : inTeam ? (
                    <Button
                      variant="danger-subtle"
                      size="sm"
                      loading={busy}
                      onClick={() => removeMutation.mutate(team.id)}
                    >
                      {t('settings.agents.removeFromTeam')}
                    </Button>
                  ) : (
                    <Button
                      variant="secondary"
                      size="sm"
                      loading={busy}
                      onClick={() => addMutation.mutate(team.id)}
                    >
                      {t('settings.agents.addToTeam')}
                    </Button>
                  )}
                </div>
              );
            })}
          </div>
        )}
      </div>
    </Dialog>
  );
}
