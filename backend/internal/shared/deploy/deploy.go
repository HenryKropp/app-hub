// Package deploy runs shared apps: test, publish (side by side), roll back,
// start, sleep, stop, unshare, copies. Everything that changes a shared
// app's state goes through here.
package deploy

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"regexp"
	"runtime/debug"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/HenryKropp/app-hub/backend/internal/database/sqlc"
	"github.com/HenryKropp/app-hub/backend/internal/manifest"
	"github.com/HenryKropp/app-hub/backend/internal/shared/appdb"
	"github.com/HenryKropp/app-hub/backend/internal/shared/engine"
	"github.com/HenryKropp/app-hub/backend/internal/shared/recipes"
	"github.com/HenryKropp/app-hub/backend/internal/shared/stage"
	"github.com/HenryKropp/app-hub/backend/internal/shared/tenant"
	"github.com/HenryKropp/app-hub/backend/internal/vault"
	"github.com/HenryKropp/app-hub/backend/internal/versions"
)

var (
	ErrBusy       = errors.New("Já existe uma publicação em andamento para este app.")
	ErrNoVault    = errors.New("Os apps compartilhados precisam da chave HUB_SECRET_KEY no servidor. Peça ao administrador para configurá-la.")
	ErrNoPrevious = errors.New("Não há versão anterior para voltar.")
	ErrNotShared  = errors.New("Este app ainda não é compartilhado.")
	ErrStopped    = errors.New("O app está parado. Use Ligar para ligá-lo de novo.")
	ErrBadSlug    = errors.New("O nome curto do app só pode ter letras minúsculas, números e hífens (sem dois hífens seguidos) para virar endereço.")
	// ErrFolderOutside: outside principal, an app is built only from its code kept in the Ziv.
	// ErrFolderUnreadable: the app's folder could not be read to detect its recipe.
	ErrFolderUnreadable = errors.New("Não consegui ler a pasta do app agora. Confira se o OneDrive está sincronizado e tente de novo.")
	ErrFolderOutside    = errors.New("Nesta empresa, um app com tela precisa ter o código guardado no Ziv. Suba o app pelo Claude Code (\"sobe esse programa para o Ziv\") e publique de novo.")
)

// LimitError is a company limit (apps published, memory per app) the action would pass.
type LimitError struct{ Msg string }

func (e *LimitError) Error() string { return e.Msg }

type Options struct {
	DataDir       string        // SHARED_DATA_DIR
	Domain        string        // SHARED_APPS_DOMAIN, ex.: "localhost:8080"
	Scheme        string        // "http" ou "https" (do BASE_URL do Ziv)
	HealthTimeout time.Duration // 90 s; testes usam 1 s

	Tenant      tenant.Tenant // the company; zero value = principal's names
	FolderRoot  string        // "" = any folder (principal); else apps build only from inside it
	MaxApps     int           // published apps in the company; 0 = no limit
	MaxMemoryMB int           // memory per app; 0 = no limit
	Slots       *Slots        // server-wide running limit, shared by every company; nil = none
	// Enabled says whether the company's screen apps are on (the Ziv owner
	// turns them on per company). nil = on. Off blocks building and starting;
	// stopping, unsharing, copies and sleep keep working.
	Enabled func(context.Context) bool
	// PorteiroDir is the folder shared with the porteiro (rules, log);
	// "" = no rules are written (tests that do not look at them).
	PorteiroDir string
}

// ErrSharedOff: the company's screen apps are turned off.
var ErrSharedOff = errors.New("Os apps com tela não estão ligados para esta empresa. Peça ao administrador do Ziv para ligá-los.")

func (s *Service) enabled(ctx context.Context) bool {
	return s.opt.Enabled == nil || s.opt.Enabled(ctx)
}

var slugRe = regexp.MustCompile(`^[a-z0-9]+(-[a-z0-9]+)*$`)

type Service struct {
	q     *sqlc.Queries
	eng   engine.Engine
	dbs   appdb.DBs
	vault *vault.Vault
	opt   Options
	spawn func(func())
	now   func() time.Time

	mu            sync.Mutex
	busy          map[int64]bool
	waking        map[int64]bool
	ports         map[int64]int     // app → porta da versão no ar
	testPorts     map[int64]int     // app → porta da caixa de teste
	testPasswords map[string]string // banco de teste → senha (só em memória)
	stages        map[int64]Stage   // implantação em montagem → etapa (MCP F1)
}

func New(q *sqlc.Queries, eng engine.Engine, dbs appdb.DBs, v *vault.Vault, opt Options) *Service {
	if opt.HealthTimeout == 0 {
		opt.HealthTimeout = 90 * time.Second
	}
	if opt.Scheme == "" {
		opt.Scheme = "http"
	}
	return &Service{q: q, eng: eng, dbs: dbs, vault: v, opt: opt,
		spawn: func(f func()) { go f() }, now: time.Now,
		busy: map[int64]bool{}, waking: map[int64]bool{}, ports: map[int64]int{}, testPorts: map[int64]int{},
		testPasswords: map[string]string{}}
}

// SetSpawn controls when background work runs (tests). Call before use.
func (s *Service) SetSpawn(fn func(func())) { s.spawn = fn }

// SetNow replaces the clock (tests). Call before use.
func (s *Service) SetNow(fn func() time.Time) { s.now = fn }

// Slug validates the app's slug for use in an address.
func (s *Service) Slug(appSlug string) (string, error) {
	if len(appSlug) > 40 || !slugRe.MatchString(appSlug) {
		return "", ErrBadSlug
	}
	return appSlug, nil
}

