package handler

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/HenryKropp/app-hub/backend/internal/access"
	"github.com/HenryKropp/app-hub/backend/internal/bundle"
	"github.com/HenryKropp/app-hub/backend/internal/database/sqlc"
	"github.com/HenryKropp/app-hub/backend/internal/skillpack"
)

// Skills do Claude no Ziv (ADR 052): stored like artifacts, used by the
// person's Claude through the MCP. No approval: a new skill is restricted to
// its own area, and only Audience (area leader or manage_areas) opens it.

const msgSkillNotFound = "Skill não encontrada."

type skillSummaryJSON struct {
	ID          int64     `json:"id"`
	Name        string    `json:"name"`
	Description string    `json:"description"`
	Tags        []string  `json:"tags"`
	AreaID      int64     `json:"area_id"`
	Area        string    `json:"area"`
	OwnerName   string    `json:"owner_name"`
	Restricted  bool      `json:"restricted"`
	Version     int32     `json:"version"`
	HasScript   bool      `json:"has_script"`
	Users30d    int32     `json:"users_30d"`
	UpdatedAt   time.Time `json:"updated_at"`
}

type skillVersionJSON struct {
	Number       int32     `json:"number"`
	Size         int64     `json:"size"`
	FileCount    int32     `json:"file_count"`
	HasScript    bool      `json:"has_script"`
	Note         string    `json:"note"`
	AuthorName   string    `json:"author_name"`
	RestoredFrom *int32    `json:"restored_from"`
	CreatedAt    time.Time `json:"created_at"`
}

type skillFileJSON struct {
	Path string `json:"path"`
	Size int    `json:"size"`
}

type skillOpenRequestJSON struct {
	ByName string    `json:"by_name"`
	At     time.Time `json:"at"`
}

type skillDetailJSON struct {
	skillSummaryJSON
	OwnerID     int64                 `json:"owner_id"`
	BackupID    *int64                `json:"backup_id"`
	BackupName  string                `json:"backup_name"`
	Origin      string                `json:"origin"`
	Can         access.Can            `json:"can"`
	Versions    []skillVersionJSON    `json:"versions"`
	Current     int32                 `json:"current"`
	Files       []skillFileJSON       `json:"files"`
	SkillMD     string                `json:"skill_md"`
	OpenRequest *skillOpenRequestJSON `json:"open_request"`
	Leaders     []string              `json:"leaders"`
}

// skillInput is one version as sent by the browser or the MCP: a zip in
// base64, or the files themselves.
type skillInput struct {
	ZipBase64      string           `json:"zip_base64"`
	Files          []skillpack.File `json:"files"`
	Note           string           `json:"note"`
	ConfirmSecrets bool             `json:"confirm_secrets"`
}

func skillRef(s sqlc.Skill) access.App {
	return access.App{ID: s.ID, AreaID: s.AreaID, OwnerID: s.OwnerID, BackupID: s.BackupID.Int64, Restricted: s.Restricted}
}

