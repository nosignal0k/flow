import { type FormEvent, useState } from 'react';
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import { Bot, Pencil, Plus, Trash2, User, UserPlus, Users } from 'lucide-react';
import { useTranslation } from 'react-i18next';
import { api } from '@/api/endpoints';
import { formatApiError } from '@/api/errors';
import { queryKeys } from '@/api/queries';
import type { AuthMeResponse, ProjectDTO, ProjectMemberDTO } from '@/api/types';
import { Alert } from '@/components/ui/Alert';
import { Badge } from '@/components/ui/Badge';
import { Button } from '@/components/ui/Button';
import { ConfirmDialog, Dialog } from '@/components/ui/Dialog';
import { Field, Input, Select, Textarea } from '@/components/ui/Input';

interface ProjectsSectionProps {
  me: AuthMeResponse;
}

export function ProjectsSection({ me }: ProjectsSectionProps) {
  const { t } = useTranslation();
  const queryClient = useQueryClient();
  const isGlobalAdmin = me.account.is_global_admin;

  const [filterTeamId, setFilterTeamId] = useState('');
  const [createOpen, setCreateOpen] = useState(false);
  const [editProject, setEditProject] = useState<ProjectDTO | null>(null);
  const [membersProject, setMembersProject] = useState<ProjectDTO | null>(null);

  const [teamId, setTeamId] = useState('');
  const [name, setName] = useState('');
  const [description, setDescription] = useState('');
  const [adminAccountId, setAdminAccountId] = useState('');
  const [formError, setFormError] = useState<string | null>(null);

  const teamsQuery = useQuery({
    queryKey: queryKeys.teams,
    queryFn: () => api.listTeams(),
  });

  const projectsQuery = useQuery({
    queryKey: queryKeys.projects(filterTeamId || undefined),
    queryFn: () => api.listProjects(filterTeamId || undefined),
  });

  const activeTeamIdForDialog = editProject?.team_id || teamId;
  const dialogTeamMembersQuery = useQuery({
    queryKey: queryKeys.teamMembers(activeTeamIdForDialog),
    queryFn: () => api.listTeamMembers(activeTeamIdForDialog),
    enabled: Boolean(activeTeamIdForDialog) && (createOpen || Boolean(editProject)),
  });

  const createMutation = useMutation({
    mutationFn: ({
      targetTeamId,
      data,
    }: {
      targetTeamId: string;
      data: Parameters<typeof api.createProject>[1];
    }) => api.createProject(targetTeamId, data),
    onSuccess: async () => {
      setCreateOpen(false);
      setFormError(null);
      await queryClient.invalidateQueries({ queryKey: ['projects'] });
      await queryClient.invalidateQueries({ queryKey: queryKeys.teams });
      await queryClient.invalidateQueries({ queryKey: queryKeys.me });
    },
    onError: (err) => setFormError(formatApiError(err, t)),
  });

  const updateMutation = useMutation({
    mutationFn: ({ id, data }: { id: string; data: Parameters<typeof api.updateProject>[1] }) =>
      api.updateProject(id, data),
    onSuccess: async () => {
      setEditProject(null);
      setFormError(null);
      await queryClient.invalidateQueries({ queryKey: ['projects'] });
      await queryClient.invalidateQueries({ queryKey: queryKeys.me });
    },
    onError: (err) => setFormError(formatApiError(err, t)),
  });

  const teams = teamsQuery.data?.teams ?? [];
  const adminTeams = isGlobalAdmin
    ? teams
    : teams.filter((team) => me.admin_team_ids.includes(team.id));

  const allProjects = projectsQuery.data?.projects ?? [];
  const manageableProjects = allProjects.filter(
    (p) =>
      isGlobalAdmin ||
      me.admin_team_ids.includes(p.team_id) ||
      me.admin_project_ids.includes(p.id),
  );

  const canCreateProject = adminTeams.length > 0;
  const canEditAdminOfProject = (project: ProjectDTO) =>
    isGlobalAdmin || me.admin_team_ids.includes(project.team_id);

  function openCreateDialog() {
    const initialTeam = filterTeamId && adminTeams.some((tItem) => tItem.id === filterTeamId)
      ? filterTeamId
      : adminTeams[0]?.id ?? '';
    setTeamId(initialTeam);
    setName('');
    setDescription('');
    setAdminAccountId('');
    setFormError(null);
    setCreateOpen(true);
  }

  function openEditDialog(project: ProjectDTO) {
    setName(project.name);
    setDescription(project.description);
    setAdminAccountId(project.admin_account_id);
    setFormError(null);
    setEditProject(project);
  }

  function handleCreateSubmit(e: FormEvent) {
    e.preventDefault();
    if (!teamId) return;
    setFormError(null);
    createMutation.mutate({
      targetTeamId: teamId,
      data: {
        name: name.trim(),
        description: description.trim() || undefined,
        admin_account_id: adminAccountId || undefined,
      },
    });
  }

  function handleEditSubmit(e: FormEvent) {
    e.preventDefault();
    if (!editProject) return;
    setFormError(null);
    updateMutation.mutate({
      id: editProject.id,
      data: {
        name: name.trim(),
        description: description.trim(),
        ...(canEditAdminOfProject(editProject) && adminAccountId
          ? { admin_account_id: adminAccountId }
          : {}),
      },
    });
  }

  const eligibleHumanAdmins = (dialogTeamMembersQuery.data?.members ?? []).filter(
    (m) => m.kind === 'human' && m.status === 'active',
  );

  return (
    <section className="space-y-4">
      <div className="flex flex-wrap items-start justify-between gap-3">
        <div className="space-y-1">
          <h2 className="text-[16px] font-semibold text-[var(--ink-primary)]">
            {t('admin.projects.title')}
          </h2>
          <p className="text-[13px] text-[var(--ink-secondary)]">
            {t('admin.projects.subtitle')}
          </p>
        </div>

        <div className="flex items-center gap-2">
          <Select
            aria-label={t('admin.projects.selectTeam')}
            value={filterTeamId}
            onChange={(e) => setFilterTeamId(e.target.value)}
            className="h-8 w-[180px] text-[12.5px]"
          >
            <option value="">{t('common.all')}</option>
            {teams.map((team) => (
              <option key={team.id} value={team.id}>
                {team.name}
              </option>
            ))}
          </Select>

          {canCreateProject && (
            <Button variant="primary" size="sm" onClick={openCreateDialog}>
              <Plus className="h-3.5 w-3.5" />
              {t('admin.projects.createButton')}
            </Button>
          )}
        </div>
      </div>

      {projectsQuery.isError && (
        <Alert tone="error">{formatApiError(projectsQuery.error, t)}</Alert>
      )}

      <div className="overflow-x-auto rounded-[var(--radius-md)] border border-[var(--border-default)] bg-[var(--surface-primary)]">
        <table className="w-full border-collapse text-left text-[13px]">
          <thead>
            <tr className="border-b border-[var(--border-subtle)] bg-[var(--surface-subtle)] text-[12px] font-medium text-[var(--ink-secondary)]">
              <th className="px-4 py-2.5">{t('admin.projects.nameLabel')}</th>
              <th className="px-4 py-2.5">{t('admin.projects.teamLabel')}</th>
              <th className="px-4 py-2.5">{t('admin.projects.adminLabel')}</th>
              <th className="px-4 py-2.5">{t('common.members')}</th>
              <th className="px-4 py-2.5 text-right">{t('common.actions')}</th>
            </tr>
          </thead>
          <tbody className="divide-y divide-[var(--border-subtle)]">
            {projectsQuery.isLoading ? (
              <tr>
                <td colSpan={5} className="px-4 py-8 text-center text-[var(--ink-muted)]">
                  {t('app.loading')}
                </td>
              </tr>
            ) : manageableProjects.length === 0 ? (
              <tr>
                <td colSpan={5} className="px-4 py-10 text-center text-[var(--ink-muted)]">
                  {t('admin.projects.empty')}
                </td>
              </tr>
            ) : (
              manageableProjects.map((project) => (
                <tr key={project.id} className="hover:bg-[var(--surface-canvas)]/70">
                  <td className="px-4 py-3">
                    <p className="font-medium text-[var(--ink-primary)]">{project.name}</p>
                    {project.description && (
                      <p className="text-[12px] text-[var(--ink-muted)] line-clamp-1">
                        {project.description}
                      </p>
                    )}
                  </td>
                  <td className="px-4 py-3">
                    <Badge tone="neutral">{project.team_name}</Badge>
                  </td>
                  <td className="px-4 py-3 text-[var(--ink-secondary)]">
                    {project.admin_display_name}
                  </td>
                  <td className="px-4 py-3 tabular-nums text-[var(--ink-secondary)]">
                    {project.member_count}
                  </td>
                  <td className="px-4 py-3">
                    <div className="flex items-center justify-end gap-1.5">
                      <Button
                        variant="secondary"
                        size="sm"
                        onClick={() => setMembersProject(project)}
                      >
                        <Users className="h-3.5 w-3.5" />
                        {t('admin.projects.membersButton')}
                      </Button>
                      <Button
                        variant="ghost"
                        size="sm"
                        onClick={() => openEditDialog(project)}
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

      {/* Create Project Dialog */}
      <Dialog
        open={createOpen}
        onOpenChange={setCreateOpen}
        title={t('admin.projects.createButton')}
      >
        <form onSubmit={handleCreateSubmit} className="space-y-4">
          {formError && <Alert tone="error">{formError}</Alert>}
          <Field label={t('admin.projects.teamLabel')} htmlFor="proj-team" required>
            <Select
              id="proj-team"
              value={teamId}
              onChange={(e) => {
                setTeamId(e.target.value);
                setAdminAccountId('');
              }}
              required
            >
              {adminTeams.map((team) => (
                <option key={team.id} value={team.id}>
                  {team.name}
                </option>
              ))}
            </Select>
          </Field>
          <Field label={t('admin.projects.nameLabel')} htmlFor="proj-name" required>
            <Input
              id="proj-name"
              value={name}
              onChange={(e) => setName(e.target.value)}
              placeholder={t('admin.projects.namePlaceholder')}
              required
            />
          </Field>
          <Field
            label={t('admin.projects.descriptionLabel')}
            htmlFor="proj-desc"
            optionalLabel={t('common.optional')}
          >
            <Textarea
              id="proj-desc"
              value={description}
              onChange={(e) => setDescription(e.target.value)}
              placeholder={t('admin.projects.descriptionPlaceholder')}
            />
          </Field>
          <Field
            label={t('admin.projects.adminLabel')}
            htmlFor="proj-admin"
            optionalLabel={t('common.optional')}
          >
            <Select
              id="proj-admin"
              value={adminAccountId}
              onChange={(e) => setAdminAccountId(e.target.value)}
            >
              <option value="">{t('admin.projects.selectAdmin')}</option>
              {eligibleHumanAdmins.map((member) => (
                <option key={member.account_id} value={member.account_id}>
                  {member.display_name} (@{member.username})
                </option>
              ))}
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

      {/* Edit Project Dialog */}
      <Dialog
        open={Boolean(editProject)}
        onOpenChange={(open) => {
          if (!open) setEditProject(null);
        }}
        title={t('admin.projects.editButton')}
      >
        {editProject && (
          <form onSubmit={handleEditSubmit} className="space-y-4">
            {formError && <Alert tone="error">{formError}</Alert>}
            <Field label={t('admin.projects.nameLabel')} htmlFor="edit-proj-name" required>
              <Input
                id="edit-proj-name"
                value={name}
                onChange={(e) => setName(e.target.value)}
                required
              />
            </Field>
            <Field label={t('admin.projects.descriptionLabel')} htmlFor="edit-proj-desc">
              <Textarea
                id="edit-proj-desc"
                value={description}
                onChange={(e) => setDescription(e.target.value)}
              />
            </Field>
            {canEditAdminOfProject(editProject) && (
              <Field label={t('admin.projects.adminLabel')} htmlFor="edit-proj-admin">
                <Select
                  id="edit-proj-admin"
                  value={adminAccountId}
                  onChange={(e) => setAdminAccountId(e.target.value)}
                >
                  {eligibleHumanAdmins.map((member) => (
                    <option key={member.account_id} value={member.account_id}>
                      {member.display_name} (@{member.username})
                    </option>
                  ))}
                </Select>
              </Field>
            )}
            <div className="flex justify-end gap-2 pt-2">
              <Button variant="secondary" onClick={() => setEditProject(null)}>
                {t('common.cancel')}
              </Button>
              <Button type="submit" variant="primary" loading={updateMutation.isPending}>
                {updateMutation.isPending ? t('common.saving') : t('common.save')}
              </Button>
            </div>
          </form>
        )}
      </Dialog>

      {/* Project Members Dialog */}
      {membersProject && (
        <ProjectMembersDialog
          project={membersProject}
          open={Boolean(membersProject)}
          onOpenChange={(open) => {
            if (!open) setMembersProject(null);
          }}
        />
      )}
    </section>
  );
}

interface ProjectMembersDialogProps {
  project: ProjectDTO;
  open: boolean;
  onOpenChange: (open: boolean) => void;
}

function ProjectMembersDialog({ project, open, onOpenChange }: ProjectMembersDialogProps) {
  const { t } = useTranslation();
  const queryClient = useQueryClient();
  const [selectedAccountId, setSelectedAccountId] = useState('');
  const [actionError, setActionError] = useState<string | null>(null);
  const [removeTarget, setRemoveTarget] = useState<ProjectMemberDTO | null>(null);

  const membersQuery = useQuery({
    queryKey: queryKeys.projectMembers(project.id),
    queryFn: () => api.listProjectMembers(project.id),
    enabled: open,
  });

  // Strictly pull eligible candidates from parent team members
  const parentTeamMembersQuery = useQuery({
    queryKey: queryKeys.teamMembers(project.team_id),
    queryFn: () => api.listTeamMembers(project.team_id),
    enabled: open,
  });

  const addMutation = useMutation({
    mutationFn: (accountId: string) => api.addProjectMember(project.id, accountId),
    onSuccess: async () => {
      setSelectedAccountId('');
      setActionError(null);
      await queryClient.invalidateQueries({ queryKey: queryKeys.projectMembers(project.id) });
      await queryClient.invalidateQueries({ queryKey: ['projects'] });
    },
    onError: (err) => setActionError(formatApiError(err, t)),
  });

  const removeMutation = useMutation({
    mutationFn: (accountId: string) => api.removeProjectMember(project.id, accountId),
    onSuccess: async () => {
      setRemoveTarget(null);
      setActionError(null);
      await queryClient.invalidateQueries({ queryKey: queryKeys.projectMembers(project.id) });
      await queryClient.invalidateQueries({ queryKey: ['projects'] });
    },
    onError: (err) => {
      setRemoveTarget(null);
      setActionError(formatApiError(err, t));
    },
  });

  const members = membersQuery.data?.members ?? [];
  const memberIds = new Set(members.map((m) => m.account_id));
  const candidates = (parentTeamMembersQuery.data?.members ?? []).filter(
    (tm) => tm.status === 'active' && !memberIds.has(tm.account_id),
  );

  return (
    <>
      <Dialog
        open={open}
        onOpenChange={onOpenChange}
        title={t('admin.projects.membersTitle', { project: project.name })}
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
              aria-label={t('admin.projects.selectTeamMember')}
              className="flex-1"
            >
              <option value="">{t('admin.projects.selectTeamMember')}</option>
              {candidates.map((m) => (
                <option key={m.account_id} value={m.account_id}>
                  {m.display_name} (@{m.username}) — {t(`common.${m.kind}`)}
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
              {t('admin.projects.addMember')}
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
                        {member.is_project_admin && (
                          <Badge tone="warning">{t('roles.project_admin')}</Badge>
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
                    disabled={member.is_project_admin}
                    title={
                      member.is_project_admin ? t('admin.projects.adminProtectedHint') : undefined
                    }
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
            ? t('admin.projects.removeMemberConfirm', {
                name: removeTarget.display_name,
                project: project.name,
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