// CodeDir is where the Ziv keeps an app's code on the server.
func (s *Service) CodeDir(appID int64) string {
	return filepath.Join(s.opt.DataDir, "code", strconv.FormatInt(appID, 10))
}

// CheckFolder refuses, outside principal, a folder that is not inside the
// company's code folder (symlinks resolved), before anything reads it.
func (s *Service) CheckFolder(path string) error {
	if s.opt.FolderRoot == "" {
		return nil
	}
	root, err := filepath.EvalSymlinks(s.opt.FolderRoot)
	if err != nil {
		return ErrFolderOutside
	}
	real, err := filepath.EvalSymlinks(path)
	if err != nil || !strings.HasPrefix(real, root+string(filepath.Separator)) {
		return ErrFolderOutside
	}
	return nil
}

func (s *Service) AppURL(slug string) string { return s.opt.Scheme + "://" + slug + "." + s.opt.Domain }
func (s *Service) TestURL(slug string) string {
	return s.opt.Scheme + "://" + slug + "--teste." + s.opt.Domain
}

// Target is the host port (on 127.0.0.1) of the app's live (or test) container.
func (s *Service) Target(appID int64, test bool) (int, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	m := s.ports
	if test {
		m = s.testPorts
	}
	p, ok := m[appID]
	return p, ok
}

func (s *Service) setTarget(appID int64, test bool, port int) {
	s.mu.Lock()
	defer s.mu.Unlock()
	m := s.ports
	if test {
		m = s.testPorts
	}
	if port == 0 {
		delete(m, appID)
	} else {
		m[appID] = port
	}
}

func (s *Service) setTestPassword(db, pw string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if pw == "" {
		delete(s.testPasswords, db)
	} else {
		s.testPasswords[db] = pw
	}
}

func (s *Service) testPassword(db string) string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.testPasswords[db]
}

// Busy reports whether a test, publish, rollback, restore or unshare is
// running for the app in this Hub.
func (s *Service) Busy(appID int64) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.busy[appID]
}

// Hold marks the app busy while its code is rewritten, so no test or
// publish reads a half-written folder. The caller must call the returned func.
func (s *Service) Hold(appID int64) (func(), error) { return s.lock(appID) }

// lock marks the app busy; the caller must call the returned func when done.
func (s *Service) lock(appID int64) (func(), error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.busy[appID] {
		return nil, ErrBusy
	}
	s.busy[appID] = true
	return func() { s.mu.Lock(); delete(s.busy, appID); s.mu.Unlock() }, nil
}

// Configure creates or updates the shared_apps row from the manifest
// (marking the app shared, status draft if new).
func (s *Service) Configure(ctx context.Context, app sqlc.App, m manifest.Manifest) (sqlc.SharedApp, error) {
	rec, err := recipes.Detect(versions.LocalFolder{Root: app.FolderPath}, m)
	if err != nil && !errors.Is(err, recipes.ErrCommandLines) {
		// Without reading the folder the Ziv cannot tell whether the app needs
		// the browser's memory: saving now could leave Chromium with too little.
		return sqlc.SharedApp{}, ErrFolderUnreadable
	}
	return s.configure(ctx, app, m, rec)
}

// MinMemoryMB is the least memory the app can be given: the browser's, when
// its recipe brings the browser; 0 otherwise.
func (s *Service) MinMemoryMB(app sqlc.App, m manifest.Manifest) (int, error) {
	rec, err := recipes.Detect(versions.LocalFolder{Root: app.FolderPath}, m)
	if err != nil && !errors.Is(err, recipes.ErrCommandLines) {
		return 0, ErrFolderUnreadable
	}
	if rec.Browser {
		return recipes.BrowserMemoryMB, nil
	}
	return 0, nil
}

// configure is Configure with the app's recipe already detected.
func (s *Service) configure(ctx context.Context, app sqlc.App, m manifest.Manifest, rec recipes.Recipe) (sqlc.SharedApp, error) {
	slug, err := s.Slug(app.Slug)
	if err != nil {
		return sqlc.SharedApp{}, err
	}
	sh := manifest.Shared{Enabled: true}
	if m.Shared != nil {
		sh = *m.Shared
	}
	unset := sh.MemoryMB == 0
	sh = sh.WithDefaults()
	limit := s.opt.MaxMemoryMB
	// An app with the browser gets at least the browser's memory: Chromium
	// does not run in less, whatever was set before or the company's cap per
	// app. The screens refuse a lower value before saving (MinMemoryMB); this
	// covers an app that gained the browser after its memory was saved.
	if rec.Browser {
		if sh.MemoryMB < recipes.BrowserMemoryMB {
			sh.MemoryMB = recipes.BrowserMemoryMB
		}
		if limit > 0 && limit < recipes.BrowserMemoryMB {
			limit = recipes.BrowserMemoryMB
		}
	}
	if unset && limit > 0 && sh.MemoryMB > limit { // the default fits the company's cap
		sh.MemoryMB = limit
	}
	if limit > 0 && sh.MemoryMB > limit {
		return sqlc.SharedApp{}, &LimitError{Msg: fmt.Sprintf("Nesta empresa cada app com tela pode usar até %d MB de memória. Diminua a memória do app e tente de novo.", limit)}
	}
	return s.q.UpsertSharedApp(ctx, sqlc.UpsertSharedAppParams{
		AppID: app.ID, Slug: slug, AlwaysOn: sh.AlwaysOn, IdleMinutes: int32(sh.IdleMin), MemoryMb: int32(sh.MemoryMB),
		Cpus: numeric(sh.CPUs), HealthPath: sh.HealthPath, Port: int32(sh.Port), WantsDb: sh.Database == "postgres",
	})
}