// buildSkillPack opens and checks the folder sent; false = already answered.
func (h *Handler) buildSkillPack(w http.ResponseWriter, r *http.Request, in skillInput) (skillpack.Pack, bool) {
	if (in.ZipBase64 == "") == (len(in.Files) == 0) {
		writeError(w, http.StatusBadRequest, "Mande a pasta da skill em .zip ou o arquivo SKILL.md.")
		return skillpack.Pack{}, false
	}
	files := map[string][]byte{}
	if in.ZipBase64 != "" {
		data, err := base64.StdEncoding.DecodeString(in.ZipBase64)
		if err != nil {
			writeError(w, http.StatusBadRequest, "O envio não é um arquivo .zip válido.")
			return skillpack.Pack{}, false
		}
		res, err := bundle.Extract(data, bundle.SiteLimits)
		if err != nil {
			writeError(w, http.StatusBadRequest, err.Error())
			return skillpack.Pack{}, false
		}
		files = res.Files
	} else {
		for _, f := range in.Files {
			if _, dup := files[f.Path]; dup {
				writeError(w, http.StatusBadRequest, "A skill tem dois arquivos com o mesmo nome: "+f.Path+".")
				return skillpack.Pack{}, false
			}
			files[f.Path] = []byte(f.Content)
		}
	}
	p, err := skillpack.Build(files)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return p, false
	}
	// A script can run on the person's computer: with "Só pelo Claude", it
	// only comes through Claude, like an app's code.
	if p.HasScript && h.refuseOffChannel(w, r) {
		return p, false
	}
	if p.SecretCount > 0 && h.workspace != nil {
		settings, err := h.securityConfig(r.Context())
		if err != nil {
			internalError(w, "skill security policy", err)
			return p, false
		}
		if settings.BlockSecrets {
			writeJSON(w, http.StatusUnprocessableEntity, map[string]any{"code": "skill_secrets_blocked", "error": "Possíveis senhas ou chaves na skill. Retire as credenciais antes de enviar; a política da empresa não permite ignorar este bloqueio.", "secret_count": p.SecretCount})
			return p, false
		}
	}
	if p.SecretCount > 0 && !in.ConfirmSecrets {
		writeJSON(w, http.StatusConflict, map[string]any{
			"code":         "skill_secrets_confirmation_required",
			"error":        "Possíveis senhas ou chaves na skill. Revise os arquivos ou confirme o envio sem alterações.",
			"secret_count": p.SecretCount,
		})
		return p, false
	}
	return p, true
}

// addSkillVersion stores p as the next version. Run inside a transaction.
func addSkillVersion(ctx context.Context, q *sqlc.Queries, skillID int64, p skillpack.Pack, note string, authorID int64, restoredFrom pgtype.Int4) (sqlc.SkillVersion, error) {
	if err := q.LockSkill(ctx, skillID); err != nil {
		return sqlc.SkillVersion{}, err
	}
	next := int32(1)
	if last, err := q.LatestSkillVersion(ctx, skillID); err == nil {
		next = last.Number + 1
	} else if !errors.Is(err, pgx.ErrNoRows) {
		return sqlc.SkillVersion{}, err
	}
	blob := skillpack.Encode(p)
	sum := sha256.Sum256(blob)
	sha := hex.EncodeToString(sum[:])
	if err := q.PutCodeBlob(ctx, sqlc.PutCodeBlobParams{Sha256: sha, Content: blob, Size: int64(len(blob))}); err != nil {
		return sqlc.SkillVersion{}, err
	}
	v, err := q.CreateSkillVersion(ctx, sqlc.CreateSkillVersionParams{SkillID: skillID, Number: next, BlobSha256: sha, Size: p.Size,
		FileCount: int32(len(p.Files)), HasScript: p.HasScript, Note: strings.TrimSpace(note), RestoredFrom: restoredFrom,
		AuthorID: pgInt8(authorID), Channel: originOf(ctx)})
	if err != nil {
		return v, err
	}
	return v, q.TouchSkill(ctx, skillID)
}

// skillNameTaken answers 409 when another skill already has the name.
func skillNameTaken(w http.ResponseWriter, name string) {
	writeJSON(w, http.StatusConflict, map[string]any{"code": "skill_name_taken", "error": "Já existe uma skill chamada " + strconv.Quote(name) + ". Mude o name: no SKILL.md."})
}

// nameFree: no other skill (but self) uses the name, ignoring case.
func (h *Handler) skillNameFree(ctx context.Context, name string, self int64) (bool, error) {
	other, err := h.q.GetSkillByName(ctx, name)
	if errors.Is(err, pgx.ErrNoRows) {
		return true, nil
	}
	if err != nil {
		return false, err
	}
	return other.ID == self, nil
}

