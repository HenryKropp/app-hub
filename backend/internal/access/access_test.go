package access

import "testing"

func person(id int64) *Person {
	return &Person{ID: id, Perms: map[string]bool{}, Leads: map[int64]bool{}, Member: map[int64]bool{},
		ViewerApps: map[int64]bool{}, AppGrants: map[int64]map[string]bool{}, AreaGrants: map[int64]map[string]bool{},
		ViewerArtifacts: map[int64]bool{}, ArtifactGrants: map[int64]map[string]bool{}}
}

var app = App{ID: 10, AreaID: 1, OwnerID: 1, BackupID: 2}

func TestColleagueOnOpenApp(t *testing.T) {
	c := person(9).For(app)
	if !c.View || c.Edit || c.Restore || c.Tech || c.Runs || c.Access || c.Grants {
		t.Fatalf("%+v", c)
	}
}

func TestOwnerAndBackupCareButDoNotSeeOthersRuns(t *testing.T) {
	for _, id := range []int64{1, 2} {
		c := person(id).For(app)
		if !c.View || !c.Edit || !c.Restore || !c.Tech || !c.Access || c.Runs || c.Grants {
			t.Fatalf("person %d: %+v", id, c)
		}
	}
}

func TestLeaderDoesEverythingInArea(t *testing.T) {
	p := person(5)
	p.Leads[1] = true
	c := p.For(App{ID: 10, AreaID: 1, OwnerID: 1, Restricted: true})
	if !(c.View && c.Edit && c.Restore && c.Tech && c.Runs && c.Access && c.Grants) {
		t.Fatalf("%+v", c)
	}
	if other := p.For(App{ID: 11, AreaID: 2, OwnerID: 1}); other.Edit || other.Grants {
		t.Fatalf("leader of area 1 in area 2: %+v", other)
	}
}

func TestRolePermissions(t *testing.T) {
	cases := []struct {
		perm string
		want func(Can) bool
	}{
		{EditAnyApp, func(c Can) bool { return c.Edit && c.Tech && !c.Restore && !c.Runs }},
		{RestoreAnyApp, func(c Can) bool { return c.Restore && c.Tech && !c.Edit }},
		{SeeTechAnyApp, func(c Can) bool { return c.Tech && !c.Edit }},
		{SeeAllRuns, func(c Can) bool { return c.Runs && !c.Tech }},
		{ManageAreas, func(c Can) bool { return c.Grants && c.Access && !c.Edit }},
	}
	for _, tc := range cases {
		p := person(9)
		p.Perms[tc.perm] = true
		if c := p.For(app); !tc.want(c) {
			t.Fatalf("%s: %+v", tc.perm, c)
		}
	}
}

func TestGrantsPerAppAndPerArea(t *testing.T) {
	p := person(9)
	p.AppGrants[10] = map[string]bool{GrantEdit: true}
	if c := p.For(app); !c.Edit || !c.Tech || c.Restore {
		t.Fatalf("app grant: %+v", c)
	}
	if c := p.For(App{ID: 11, AreaID: 1, OwnerID: 1}); c.Edit {
		t.Fatal("app grant leaked to another app")
	}
	q := person(9)
	q.AreaGrants[1] = map[string]bool{GrantRuns: true}
	if c := q.For(App{ID: 99, AreaID: 1, OwnerID: 1}); !c.Runs || c.Edit {
		t.Fatalf("area grant on a later app: %+v", c)
	}
}

func TestRestrictedVisibility(t *testing.T) {
	r := App{ID: 10, AreaID: 1, OwnerID: 1, Restricted: true}
	if person(9).For(r).View {
		t.Fatal("stranger sees restricted app")
	}
	v := person(9)
	v.ViewerApps[10] = true
	if c := v.For(r); !c.View || c.Edit {
		t.Fatalf("listed viewer: %+v", c)
	}
	all := person(9)
	all.Perms[SeeAllApps] = true
	if !all.For(r).View {
		t.Fatal("see_all_apps")
	}
	g := person(9)
	g.AppGrants[10] = map[string]bool{GrantRuns: true}
	if !g.For(r).View {
		t.Fatal("someone with an extra access must see the app")
	}
}

func TestRegisterAndTeam(t *testing.T) {
	if person(9).CanRegister() || person(9).SeesTeam() {
		t.Fatal("colleague")
	}
	l := person(9)
	l.Leads[1] = true
	if !l.CanRegister() || !l.SeesTeam() {
		t.Fatal("leader registers and sees Equipe")
	}
	c := person(9)
	c.Perms[RegisterApps] = true
	if !c.CanRegister() || c.SeesTeam() {
		t.Fatal("creator")
	}
}