type job struct {
	app  sqlc.App
	sa   sqlc.SharedApp
	m    manifest.Manifest
	dep  sqlc.SharedDeployment
	rec  recipes.Recipe
	by   int64 // 0: the Ziv itself (a refresh)
	test bool
	// replacing: the box replaces the app's own running one (update publish,
	// rollback), so it never waits for a free slot.
	replacing bool
	// checkText: a new version (test or publish) must show this text at the
	// health path before it takes the place of the one in the air (MCP F4).
	// Turning on an already known version (wake, rollback) does not check it.
	checkText string
}

// person is who started the job; nil when the Ziv did (a refresh).
func (j job) person() *int64 {
	if j.by == 0 {
		return nil
	}
	return &j.by
}

func (s *Service) Publish(ctx context.Context, app sqlc.App, m manifest.Manifest, by int64) (sqlc.SharedDeployment, error) {
	return s.begin(ctx, app, m, by, false, nil)
}

// publish is Publish with a func to call once the background job ends (nil
// for none). It is not called when publish returns an error.
func (s *Service) publish(ctx context.Context, app sqlc.App, m manifest.Manifest, by int64, after func()) (sqlc.SharedDeployment, error) {
	return s.begin(ctx, app, m, by, false, after)
}

func (s *Service) Test(ctx context.Context, app sqlc.App, m manifest.Manifest, by int64) (sqlc.SharedDeployment, error) {
	return s.begin(ctx, app, m, by, true, nil)
}

// begin checks everything that can be checked right away (so the person sees
// the error on the button), records the deployment and runs the rest in the
// background.
func (s *Service) begin(ctx context.Context, app sqlc.App, m manifest.Manifest, by int64, test bool, after func()) (sqlc.SharedDeployment, error) {
	if s.vault == nil {
		return sqlc.SharedDeployment{}, ErrNoVault
	}
	if !s.enabled(ctx) {
		return sqlc.SharedDeployment{}, ErrSharedOff
	}
	if err := s.eng.Available(ctx); err != nil {
		return sqlc.SharedDeployment{}, err
	}
	unlock, err := s.lock(app.ID)
	if err != nil {
		return sqlc.SharedDeployment{}, err
	}
	dep, j, err := s.prepare(ctx, app, m, by, test)
	if err != nil {
		unlock()
		return sqlc.SharedDeployment{}, err
	}
	s.spawn(func() {
		if after != nil {
			defer after()
		}
		defer unlock()
		defer s.recoverJob(j)
		defer s.setStage(j.dep.ID, "")
		s.runJob(context.Background(), j)
	})
	return dep, nil
}

// recoverJob turns a panic in a background job into a failed deployment (the
// deferred unlock then frees the app).
func (s *Service) recoverJob(j job) {
	r := recover()
	if r == nil {
		return
	}
	slog.Error("shared deploy panic", "app", j.app.ID, "deployment", j.dep.ID, "panic", r, "stack", string(debug.Stack()))
	ctx := context.Background()
	if d, err := s.q.GetDeployment(ctx, j.dep.ID); err == nil && d.Status != "building" {
		return // already recorded as finished; leave it as it is
	}
	s.fail(ctx, j, &failure{msg: "Erro inesperado no Ziv. Tente de novo; se repetir, avise o administrador.", log: fmt.Sprint(r)})
}

func (s *Service) prepare(ctx context.Context, app sqlc.App, m manifest.Manifest, by int64, test bool) (sqlc.SharedDeployment, job, error) {
	if err := s.CheckFolder(app.FolderPath); err != nil {
		return sqlc.SharedDeployment{}, job{}, err
	}
	rec, err := recipes.Detect(versions.LocalFolder{Root: app.FolderPath}, m)
	if err != nil {
		return sqlc.SharedDeployment{}, job{}, err
	}
	sa, err := s.configure(ctx, app, m, rec)
	if err != nil {
		return sqlc.SharedDeployment{}, job{}, err
	}
	if s.opt.MaxApps > 0 && !sa.CurrentDeploymentID.Valid {
		n, err := s.q.CountPublishedSharedApps(ctx)
		if err != nil {
			return sqlc.SharedDeployment{}, job{}, err
		}
		if n >= int64(s.opt.MaxApps) {
			return sqlc.SharedDeployment{}, job{}, &LimitError{Msg: fmt.Sprintf("Esta empresa já tem %d apps com tela publicados, o máximo do servidor. Deixe de compartilhar um deles para publicar outro.", s.opt.MaxApps)}
		}
	}
	if rec.Kind == "" {
		return sqlc.SharedDeployment{}, job{}, errors.New("O Ziv não sabe ligar este app. Veja a checagem para o que falta.")
	}
	if rec.Port == 0 {
		rec.Port = int(sa.Port)
	}
	missing, err := s.missingSettings(ctx, app.ID, m)
	if err != nil {
		return sqlc.SharedDeployment{}, job{}, err
	}
	if len(missing) > 0 {
		return sqlc.SharedDeployment{}, job{}, MissingSettings{Names: missing}
	}
	kind := "live"
	var expires pgtype.Timestamptz
	if test {
		kind = "test"
		expires = pgtype.Timestamptz{Time: s.now().Add(30 * time.Minute), Valid: true}
	}
	var versionID pgtype.Int8
	if v, err := s.q.LatestAppVersion(ctx, app.ID); err == nil {
		versionID = pgtype.Int8{Int64: v.ID, Valid: true}
	}
	dep, err := s.q.InsertDeployment(ctx, sqlc.InsertDeploymentParams{AppID: app.ID, VersionID: versionID, Kind: kind,
		Recipe: rec.Dockerfile, CreatedBy: pgtype.Int8{Int64: by, Valid: by != 0}, ExpiresAt: expires})
	if err != nil {
		if isUniqueViolation(err) {
			return sqlc.SharedDeployment{}, job{}, ErrBusy
		}
		return sqlc.SharedDeployment{}, job{}, err
	}
	if !test && !sa.CurrentDeploymentID.Valid {
		logErr(s.q.SetSharedStatus(ctx, sqlc.SetSharedStatusParams{AppID: app.ID, Status: "starting"}), "set status", "app", app.ID)
	}
	j := job{app: app, sa: sa, m: m, dep: dep, rec: rec, by: by, test: test}
	if m.Shared != nil {
		j.checkText = strings.TrimSpace(m.Shared.CheckText)
	}
	return dep, j, nil
}