// skillFor loads the skill in the URL and what me can do with it. A skill the
// person can't see answers 404, like one that doesn't exist.
func (h *Handler) skillFor(w http.ResponseWriter, r *http.Request) (sqlc.Skill, sqlc.Person, *access.Person, access.Can, bool) {
	me, ok := h.currentPerson(w, r)
	if !ok {
		return sqlc.Skill{}, me, nil, access.Can{}, false
	}
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		writeError(w, http.StatusNotFound, msgSkillNotFound)
		return sqlc.Skill{}, me, nil, access.Can{}, false
	}
	s, err := h.q.GetSkill(r.Context(), id)
	if errors.Is(err, pgx.ErrNoRows) {
		writeError(w, http.StatusNotFound, msgSkillNotFound)
		return sqlc.Skill{}, me, nil, access.Can{}, false
	}
	if err != nil {
		internalError(w, "get skill", err)
		return sqlc.Skill{}, me, nil, access.Can{}, false
	}
	acc, err := h.loadAccess(r.Context(), me)
	if err != nil {
		internalError(w, "load access", err)
		return sqlc.Skill{}, me, nil, access.Can{}, false
	}
	can := acc.ForSkill(skillRef(s))
	if !can.View {
		writeError(w, http.StatusNotFound, msgSkillNotFound)
		return sqlc.Skill{}, me, nil, access.Can{}, false
	}
	return s, me, acc, can, true
}

// skillPack loads one version's pack (number 0 = the newest).
func (h *Handler) skillPack(ctx context.Context, skillID int64, number int32) (sqlc.SkillVersion, skillpack.Pack, error) {
	var (
		v   sqlc.SkillVersion
		err error
	)
	if number == 0 {
		v, err = h.q.LatestSkillVersion(ctx, skillID)
	} else {
		v, err = h.q.GetSkillVersion(ctx, sqlc.GetSkillVersionParams{SkillID: skillID, Number: number})
	}
	if err != nil {
		return v, skillpack.Pack{}, err
	}
	blob, err := h.q.GetCodeBlob(ctx, v.BlobSha256)
	if err != nil {
		return v, skillpack.Pack{}, err
	}
	p, err := skillpack.Decode(blob)
	return v, p, err
}

func (h *Handler) skillDetail(ctx context.Context, s sqlc.Skill, can access.Can) (skillDetailJSON, error) {
	area, err := h.q.GetArea(ctx, s.AreaID)
	if err != nil {
		return skillDetailJSON{}, err
	}
	owner, err := h.q.GetPerson(ctx, s.OwnerID)
	if err != nil {
		return skillDetailJSON{}, err
	}
	tags := s.Tags
	if tags == nil {
		tags = []string{}
	}
	d := skillDetailJSON{
		skillSummaryJSON: skillSummaryJSON{ID: s.ID, Name: s.Name, Description: s.Description, Tags: tags, AreaID: s.AreaID,
			Area: area.Name, OwnerName: owner.Name, Restricted: s.Restricted, UpdatedAt: s.UpdatedAt.Time},
		OwnerID: s.OwnerID, Origin: s.Origin, Can: can, Versions: []skillVersionJSON{}, Files: []skillFileJSON{}, Leaders: []string{},
	}
	if s.BackupID.Valid {
		backup, err := h.q.GetPerson(ctx, s.BackupID.Int64)
		if err != nil {
			return d, err
		}
		id := s.BackupID.Int64
		d.BackupID, d.BackupName = &id, backup.Name
	}
	versions, err := h.q.ListSkillVersions(ctx, s.ID)
	if err != nil {
		return d, err
	}
	for _, v := range versions {
		out := skillVersionJSON{Number: v.Number, Size: v.Size, FileCount: v.FileCount, HasScript: v.HasScript, Note: v.Note,
			AuthorName: v.AuthorName.String, CreatedAt: v.CreatedAt.Time}
		if v.RestoredFrom.Valid {
			n := v.RestoredFrom.Int32
			out.RestoredFrom = &n
		}
		d.Versions = append(d.Versions, out)
	}
	if len(d.Versions) > 0 {
		d.Current, d.Version, d.HasScript = d.Versions[0].Number, d.Versions[0].Number, d.Versions[0].HasScript
		_, p, err := h.skillPack(ctx, s.ID, d.Current)
		if err != nil {
			return d, err
		}
		d.SkillMD = p.SkillMD()
		for _, f := range p.Files {
			d.Files = append(d.Files, skillFileJSON{Path: f.Path, Size: len(f.Content)})
		}
	}
	if s.OpenRequestBy.Valid {
		by, err := h.q.GetPerson(ctx, s.OpenRequestBy.Int64)
		if err != nil {
			return d, err
		}
		d.OpenRequest = &skillOpenRequestJSON{ByName: by.Name, At: s.OpenRequestAt.Time}
	}
	leaders, err := h.q.ListAreaLeaders(ctx)
	if err != nil {
		return d, err
	}
	for _, l := range leaders {
		if l.AreaID == s.AreaID {
			d.Leaders = append(d.Leaders, l.Name)
		}
	}
	return d, nil
}

