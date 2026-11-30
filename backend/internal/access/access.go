// Package access decides what a person may do in the Hub. It is pure (no
// database): the handler loads the facts once per request and asks here.
package access

// Role permissions: company-wide, ticked per role in Equipe → Cargos.
const (
	RegisterApps  = "register_apps"
	EditAnyApp    = "edit_any_app"
	RestoreAnyApp = "restore_any_app"
	SeeTechAnyApp = "see_tech_any_app"
	SeeAllRuns    = "see_all_runs"
	SeeAllApps    = "see_all_apps"
	ManagePeople  = "manage_people"
	ManageAreas   = "manage_areas"
	ManageRoles   = "manage_roles"
	ManageServer  = "manage_server"
	ShareExternal = "share_external"
	// Governança (ADR 046): approve as TI, and hold an MCP key when the
	// company limits it.
	ApproveIT = "approve_it"
	UseMCP    = "use_mcp"
)

var RolePerms = []string{RegisterApps, EditAnyApp, RestoreAnyApp, SeeTechAnyApp, SeeAllRuns, SeeAllApps, ManagePeople, ManageAreas, ManageRoles, ManageServer, ShareExternal, ApproveIT, UseMCP}

// Extra accesses an area leader gives to one person, per app or for the whole area.
const (
	GrantEdit    = "edit"
	GrantRestore = "restore"
	GrantTech    = "tech"
	GrantRuns    = "runs"
)

var Grants = []string{GrantEdit, GrantRestore, GrantTech, GrantRuns}

// ArtifactGrants are the per-artifact extra accesses (artifacts have no runs
// and no technical part of their own).
var ArtifactGrants = []string{GrantEdit, GrantRestore}

type Person struct {
	ID         int64
	Perms      map[string]bool
	Leads      map[int64]bool // area ids
	Member     map[int64]bool // area ids
	ViewerApps map[int64]bool // restricted apps that list the person or one of their areas
	AppGrants  map[int64]map[string]bool
	AreaGrants map[int64]map[string]bool

	ViewerArtifacts map[int64]bool // restricted artifacts that list the person or one of their areas
	ArtifactGrants  map[int64]map[string]bool

	// Skills: restricted skills that list the person or one of their areas,
	// and per-skill extra accesses (edit, restore).
	ViewerSkills map[int64]bool
	SkillGrants  map[int64]map[string]bool

	// Governança (ADR 046): items never approved yet, and whether the
	// company asks TI to approve.
	PendingApps      map[int64]bool
	PendingArtifacts map[int64]bool
	ITOn             bool

	// Disabled (Fase 0, ADR 048): the person was turned off. They may do
	// nothing, whatever their role, areas or ownerships say.
	Disabled bool
}

func (p *Person) Has(perm string) bool { return !p.Disabled && p.Perms[perm] }

// CanRegister: the role allows it, or the person leads an area.
func (p *Person) CanRegister() bool { return p.Has(RegisterApps) || (!p.Disabled && len(p.Leads) > 0) }

// SeesTeam: Equipe shows for whoever manages people, areas or roles, or leads an area.
func (p *Person) SeesTeam() bool {
	return p.Has(ManagePeople) || p.Has(ManageAreas) || p.Has(ManageRoles) || (!p.Disabled && len(p.Leads) > 0)
}

type App struct {
	ID, AreaID, OwnerID, BackupID int64 // BackupID 0 = no backup
	Restricted                    bool
}

type Can struct {
	View    bool `json:"view"`    // see it in the catalog and run it
	Edit    bool `json:"edit"`    // change the ficha
	Restore bool `json:"restore"` // go back to an older version
	Tech    bool `json:"tech"`    // see the technical part of the ficha
	Runs    bool `json:"runs"`    // see everyone's runs of this app
	Access  bool `json:"access"`  // cares for it: owner, backup, area (and archive, schedules)
	Grants  bool `json:"grants"`  // give and take extra accesses
	// Audience: open/restrict it and choose who uses it — only the area
	// leader or manage_areas (ADR 046).
	Audience bool `json:"audience"`
}

// For says what the person may do with one app. A restricted app is seen
// only by see_all_apps, the people and areas it lists, those who care for it
// (owner, backup, area leader), manage_areas, and whoever was given an extra
// access on it (per app or for its area). The company-wide boxes (edit,
// restore, technical part, everyone's runs) reach only apps the person sees.
func (p *Person) For(a App) Can {
	return p.forItem(a, p.ViewerApps[a.ID], p.AppGrants[a.ID], Grants, p.PendingApps[a.ID])
}

// ForArtifact follows the same rules as For, but viewers and per-item grants
// come from the artifact maps (an app with the same id never leaks in). Area
// grants and role permissions apply, but only the area grants that reach
// artifacts (edit, restore) reveal a restricted one. Artifacts never run, and Tech
// (which gates the access section) is just Edit or Restore.
func (p *Person) ForArtifact(a App) Can {
	c := p.forItem(a, p.ViewerArtifacts[a.ID], p.ArtifactGrants[a.ID], ArtifactGrants, p.PendingArtifacts[a.ID])
	if !c.View {
		return c
	}
	c.Tech = c.Edit || c.Restore
	c.Runs = false
	return c
}

// ForSkill follows ForArtifact with the skill maps. Skills never wait for
// approval: a new one is restricted to its own area, and only Audience (area
// leader or manage_areas) opens it wider.
func (p *Person) ForSkill(a App) Can {
	c := p.forItem(a, p.ViewerSkills[a.ID], p.SkillGrants[a.ID], ArtifactGrants, false)
	if !c.View {
		return c
	}
	c.Tech = c.Edit || c.Restore
	c.Runs = false
	return c
}

// forItem decides for one app or artifact; kinds lists the extra accesses
// that count for this kind of item (any of them reveals a restricted one).
func (p *Person) forItem(a App, viewer bool, itemGrants map[string]bool, kinds []string, pending bool) Can {
	if p.Disabled {
		return Can{}
	}
	leader := p.Leads[a.AreaID]
	cares := leader || a.OwnerID == p.ID || (a.BackupID != 0 && a.BackupID == p.ID)
	// Never approved: only who cares, the auditors, the admin and (with TI on)
	// TI see it, so they can approve; no grant or viewer list reveals it.
	approver := p.Has(ManageRoles) || (p.ITOn && p.Has(ApproveIT))
	if pending && !(cares || p.Has(SeeAllApps) || approver) {
		return Can{}
	}
	granted := func(g string) bool { return itemGrants[g] || p.AreaGrants[a.AreaID][g] }
	anyGrant := false
	for _, g := range kinds {
		anyGrant = anyGrant || granted(g)
	}
	if a.Restricted && !(p.Has(SeeAllApps) || viewer || cares || p.Has(ManageAreas) || anyGrant || (pending && approver)) {
		return Can{}
	}

	c := Can{View: true}
	c.Edit = cares || p.Has(EditAnyApp) || granted(GrantEdit)
	c.Restore = cares || p.Has(RestoreAnyApp) || granted(GrantRestore)
	c.Tech = c.Edit || c.Restore || p.Has(SeeTechAnyApp) || granted(GrantTech)
	c.Runs = leader || p.Has(SeeAllRuns) || granted(GrantRuns)
	c.Grants = leader || p.Has(ManageAreas)
	c.Access = cares || c.Grants
	c.Audience = c.Grants
	return c
}