// failure is what went wrong, in Portuguese, plus the log for "Ver detalhes".
type failure struct {
	limit *LimitError // the server was full: nothing is wrong with the app
	msg   string
	log   string
}

func (s *Service) runJob(ctx context.Context, j job) {
	var f *failure
	if j.test {
		f = s.runTest(ctx, j)
	} else {
		f = s.runPublish(ctx, j)
	}
	if f != nil {
		s.fail(ctx, j, f)
	}
}

// ErrNotBuilding means the deployment was no longer "building" when it was
// finished (another Hub process, or the supervisor, already cleared it).
var ErrNotBuilding = errors.New("a implantação não está mais em montagem")

// Finish records the end of a deployment that is still "building". It
// returns ErrNotBuilding when nothing was updated.
func (s *Service) Finish(ctx context.Context, p sqlc.FinishDeploymentParams) error {
	n, err := s.q.FinishDeployment(ctx, p)
	if err != nil {
		return err
	}
	if n == 0 {
		return ErrNotBuilding
	}
	return nil
}

// fail records a failed deployment (the version in the air does not change).
func (s *Service) fail(ctx context.Context, j job, f *failure) {
	f.log = s.MaskSecrets(ctx, j.app.ID, f.log)
	slog.Warn("shared deploy failed", "app", j.app.ID, "deployment", j.dep.ID, "msg", f.msg, "log", lastLines(f.log, 10))
	if !j.test && !j.sa.CurrentDeploymentID.Valid {
		logErr(s.q.SetSharedStatus(ctx, sqlc.SetSharedStatusParams{AppID: j.app.ID, Status: "draft", StatusMessage: f.msg}), "set status", "app", j.app.ID)
	}
	if err := s.Finish(ctx, sqlc.FinishDeploymentParams{ID: j.dep.ID, Status: "failed",
		Port: int32(j.rec.Port), BuildLog: lastLines(f.log, 60), ErrorMessage: f.msg}); errors.Is(err, ErrNotBuilding) {
		// Already recorded live/ready by this job (a later step failed), or cleared by someone else.
		logErr(s.q.FailFinishedDeployment(ctx, sqlc.FailFinishedDeploymentParams{ID: j.dep.ID, ErrorMessage: f.msg}), "fail finished deployment", "deployment", j.dep.ID)
	} else if err != nil {
		slog.Error("shared deploy: record failure", "deployment", j.dep.ID, "err", err)
	}
}

// build copies the folder and builds the image. It returns the image ID and the log.
func (s *Service) build(ctx context.Context, j job) (string, string, *failure) {
	dir := filepath.Join(s.opt.DataDir, "stage", strconv.FormatInt(j.dep.ID, 10))
	s.setStage(j.dep.ID, StageBuild)
	_ = os.RemoveAll(dir) // stage.Copy wants a fresh folder
	defer os.RemoveAll(dir)
	df, err := stage.Copy(versions.LocalFolder{Root: j.app.FolderPath}, dir, j.m.Outputs, j.rec)
	if errors.Is(err, stage.ErrTooBig) {
		return "", "", &failure{msg: "A pasta do app passa de 500 MB. Tire arquivos grandes que não são do app (ou liste-os no .dockerignore)."}
	}
	if err != nil {
		return "", "", &failure{msg: "Não foi possível ler a pasta do app. Confira se ela existe e está sincronizada.", log: err.Error()}
	}
	labels := map[string]string{engine.Label: strconv.FormatInt(j.app.ID, 10)}
	img, log, err := s.eng.Build(ctx, engine.BuildSpec{ContextDir: dir, DockerfilePath: df,
		Tag: s.opt.Tenant.ImageTag(j.sa.Slug, j.dep.ID), Labels: labels})
	if err != nil {
		full := log + "\n" + err.Error()
		return "", log, &failure{msg: "Não foi possível montar o app. " + explainBuild(full), log: full}
	}
	return img, log, nil
}