func (h *Handler) writeSkillDetail(w http.ResponseWriter, r *http.Request, me sqlc.Person, id int64, status int) {
	ctx := r.Context()
	s, err := h.q.GetSkill(ctx, id)
	if err != nil {
		internalError(w, "reload skill", err)
		return
	}
	acc, err := h.loadAccess(ctx, me)
	if err != nil {
		internalError(w, "load access", err)
		return
	}
	d, err := h.skillDetail(ctx, s, acc.ForSkill(skillRef(s)))
	if err != nil {
		internalError(w, "skill detail", err)
		return
	}
	writeJSON(w, status, d)
}

func (h *Handler) listSkills(w http.ResponseWriter, r *http.Request) {
	me, ok := h.currentPerson(w, r)
	if !ok {
		return
	}
	acc, err := h.loadAccess(r.Context(), me)
	if err != nil {
		internalError(w, "load access", err)
		return
	}
	rows, err := h.q.ListSkills(r.Context())
	if err != nil {
		internalError(w, "list skills", err)
		return
	}
	out := []skillSummaryJSON{}
	for _, s := range rows {
		ref := access.App{ID: s.ID, AreaID: s.AreaID, OwnerID: s.OwnerID, BackupID: s.BackupID.Int64, Restricted: s.Restricted}
		if !acc.ForSkill(ref).View {
			continue
		}
		tags := s.Tags
		if tags == nil {
			tags = []string{}
		}
		out = append(out, skillSummaryJSON{ID: s.ID, Name: s.Name, Description: s.Description, Tags: tags, AreaID: s.AreaID,
			Area: s.AreaName, OwnerName: s.OwnerName, Restricted: s.Restricted, Version: s.CurrentVersion, HasScript: s.HasScript,
			Users30d: s.Users30d, UpdatedAt: s.UpdatedAt.Time})
	}
	slices.SortStableFunc(out, func(x, y skillSummaryJSON) int { return y.UpdatedAt.Compare(x.UpdatedAt) })
	writeJSON(w, http.StatusOK, out)
}