// Company-wide role boxes reach only apps the person can see: on a restricted
// app they are not listed for, each one alone gives nothing at all.
func TestCompanyWidePermsDoNotRevealRestricted(t *testing.T) {
	r := App{ID: 10, AreaID: 1, OwnerID: 1, Restricted: true}
	for _, perm := range []string{RegisterApps, EditAnyApp, RestoreAnyApp, SeeTechAnyApp, SeeAllRuns, ManagePeople, ManageRoles} {
		p := person(9)
		p.Perms[perm] = true
		if c := p.For(r); c != (Can{}) {
			t.Fatalf("%s on a restricted app: %+v", perm, c)
		}
	}
	// Once the app is visible (see_all_apps or listed), the boxes apply.
	for _, perm := range []string{EditAnyApp, RestoreAnyApp, SeeTechAnyApp, SeeAllRuns} {
		p := person(9)
		p.Perms[perm] = true
		p.Perms[SeeAllApps] = true
		if c := p.For(r); !c.View || !c.Tech && !c.Runs {
			t.Fatalf("%s + see_all_apps: %+v", perm, c)
		}
		q := person(9)
		q.Perms[perm] = true
		q.ViewerApps[10] = true
		if c := q.For(r); !c.View || !c.Tech && !c.Runs {
			t.Fatalf("%s + viewer: %+v", perm, c)
		}
	}
}

func TestRestrictedVisibleToCarersAndGrants(t *testing.T) {
	r := App{ID: 10, AreaID: 1, OwnerID: 1, BackupID: 2, Restricted: true}
	for _, id := range []int64{1, 2} {
		if c := person(id).For(r); !c.View || !c.Access {
			t.Fatalf("carer %d: %+v", id, c)
		}
	}
	m := person(9)
	m.Perms[ManageAreas] = true
	if c := m.For(r); !c.View || !c.Access || !c.Grants {
		t.Fatalf("manage_areas: %+v", c)
	}
	for _, g := range Grants {
		a := person(9)
		a.AreaGrants[1] = map[string]bool{g: true}
		if !a.For(r).View {
			t.Fatalf("area grant %s must see the app", g)
		}
		p := person(9)
		p.AppGrants[10] = map[string]bool{g: true}
		if !p.For(r).View {
			t.Fatalf("app grant %s must see the app", g)
		}
	}
	other := person(9)
	other.AppGrants[11] = map[string]bool{GrantEdit: true}
	other.AreaGrants[2] = map[string]bool{GrantRuns: true}
	if c := other.For(r); c != (Can{}) {
		t.Fatalf("grants on other apps/areas: %+v", c)
	}
}

var artifact = App{ID: 10, AreaID: 1, OwnerID: 1, Restricted: true}

func TestForArtifactRestrictedHiddenWithoutViewer(t *testing.T) {
	p := person(9)
	if c := p.ForArtifact(artifact); c != (Can{}) {
		t.Fatalf("%+v", c)
	}
	p.ViewerArtifacts[10] = true
	if c := p.ForArtifact(artifact); !c.View {
		t.Fatalf("%+v", c)
	}
}

func TestForArtifactAreaGrantReachesArtifacts(t *testing.T) {
	p := person(9)
	p.AreaGrants[1] = map[string]bool{"edit": true}
	if c := p.ForArtifact(artifact); !c.View || !c.Edit || !c.Tech {
		t.Fatalf("%+v", c)
	}
}

func TestForArtifactRolePermsReach(t *testing.T) {
	p := person(9)
	p.Perms[EditAnyApp] = true
	p.Perms[RestoreAnyApp] = true
	p.Perms[SeeAllApps] = true
	if c := p.ForArtifact(artifact); !c.Edit || !c.Restore || !c.Tech {
		t.Fatalf("%+v", c)
	}
}

func TestForArtifactAppGrantDoesNotLeak(t *testing.T) {
	p := person(9)
	p.AppGrants[10] = map[string]bool{"edit": true}
	if c := p.ForArtifact(artifact); c.Edit || c.View {
		t.Fatalf("%+v", c)
	}
	p.ArtifactGrants[10] = map[string]bool{"edit": true}
	if c := p.ForArtifact(artifact); !c.Edit {
		t.Fatalf("%+v", c)
	}
}

func TestForArtifactNeverRuns(t *testing.T) {
	p := person(9)
	p.Perms[SeeAllRuns] = true
	p.Perms[SeeAllApps] = true
	if c := p.ForArtifact(artifact); !c.View || c.Runs || c.Tech {
		t.Fatalf("%+v", c)
	}
}

// Area-wide tech or runs accesses are app-only: they must not reveal a
// restricted artifact, while a restricted app still shows for them.
func TestForArtifactAreaAppOnlyGrantsDoNotReveal(t *testing.T) {
	for _, g := range []string{GrantTech, GrantRuns} {
		p := person(9)
		p.AreaGrants[1] = map[string]bool{g: true}
		if c := p.ForArtifact(artifact); c != (Can{}) {
			t.Fatalf("%s reveals artifact: %+v", g, c)
		}
		if c := p.For(artifact); !c.View {
			t.Fatalf("%s no longer reveals app: %+v", g, c)
		}
	}
}