// start starts a container for the deployment and waits for health. On
// failure the container is removed.
func (s *Service) start(ctx context.Context, j job, img, dbName string) (string, int, *failure) {
	env, err := s.env(ctx, j.app.ID, j.m, j.sa, dbName, j.rec.Port, j.test)
	if err != nil {
		return "", 0, &failure{msg: "Não foi possível preparar as configurações do app.", log: err.Error()}
	}
	network := engine.AppNetwork(s.opt.Tenant.Key, j.app.ID)
	if j.test {
		network = engine.AppTestNetwork(s.opt.Tenant.Key, j.app.ID)
	}
	labels := map[string]string{engine.Label: strconv.FormatInt(j.app.ID, 10), engine.DeploymentLabel: strconv.FormatInt(j.dep.ID, 10),
		engine.MemoryLabel: strconv.Itoa(int(j.sa.MemoryMb))}
	eg, err := s.prepareEgress(ctx, network, labels)
	if err != nil {
		msg := "Não foi possível ligar o app no servidor."
		if errors.Is(err, engine.ErrPorteiro) {
			msg = engine.ErrPorteiro.Error()
		}
		return "", 0, &failure{msg: msg, log: err.Error()}
	}
	if eg != nil {
		if err := s.writeRules(ctx, network, j.app.ID, j.test, *eg, j.m, j.app.FolderPath); err != nil {
			return "", 0, &failure{msg: "Não foi possível preparar a lista de sites do app.", log: err.Error()}
		}
	}
	proxyEnv(env, eg)
	appDir := filepath.Join(s.opt.DataDir, "apps", strconv.FormatInt(j.app.ID, 10))
	name := s.opt.Tenant.ContainerName(j.sa.Slug, j.dep.ID, j.test)
	data := filepath.Join(appDir, "data")
	if j.test {
		data = filepath.Join(appDir, "test-data")
	}
	if err := os.MkdirAll(data, 0o755); err != nil {
		return "", 0, &failure{msg: "Não foi possível criar a pasta de dados do app no servidor.", log: err.Error()}
	}
	var owner *Owner
	if j.replacing {
		owner = &Owner{Workspace: s.opt.Tenant.Key, AppID: j.app.ID}
	}
	release, err := s.opt.Slots.Acquire(ctx, int(j.sa.MemoryMb), owner)
	if le := (*LimitError)(nil); errors.As(err, &le) {
		return "", 0, &failure{msg: le.Msg, limit: le}
	} else if err != nil {
		return "", 0, &failure{msg: "Não foi possível ligar o app no servidor.", log: err.Error()}
	}
	defer release()
	s.setStage(j.dep.ID, StageStart)
	cid, err := s.eng.Start(ctx, engine.StartSpec{Name: name, Image: img, Env: env, Port: j.rec.Port,
		MemoryMB: int(j.sa.MemoryMb), CPUs: toFloat(j.sa.Cpus), DataDir: data, Network: network, Labels: labels, Egress: eg})
	if err != nil {
		return "", 0, &failure{msg: "Não foi possível ligar o app no servidor.", log: err.Error()}
	}
	s.setStage(j.dep.ID, StageWaiting)
	if f := s.waitUp(ctx, cid, j.rec.Port, j.sa.HealthPath, j.checkText); f != nil {
		logErr(s.eng.Remove(ctx, cid), "remove container", "container", cid)
		return "", 0, f
	}
	st, err := s.eng.Inspect(ctx, cid)
	if err != nil || st.HostPort == 0 {
		logErr(s.eng.Remove(ctx, cid), "remove container", "container", cid)
		return "", 0, &failure{msg: "O app respondeu, mas o Ziv perdeu o caminho até ele. Tente de novo.", log: fmt.Sprint(err)}
	}
	return cid, st.HostPort, nil
}

// msgRecord is shown when the Hub could not record a finished swap.
const msgRecord = "Não foi possível registrar a versão nova no Ziv. Nada mudou no app; tente de novo em alguns minutos."

func (s *Service) runPublish(ctx context.Context, j job) *failure {
	if t, err := s.q.ListOpenTests(ctx, j.app.ID); err == nil { // encerra o teste em andamento
		for _, d := range t {
			logErr(s.EndTest(ctx, d.ID), "end test", "deployment", d.ID)
		}
	}
	live := j.sa.CurrentDeploymentID.Valid
	j.replacing = live
	if live && j.sa.WantsDb && j.sa.DbName != "" {
		depID := j.dep.ID
		s.setStage(j.dep.ID, StageBackup)
		if _, err := s.Backup(ctx, j.app.ID, "pre_deploy", &depID, j.person()); err != nil {
			return &failure{msg: "Não foi possível fazer a cópia de segurança antes de publicar. Nada mudou no app.", log: detail(err)}
		}
	}
	img, log, f := s.build(ctx, j)
	if f != nil {
		return f
	}
	dbName := ""
	if j.sa.WantsDb {
		s.setStage(j.dep.ID, StageDB)
		dbName = s.dbs.Name(j.app.ID)
		pw, err := s.dbPassword(ctx, j.app.ID)
		if err == nil {
			err = s.dbs.Ensure(ctx, dbName, pw)
		}
		if err == nil {
			err = s.q.SetSharedDBName(ctx, sqlc.SetSharedDBNameParams{AppID: j.app.ID, DbName: dbName})
		}
		if err != nil {
			s.discard(ctx, j, "", img)
			return &failure{msg: "Não foi possível preparar o banco do app.", log: log + "\n" + err.Error()}
		}
	}
	cid, port, f := s.start(ctx, j, img, dbName)
	if f != nil {
		s.discard(ctx, j, "", img)
		f.log = log + "\n" + f.log
		return f
	}
	s.setStage(j.dep.ID, StageSwap)
	// Record the new version (the only write with its image, container and
	// port), then point the app at it. Until both succeed the old version
	// stays in the air and the new one is thrown away.
	if err := s.Finish(ctx, sqlc.FinishDeploymentParams{ID: j.dep.ID, Status: "live", ImageID: img, ContainerID: cid,
		Port: int32(j.rec.Port), BuildLog: lastLines(log, 40)}); err != nil {
		s.discard(ctx, j, cid, img)
		return &failure{msg: msgRecord, log: log + "\n" + err.Error()}
	}
	prev := j.sa.CurrentDeploymentID
	if err := s.q.SetSharedDeployments(ctx, sqlc.SetSharedDeploymentsParams{AppID: j.app.ID,
		CurrentID: pgtype.Int8{Int64: j.dep.ID, Valid: true}, PreviousID: prev}); err != nil {
		s.discard(ctx, j, cid, img)
		return &failure{msg: msgRecord, log: log + "\n" + err.Error()}
	}
	// Troca: o porteiro passa a mandar para a nova, depois a antiga para.
	s.setTarget(j.app.ID, false, port)
	if live {
		if old, err := s.q.GetDeployment(ctx, prev.Int64); err != nil {
			logErr(err, "read old deployment", "deployment", prev.Int64)
		} else {
			if old.ContainerID != "" {
				logErr(s.eng.Remove(ctx, old.ContainerID), "remove old container", "container", old.ContainerID)
			}
			logErr(s.q.SetDeploymentContainer(ctx, sqlc.SetDeploymentContainerParams{ID: old.ID}), "clear container", "deployment", old.ID)
			logErr(s.q.SetDeploymentStatus(ctx, sqlc.SetDeploymentStatusParams{ID: old.ID, Status: "retired"}), "retire", "deployment", old.ID)
		}
		// A box from the Ziv or App Hub era lived on an old network; once it is gone the
		// network is an orphan (podman refuses while something still uses it).
		s.removeLegacyNetworks(ctx, j.app.ID)
		if j.sa.PreviousDeploymentID.Valid { // só a anterior guarda imagem
			if older, err := s.q.GetDeployment(ctx, j.sa.PreviousDeploymentID.Int64); err == nil && older.ImageID != "" {
				s.removeImage(ctx, j.sa.Slug, older.ID, older.ImageID)
			}
		}
	}
	logErr(s.q.SetSharedStatus(ctx, sqlc.SetSharedStatusParams{AppID: j.app.ID, Status: "running"}), "set status", "app", j.app.ID)
	logErr(s.q.SetSharedAccessNow(ctx, j.app.ID), "set access", "app", j.app.ID)
	if j.by == 0 {
		s.event(ctx, j.app.ID, nil, "O Ziv remontou "+s.versionLabel(ctx, j.dep)+" com a receita nova do servidor")
	} else {
		s.event(ctx, j.app.ID, &j.by, "Publicou "+s.versionLabel(ctx, j.dep))
	}
	return nil
}