func (h *Handler) createSkill(w http.ResponseWriter, r *http.Request) {
	me, ok := h.currentPerson(w, r)
	if !ok {
		return
	}
	acc, err := h.loadAccess(r.Context(), me)
	if err != nil {
		internalError(w, "load access", err)
		return
	}
	if !acc.CanRegister() {
		writeError(w, http.StatusForbidden, "Você não tem permissão para guardar skills.")
		return
	}
	var b struct {
		skillInput
		Tags   []string `json:"tags"`
		AreaID int64    `json:"area_id"`
	}
	if !readArtifactJSON(w, r, &b) {
		return
	}
	ctx := r.Context()
	if _, err := h.q.GetArea(ctx, b.AreaID); err != nil {
		writeError(w, http.StatusBadRequest, "Escolha uma área existente.")
		return
	}
	// A skill starts in an area of the person: another area sees it only
	// with its leader's OK (ADR 052).
	if !acc.Member[b.AreaID] && !acc.Leads[b.AreaID] && !acc.Has(access.ManageAreas) {
		if len(acc.Member) == 0 && len(acc.Leads) == 0 {
			writeError(w, http.StatusForbidden, "Você ainda não está em nenhuma área. Peça a quem cuida das áreas para incluir você em uma.")
		} else {
			writeError(w, http.StatusForbidden, "Você só guarda skills nas suas áreas. Guarde na sua e peça ao líder para mudar de área.")
		}
		return
	}
	p, ok := h.buildSkillPack(w, r, b.skillInput)
	if !ok {
		return
	}
	if free, err := h.skillNameFree(ctx, p.Name, 0); err != nil {
		internalError(w, "skill name", err)
		return
	} else if !free {
		skillNameTaken(w, p.Name)
		return
	}
	var s sqlc.Skill
	err = h.q.InTx(ctx, func(q *sqlc.Queries) error {
		var err error
		s, err = q.CreateSkill(ctx, sqlc.CreateSkillParams{Name: p.Name, Description: p.Description, Tags: normalizeTags(b.Tags),
			AreaID: b.AreaID, OwnerID: me.ID, Origin: originOf(ctx), CreatedBy: me.ID})
		if err != nil {
			return err
		}
		if err := q.AddSkillViewerArea(ctx, sqlc.AddSkillViewerAreaParams{SkillID: s.ID, AreaID: pgInt8(b.AreaID)}); err != nil {
			return err
		}
		_, err = addSkillVersion(ctx, q, s.ID, p, b.Note, me.ID, pgtype.Int4{})
		return err
	})
	if isUnique(err) {
		skillNameTaken(w, p.Name)
		return
	}
	if err != nil {
		internalError(w, "create skill", err)
		return
	}
	h.writeSkillDetail(w, r, me, s.ID, http.StatusCreated)
}

func (h *Handler) getSkill(w http.ResponseWriter, r *http.Request) {
	s, _, _, can, ok := h.skillFor(w, r)
	if !ok {
		return
	}
	d, err := h.skillDetail(r.Context(), s, can)
	if err != nil {
		internalError(w, "skill detail", err)
		return
	}
	writeJSON(w, http.StatusOK, d)
}

func (h *Handler) updateSkill(w http.ResponseWriter, r *http.Request) {
	s, me, _, can, ok := h.skillFor(w, r)
	if !ok {
		return
	}
	var b struct {
		Tags     []string `json:"tags"`
		BackupID *int64   `json:"backup_id"` // 0 = no backup
		AreaID   *int64   `json:"area_id"`
	}
	if !readJSON(w, r, &b) {
		return
	}
	ctx := r.Context()
	if b.AreaID != nil && *b.AreaID != s.AreaID {
		if !can.Audience {
			writeError(w, http.StatusForbidden, "Quem muda a área é o líder da área.")
			return
		}
		if _, err := h.q.GetArea(ctx, *b.AreaID); err != nil {
			writeError(w, http.StatusBadRequest, "Escolha uma área existente.")
			return
		}
	}
	if (b.Tags != nil || b.BackupID != nil) && !can.Edit {
		writeError(w, http.StatusForbidden, "Você não pode editar esta skill.")
		return
	}
	backup := s.BackupID
	if b.BackupID != nil {
		backup = pgtype.Int8{}
		if *b.BackupID != 0 {
			if _, err := h.q.GetPerson(ctx, *b.BackupID); err != nil {
				writeError(w, http.StatusBadRequest, "Escolha a pessoa reserva na lista.")
				return
			}
			backup = pgInt8(*b.BackupID)
		}
	}
	tags := s.Tags
	if b.Tags != nil {
		tags = normalizeTags(b.Tags)
	}
	err := h.q.InTx(ctx, func(q *sqlc.Queries) error {
		if err := q.UpdateSkillFicha(ctx, sqlc.UpdateSkillFichaParams{ID: s.ID, Tags: tags, BackupID: backup}); err != nil {
			return err
		}
		if b.AreaID != nil && *b.AreaID != s.AreaID {
			if err := q.SetSkillArea(ctx, sqlc.SetSkillAreaParams{ID: s.ID, AreaID: *b.AreaID}); err != nil {
				return err
			}
			// The area that sees a restricted skill moves with it.
			if s.Restricted {
				if err := q.RemoveSkillViewerArea(ctx, sqlc.RemoveSkillViewerAreaParams{SkillID: s.ID, AreaID: pgInt8(s.AreaID)}); err != nil {
					return err
				}
				return q.AddSkillViewerArea(ctx, sqlc.AddSkillViewerAreaParams{SkillID: s.ID, AreaID: pgInt8(*b.AreaID)})
			}
		}
		return nil
	})
	if err != nil {
		internalError(w, "update skill", err)
		return
	}
	h.writeSkillDetail(w, r, me, s.ID, http.StatusOK)
}