// Governança (ADR 046): only the area leader (or manage_areas) chooses who
// uses an item; owner and backup still care for it.
func TestAudienceOnlyLeaderOrManageAreas(t *testing.T) {
	for _, id := range []int64{1, 2} {
		if c := person(id).For(app); !c.Access || c.Audience {
			t.Fatalf("owner/backup %d: %+v", id, c)
		}
	}
	l := person(5)
	l.Leads[1] = true
	if c := l.For(app); !c.Audience {
		t.Fatalf("leader: %+v", c)
	}
	m := person(6)
	m.Perms[ManageAreas] = true
	if c := m.For(app); !c.Audience {
		t.Fatalf("manage_areas: %+v", c)
	}
}

// A never-approved item is seen only by who cares for it, the leader, the
// auditors (see_all_apps), the admin (manage_roles) and, when the company
// turned TI on, approve_it. Grants and manage_areas do not reveal it.
func TestPendingHiddenFromGrantsAndManageAreas(t *testing.T) {
	g := person(7)
	g.AppGrants[10] = map[string]bool{GrantEdit: true}
	g.PendingApps = map[int64]bool{10: true}
	if c := g.For(app); c.View {
		t.Fatalf("grant holder sees pending app: %+v", c)
	}
	m := person(8)
	m.Perms[ManageAreas] = true
	m.PendingApps = map[int64]bool{10: true}
	if c := m.For(app); c.View {
		t.Fatalf("manage_areas sees pending app: %+v", c)
	}
	v := person(9)
	v.ViewerApps[10] = true
	v.PendingApps = map[int64]bool{10: true}
	if c := v.For(App{ID: 10, AreaID: 1, OwnerID: 1, Restricted: true}); c.View {
		t.Fatalf("viewer sees pending app: %+v", c)
	}
}

func TestPendingVisibleToOwnerLeaderAdminAndIT(t *testing.T) {
	cases := map[string]*Person{"owner": person(1), "backup": person(2), "leader": person(5), "auditor": person(6), "admin": person(7), "it": person(8)}
	cases["leader"].Leads[1] = true
	cases["auditor"].Perms[SeeAllApps] = true
	cases["admin"].Perms[ManageRoles] = true
	cases["it"].Perms[ApproveIT] = true
	cases["it"].ITOn = true
	for name, p := range cases {
		p.PendingApps = map[int64]bool{10: true}
		if c := p.For(app); !c.View {
			t.Fatalf("%s cannot see pending app: %+v", name, c)
		}
	}
	off := person(8)
	off.Perms[ApproveIT] = true
	off.PendingApps = map[int64]bool{10: true}
	if c := off.For(app); c.View {
		t.Fatalf("approve_it with TI off sees pending app: %+v", c)
	}
}

func TestPendingArtifact(t *testing.T) {
	g := person(7)
	g.ArtifactGrants[10] = map[string]bool{GrantEdit: true}
	g.PendingArtifacts = map[int64]bool{10: true}
	if c := g.ForArtifact(app); c.View {
		t.Fatalf("grant holder sees pending artifact: %+v", c)
	}
	if c := person(1).ForArtifact(app); !c.View {
		t.Fatalf("owner cannot see artifact: %+v", c)
	}
}

// A disabled person (Fase 0, ADR 048) keeps nothing: not the open apps, not
// what they own, not their role. Every path that loads access is closed at once.
func TestDisabledPersonCanNothing(t *testing.T) {
	p := person(1) // owner of app
	p.Perms[ManageRoles] = true
	p.Leads[1] = true
	p.Disabled = true
	if c := p.For(app); c != (Can{}) {
		t.Fatalf("app: %+v", c)
	}
	if c := p.ForArtifact(app); c != (Can{}) {
		t.Fatalf("artifact: %+v", c)
	}
	if p.Has(ManageRoles) || p.CanRegister() || p.SeesTeam() {
		t.Fatal("role still counts")
	}
}

func TestForSkillRestrictedToArea(t *testing.T) {
	skill := App{ID: 7, AreaID: 1, OwnerID: 3, Restricted: true}
	member := person(4)
	member.ViewerSkills = map[int64]bool{7: true}
	if c := member.ForSkill(skill); !c.View || c.Edit || c.Audience {
		t.Fatalf("member: %+v", c)
	}
	if c := person(8).ForSkill(skill); c != (Can{}) {
		t.Fatalf("outsider: %+v", c)
	}
	leader := person(5)
	leader.Leads[1] = true
	if c := leader.ForSkill(skill); !c.View || !c.Audience {
		t.Fatalf("leader: %+v", c)
	}
	if c := person(3).ForSkill(skill); !c.View || !c.Edit || c.Audience {
		t.Fatalf("owner: %+v", c)
	}
	auditor := person(6)
	auditor.Perms[SeeAllApps] = true
	if c := auditor.ForSkill(skill); !c.View {
		t.Fatalf("see_all_apps: %+v", c)
	}
	off := person(4)
	off.ViewerSkills = map[int64]bool{7: true}
	off.Disabled = true
	if c := off.ForSkill(skill); c != (Can{}) {
		t.Fatalf("disabled: %+v", c)
	}
	// An artifact viewer entry with the same id never reveals the skill.
	art := person(9)
	art.ViewerArtifacts[7] = true
	if c := art.ForSkill(skill); c.View {
		t.Fatalf("artifact viewer leaked: %+v", c)
	}
}