func (s *Service) runTest(ctx context.Context, j job) *failure {
	if t, err := s.q.ListOpenTests(ctx, j.app.ID); err == nil { // um teste novo encerra o anterior
		for _, d := range t {
			if d.ID != j.dep.ID {
				logErr(s.EndTest(ctx, d.ID), "end test", "deployment", d.ID)
			}
		}
	}
	img, log, f := s.build(ctx, j)
	if f != nil {
		return f
	}
	dbName := ""
	dropDB := func() {
		if dbName != "" {
			logErr(s.dbs.Drop(ctx, dbName), "drop test db", "db", dbName)
			s.setTestPassword(dbName, "")
		}
	}
	if j.sa.WantsDb {
		dbName = s.dbs.TestName(j.app.ID, j.dep.ID)
		pw := appdb.NewPassword()
		err := s.dbs.Ensure(ctx, dbName, pw)
		if err == nil {
			err = s.q.SetDeploymentTestDB(ctx, sqlc.SetDeploymentTestDBParams{ID: j.dep.ID, TestDbName: dbName})
		}
		if err != nil {
			s.discard(ctx, j, "", img)
			dropDB()
			return &failure{msg: "Não foi possível preparar o banco de teste.", log: log + "\n" + err.Error()}
		}
		s.setTestPassword(dbName, pw)
	}
	cid, port, f := s.start(ctx, j, img, dbName)
	if f != nil {
		s.discard(ctx, j, "", img)
		dropDB()
		f.log = log + "\n" + f.log
		return f
	}
	if err := s.Finish(ctx, sqlc.FinishDeploymentParams{ID: j.dep.ID, Status: "ready", ImageID: img, ContainerID: cid,
		Port: int32(j.rec.Port), BuildLog: lastLines(log, 40)}); err != nil {
		s.discard(ctx, j, cid, img)
		dropDB()
		return &failure{msg: "Não foi possível registrar o teste no Ziv. Tente de novo em alguns minutos.", log: log + "\n" + err.Error()}
	}
	s.setTarget(j.app.ID, true, port)
	return nil
}

// EndTest removes a test deployment: container, image, test database and
// test data. A test still being built is refused (ErrBusy): its job would
// bring it back.
func (s *Service) EndTest(ctx context.Context, depID int64) error {
	d, err := s.q.GetDeployment(ctx, depID)
	if err != nil {
		return err
	}
	if d.Kind != "test" {
		return fmt.Errorf("deployment %d is not a test", depID)
	}
	if d.Status == "building" {
		return ErrBusy
	}
	if d.Status == "retired" {
		return nil // already ended: its data and target may now belong to a newer test
	}
	// A newer test that is already up owns the app's test data and route: an
	// older (lost) test only cleans up what is its own.
	newer := false
	if open, err := s.q.ListOpenTests(ctx, d.AppID); err == nil {
		for _, o := range open {
			if o.ID > d.ID && o.Status == "ready" {
				newer = true
			}
		}
	}
	if d.ContainerID != "" {
		logErr(s.eng.Remove(ctx, d.ContainerID), "remove test container", "container", d.ContainerID)
		s.dropNetwork(ctx, d.AppID, true)
	}
	if d.ImageID != "" {
		slug := ""
		if sa, err := s.q.GetSharedApp(ctx, d.AppID); err == nil {
			slug = sa.Slug
		}
		s.removeImage(ctx, slug, d.ID, d.ImageID)
	}
	var dropErr error
	if d.TestDbName != "" {
		if dropErr = s.dbs.Drop(ctx, d.TestDbName); dropErr != nil {
			slog.Error("shared: drop test db", "deployment", d.ID, "db", d.TestDbName, "err", dropErr)
		} else {
			s.setTestPassword(d.TestDbName, "")
		}
	}
	if !newer {
		logErr(os.RemoveAll(filepath.Join(s.opt.DataDir, "apps", strconv.FormatInt(d.AppID, 10), "test-data")), "remove test data", "app", d.AppID)
		s.setTarget(d.AppID, true, 0)
	}
	if dropErr != nil {
		return dropErr // not retired: the supervisor tries the drop again
	}
	if d.Status == "failed" {
		return nil
	}
	return s.q.SetDeploymentStatus(ctx, sqlc.SetDeploymentStatusParams{ID: d.ID, Status: "retired"})
}