func (h *Handler) addSkillVersionRoute(w http.ResponseWriter, r *http.Request) {
	s, me, _, can, ok := h.skillFor(w, r)
	if !ok {
		return
	}
	if !can.Edit {
		writeError(w, http.StatusForbidden, "Você não pode mandar versões desta skill.")
		return
	}
	var b skillInput
	if !readArtifactJSON(w, r, &b) {
		return
	}
	p, ok := h.buildSkillPack(w, r, b)
	if !ok {
		return
	}
	h.storeSkillVersion(w, r, me, s, p, b.Note, pgtype.Int4{})
}

// storeSkillVersion saves p as the next version and follows its name.
func (h *Handler) storeSkillVersion(w http.ResponseWriter, r *http.Request, me sqlc.Person, s sqlc.Skill, p skillpack.Pack, note string, restoredFrom pgtype.Int4) {
	ctx := r.Context()
	if free, err := h.skillNameFree(ctx, p.Name, s.ID); err != nil {
		internalError(w, "skill name", err)
		return
	} else if !free {
		skillNameTaken(w, p.Name)
		return
	}
	err := h.q.InTx(ctx, func(q *sqlc.Queries) error {
		if _, err := addSkillVersion(ctx, q, s.ID, p, note, me.ID, restoredFrom); err != nil {
			return err
		}
		return q.UpdateSkillName(ctx, sqlc.UpdateSkillNameParams{ID: s.ID, Name: p.Name, Description: p.Description})
	})
	if isUnique(err) {
		skillNameTaken(w, p.Name)
		return
	}
	if err != nil {
		internalError(w, "add skill version", err)
		return
	}
	h.writeSkillDetail(w, r, me, s.ID, http.StatusCreated)
}

func (h *Handler) restoreSkillVersion(w http.ResponseWriter, r *http.Request) {
	s, me, _, can, ok := h.skillFor(w, r)
	if !ok {
		return
	}
	if !can.Restore {
		writeError(w, http.StatusForbidden, "Você não pode voltar versões desta skill.")
		return
	}
	n, err := strconv.ParseInt(r.PathValue("n"), 10, 32)
	if err != nil {
		writeError(w, http.StatusNotFound, "Versão não encontrada.")
		return
	}
	_, p, err := h.skillPack(r.Context(), s.ID, int32(n))
	if errors.Is(err, pgx.ErrNoRows) {
		writeError(w, http.StatusNotFound, "Versão não encontrada.")
		return
	}
	if err != nil {
		internalError(w, "skill version", err)
		return
	}
	h.storeSkillVersion(w, r, me, s, p, "Voltou para a versão "+strconv.Itoa(int(n)), pgtype.Int4{Int32: int32(n), Valid: true})
}

func (h *Handler) skillFile(w http.ResponseWriter, r *http.Request) {
	s, _, _, _, ok := h.skillFor(w, r)
	if !ok {
		return
	}
	var number int32
	if raw := r.URL.Query().Get("version"); raw != "" {
		n, err := strconv.ParseInt(raw, 10, 32)
		if err != nil {
			writeError(w, http.StatusNotFound, "Versão não encontrada.")
			return
		}
		number = int32(n)
	}
	_, p, err := h.skillPack(r.Context(), s.ID, number)
	if errors.Is(err, pgx.ErrNoRows) {
		writeError(w, http.StatusNotFound, "Versão não encontrada.")
		return
	}
	if err != nil {
		internalError(w, "skill pack", err)
		return
	}
	f, found := p.File(r.URL.Query().Get("path"))
	if !found {
		writeError(w, http.StatusNotFound, "Arquivo não encontrado nesta skill.")
		return
	}
	writeJSON(w, http.StatusOK, f)
}

func (h *Handler) recordSkillUse(w http.ResponseWriter, r *http.Request) {
	s, me, _, _, ok := h.skillFor(w, r)
	if !ok {
		return
	}
	ctx := r.Context()
	v, err := h.q.LatestSkillVersion(ctx, s.ID)
	if err != nil {
		internalError(w, "skill version", err)
		return
	}
	if err := h.q.InsertSkillUse(ctx, sqlc.InsertSkillUseParams{SkillID: s.ID, Version: v.Number, PersonID: me.ID, Channel: originOf(ctx)}); err != nil {
		internalError(w, "skill use", err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *Handler) deleteSkill(w http.ResponseWriter, r *http.Request) {
	s, _, acc, can, ok := h.skillFor(w, r)
	if !ok {
		return
	}
	if !can.Access && !acc.Has(access.ManageRoles) {
		writeError(w, http.StatusForbidden, "Só quem cuida da skill pode apagá-la.")
		return
	}
	if err := h.q.DeleteSkill(r.Context(), s.ID); err != nil {
		internalError(w, "delete skill", err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// requestSkillOpen: whoever edits a skill restricted to its area asks the
// leader to open it to the whole company.
func (h *Handler) requestSkillOpen(w http.ResponseWriter, r *http.Request) {
	s, me, _, can, ok := h.skillFor(w, r)
	if !ok {
		return
	}
	if !can.Edit {
		writeError(w, http.StatusForbidden, "Você não pode pedir isso para esta skill.")
		return
	}
	if !s.Restricted {
		writeError(w, http.StatusBadRequest, "Esta skill já está aberta para a empresa.")
		return
	}
	if err := h.q.SetSkillOpenRequest(r.Context(), sqlc.SetSkillOpenRequestParams{ID: s.ID, ByPerson: pgInt8(me.ID)}); err != nil {
		internalError(w, "skill open request", err)
		return
	}
	h.writeSkillDetail(w, r, me, s.ID, http.StatusOK)
}

func (h *Handler) cancelSkillOpen(w http.ResponseWriter, r *http.Request) {
	s, me, _, can, ok := h.skillFor(w, r)
	if !ok {
		return
	}
	if !can.Edit && !can.Audience {
		writeError(w, http.StatusForbidden, "Você não pode mudar este pedido.")
		return
	}
	if err := h.q.SetSkillOpenRequest(r.Context(), sqlc.SetSkillOpenRequestParams{ID: s.ID}); err != nil {
		internalError(w, "skill open request", err)
		return
	}
	h.writeSkillDetail(w, r, me, s.ID, http.StatusOK)
}

type skillOpenRequestRow struct {
	ID          int64     `json:"id"`
	Name        string    `json:"name"`
	Area        string    `json:"area"`
	RequestedBy string    `json:"requested_by"`
	At          time.Time `json:"at"`
}

// listSkillOpenRequests: the requests the person can decide (Audience).
func (h *Handler) listSkillOpenRequests(w http.ResponseWriter, r *http.Request) {
	me, ok := h.currentPerson(w, r)
	if !ok {
		return
	}
	ctx := r.Context()
	acc, err := h.loadAccess(ctx, me)
	if err != nil {
		internalError(w, "load access", err)
		return
	}
	rows, err := h.q.ListSkillOpenRequests(ctx)
	if err != nil {
		internalError(w, "skill open requests", err)
		return
	}
	out := []skillOpenRequestRow{}
	for _, row := range rows {
		s, err := h.q.GetSkill(ctx, row.ID)
		if err != nil {
			internalError(w, "get skill", err)
			return
		}
		if !acc.ForSkill(skillRef(s)).Audience {
			continue
		}
		out = append(out, skillOpenRequestRow{ID: row.ID, Name: row.Name, Area: row.AreaName, RequestedBy: row.RequestedBy, At: row.OpenRequestAt.Time})
	}
	writeJSON(w, http.StatusOK, out)
}