// Rollback puts the previous version back in the air (optionally with the
// data from before the current version was published). If anything fails,
// the current version is put back as it was.
func (s *Service) Rollback(ctx context.Context, appID int64, withData bool, by int64) error {
	if !s.enabled(ctx) {
		return ErrSharedOff
	}
	unlock, err := s.lock(appID)
	if err != nil {
		return err
	}
	defer unlock()
	sa, err := s.q.GetSharedApp(ctx, appID)
	if err != nil {
		return ErrNotShared
	}
	if !sa.PreviousDeploymentID.Valid || !sa.CurrentDeploymentID.Valid {
		return ErrNoPrevious
	}
	cur, err := s.q.GetDeployment(ctx, sa.CurrentDeploymentID.Int64)
	if err != nil {
		return err
	}
	prev, err := s.q.GetDeployment(ctx, sa.PreviousDeploymentID.Int64)
	if err != nil {
		return err
	}
	if prev.ImageID == "" {
		return ErrNoPrevious
	}
	if app, err := s.q.GetApp(ctx, appID); err != nil {
		return err
	} else if err := s.CheckFolder(app.FolderPath); err != nil {
		return err
	}
	wasUp := sa.Status == "running" || sa.Status == "starting"
	var before sqlc.SharedBackup // "antes de restaurar": the data of now
	if withData {
		b, err := s.q.LatestPreDeployBackup(ctx, sqlc.LatestPreDeployBackupParams{AppID: appID, DeploymentID: pgtype.Int8{Int64: cur.ID, Valid: true}})
		if err != nil {
			return errors.New("Não há cópia de segurança de antes desta versão para voltar os dados.")
		}
		if before, err = s.restoreFile(ctx, sa, b, by); err != nil {
			s.bringBack(ctx, appID, wasUp)
			return err
		}
	}
	// undo puts the current version back (with today's data) after a failure.
	undo := func(msg string) error {
		if withData {
			if err := s.loadFile(ctx, sa.DbName, before.Path); err != nil {
				slog.Error("shared rollback: reload current data", "app", appID, "backup", before.ID, "err", err)
				msg += " O app continua na versão atual, mas os dados voltaram para antes dela. Os dados mais recentes estão na cópia \"antes de restaurar\" em Cópias."
				s.bringBack(ctx, appID, wasUp)
				return errors.New(msg)
			}
			s.bringBack(ctx, appID, wasUp)
		}
		return errors.New(msg + " Nada mudou: o app continua na versão atual.")
	}
	app, err := s.q.GetApp(ctx, appID)
	if err != nil {
		slog.Error("shared rollback: read app", "app", appID, "err", err)
		return undo("Não foi possível voltar a versão.")
	}
	m := manifestOf(app)
	port := int(prev.Port)
	if port == 0 {
		rec, _ := recipes.Detect(versions.LocalFolder{Root: app.FolderPath}, m)
		port = rec.Port
		if port == 0 {
			port = int(sa.Port)
		}
	}
	j := job{app: app, sa: sa, m: m, dep: prev, rec: recipes.Recipe{Port: port}, by: by, replacing: true}
	cid, hostPort, f := s.start(ctx, j, prev.ImageID, sa.DbName)
	if f != nil {
		slog.Warn("shared rollback failed", "app", appID, "deployment", prev.ID, "msg", f.msg, "log", lastLines(f.log, 10))
		return undo("A versão anterior não ligou: " + lowerFirst(f.msg))
	}
	if err := s.q.SetSharedDeployments(ctx, sqlc.SetSharedDeploymentsParams{AppID: appID,
		CurrentID: pgtype.Int8{Int64: prev.ID, Valid: true}, PreviousID: pgtype.Int8{Int64: cur.ID, Valid: true}}); err != nil {
		slog.Error("shared rollback: record swap", "app", appID, "err", err)
		logErr(s.eng.Remove(ctx, cid), "remove container", "container", cid)
		return undo("Não foi possível registrar a troca de versão no Ziv.")
	}
	s.setTarget(appID, false, hostPort)
	if cur.ContainerID != "" {
		logErr(s.eng.Remove(ctx, cur.ContainerID), "remove container", "container", cur.ContainerID)
	}
	s.removeLegacyNetworks(ctx, appID)
	logErr(s.q.SetDeploymentContainer(ctx, sqlc.SetDeploymentContainerParams{ID: cur.ID}), "clear container", "deployment", cur.ID)
	logErr(s.q.SetDeploymentContainer(ctx, sqlc.SetDeploymentContainerParams{ID: prev.ID, ContainerID: cid}), "set container", "deployment", prev.ID)
	logErr(s.q.SetDeploymentStatus(ctx, sqlc.SetDeploymentStatusParams{ID: prev.ID, Status: "live"}), "set live", "deployment", prev.ID)
	logErr(s.q.SetDeploymentStatus(ctx, sqlc.SetDeploymentStatusParams{ID: cur.ID, Status: "retired"}), "retire", "deployment", cur.ID)
	logErr(s.q.SetSharedStatus(ctx, sqlc.SetSharedStatusParams{AppID: appID, Status: "running"}), "set status", "app", appID)
	label := "Voltou para " + s.versionLabel(ctx, prev)
	if withData {
		label += " (com os dados de antes)"
	}
	s.event(ctx, appID, &by, label)
	return nil
}

// discard removes a container and an image that never went live.
func (s *Service) discard(ctx context.Context, j job, cid, img string) {
	if cid != "" {
		logErr(s.eng.Remove(ctx, cid), "discard container", "container", cid)
	}
	if img != "" {
		s.removeImage(ctx, j.sa.Slug, j.dep.ID, img)
	}
}

// removeImage drops a deployment's image. Two builds of the same code share
// one image under two tags, and podman refuses to remove an image by ID while
// it has more than one: so the deployment's own tag goes first (the image
// itself goes with its last tag), then the ID, for images that lost their
// tag. An ID still tagged by another deployment stays, quietly.
func (s *Service) removeImage(ctx context.Context, slug string, depID int64, img string) {
	if slug != "" {
		tag := s.opt.Tenant.ImageTag(slug, depID)
		logErr(s.eng.RemoveImage(ctx, tag), "remove image tag", "tag", tag)
	}
	if img != "" {
		if err := s.eng.RemoveImage(ctx, img); err != nil {
			slog.Debug("shared deploy: image kept (still tagged or in use)", "image", img, "err", err)
		}
	}
}

// bringBack turns the current version on again after an operation stopped
// it and then failed (only if it was up before and is not up now).
func (s *Service) bringBack(ctx context.Context, appID int64, wasUp bool) {
	if !wasUp {
		return
	}
	if _, up := s.Target(appID, false); up {
		return
	}
	if err := s.run(ctx, appID); err != nil {
		slog.Error("shared: bring the app back", "app", appID, "err", err)
	}
}

// logErr logs a best-effort step that failed.
func logErr(err error, what string, args ...any) {
	if err != nil {
		slog.Error("shared: "+what, append(args, "err", err)...)
	}
}

func lowerFirst(s string) string {
	if s == "" {
		return s
	}
	r := []rune(s)
	return strings.ToLower(string(r[0])) + string(r[1:])
}

func numeric(f float64) pgtype.Numeric {
	var n pgtype.Numeric
	_ = n.Scan(strconv.FormatFloat(f, 'f', 2, 64))
	return n
}

func toFloat(n pgtype.Numeric) float64 {
	f, _ := n.Float64Value()
	return f.Float64
}

func isUniqueViolation(err error) bool {
	var pe *pgconn.PgError
	return errors.As(err, &pe) && pe.Code == "23505"
}

func lastLines(s string, n int) string {
	lines := strings.Split(strings.TrimRight(s, "\n"), "\n")
	if len(lines) > n {
		lines = lines[len(lines)-n:]
	}
	return strings.Join(lines, "\n")
}

// explainBuild recognizes common build errors and says what to do.
func explainBuild(log string) string {
	switch {
	case strings.Contains(log, "docker://localhost/"), strings.Contains(log, "no stage or image found"),
		strings.Contains(log, "referred to by ID"):
		// The build always pulls (engine.Podman.Build): a name of an image
		// kept on the server, or an image id, is refused on purpose.
		return "A receita usa uma imagem guardada no servidor. Por segurança, o Ziv só aceita imagens baixadas da internet, com o endereço completo (por exemplo docker.io/library/python:3.12-slim)."
	case strings.Contains(log, "No matching distribution found"), strings.Contains(log, "Could not find a version"):
		return "Uma biblioteca da lista não foi encontrada. Confira os nomes no requirements.txt."
	case strings.Contains(log, "npm ERR!") && strings.Contains(log, "ci"):
		return "As bibliotecas do Node não instalaram. Rode npm install no app e salve o package-lock.json."
	case strings.Contains(log, "no such file or directory"), strings.Contains(log, "COPY failed"):
		return "Falta um arquivo que a receita usa. Veja os detalhes."
	case strings.Contains(log, "toomanyrequests"), strings.Contains(log, "dial tcp"):
		return "O servidor não conseguiu baixar a base da receita. Tente de novo em alguns minutos."
	}
	return "Veja os detalhes para o motivo."
}

func manifestOf(app sqlc.App) manifest.Manifest {
	var m manifest.Manifest
	_ = json.Unmarshal(app.Manifest, &m)
	return m
}

func (s *Service) versionLabel(ctx context.Context, d sqlc.SharedDeployment) string {
	if d.VersionID.Valid {
		if v, err := s.q.GetAppVersionByID(ctx, d.VersionID.Int64); err == nil {
			return fmt.Sprintf("a versão %d", v.Number)
		}
	}
	return "a versão atual"
}

func (s *Service) event(ctx context.Context, appID int64, by *int64, label string) {
	raw, _ := json.Marshal([]manifest.Change{{Field: "shared", Label: label}})
	var err error
	if by == nil {
		err = s.q.InsertHubChange(ctx, sqlc.InsertHubChangeParams{AppID: appID, Changes: raw})
	} else {
		err = s.q.InsertAppChange(ctx, sqlc.InsertAppChangeParams{AppID: appID, PersonID: pgtype.Int8{Int64: *by, Valid: true}, Changes: raw})
	}
	if err != nil {
		slog.Warn("shared event", "app", appID, "err", err)
	}
}

// removeLegacyNetworks drops the networks Kova and the App Hub gave the app.
// Only principal ever had them.
func (s *Service) removeLegacyNetworks(ctx context.Context, appID int64) {
	if !s.opt.Tenant.Principal() {
		return
	}
	for _, n := range engine.LegacyAppNetworks(appID) {
		logErr(s.eng.RemoveNetwork(ctx, n), "remove legacy network", "app", appID)
	}
}
