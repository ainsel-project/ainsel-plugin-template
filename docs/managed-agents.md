# Managed agents

A plugin whose job is to run agents on AInsel — an agent per role, wired to the
plugin's tools — faces a question the hello-world never asks: who owns those
agents? This template's answer, and the one every plugin built from it should
give: **the plugin**. It creates them, it is the only writer, and everything an
admin may change about them lives in one settings surface the plugin owns.

The pattern shipped in `ainsel-plugin-forgejo` PRs #31–#35 and is distilled
here; that plugin is the worked implementation, this template is the shape.
What follows is the rule; the reference is the detail.

## Created-only — never adopt

Every agent, persona, role image, connector, trigger and MCP row a plugin
manages is **created by the plugin** and tracked in its install record, keyed
by id. The wizard offers no "adopt the existing one" option, and no code path
accepts an externally-chosen id.

Adoption is what this rule replaces, and it was worth replacing: adopting a
resource made its prior state unknowable (the plugin could not tell its own
conventions from someone's hand-editing), split configuration between the
console and the wizard, and left plugin improvements unable to reach agents the
plugin did not create. A plugin that created a resource knows exactly what it
should hold — which is what makes the rest of this pattern possible.

**Sole writer** follows: the plugin never writes a managed resource it did not
create, and its Settings page is the only offered edit surface for the ones it
did. That is a convention until the hub can make it physical — see *managedBy*
below.

## Settings: global per role, with a dirty flag

Configuration that shapes every install — persona text, skill text, the LLM a
role runs on, MCP wiring values — is **global per role**, not per install: one
value for every install of that role (per-install overrides are a later round's
problem, not this skeleton's). Fields live one per `(role, field)` row, each
carrying:

- `value` — the admin's edit,
- `dirty` — set on the admin's first edit of the field,
- `default_version` — the shipped default the row was edited away from (or last
  re-adopted), so an upgrade can diff against the right text.

The skeleton is `internal/settings/` behind `GET/PUT /api/settings` — see
[backend.md](backend.md). It is in memory, because the template has no store to
put rows in; a real plugin persists them (the reference keeps the same columns
in a SQLite `settings` table, in the same file as its install records). A
refused PUT answers with a field-level error per bad field and writes nothing —
never a partial silent write.

**The winner rule** is what makes upgrades safe instead of destructive: when a
new plugin version ships better defaults, every *un-edited* field auto-adopts
the new default (`Store.AdoptDefaults`, run at startup, then reconciled out);
every *edited* field is kept, and the console surfaces it as "new version
available — apply?" with a per-field diff. Admin edits are never silently lost;
untouched agents improve after every upgrade.

## Membership is the plugin's, values are the admin's

Which skills an agent names, which MCP endpoints it gets, which tools it has —
that set is the **plugin manifest's**, read-only in the settings UI ("provided
by plugin vX"), and changes only when the plugin itself is upgraded. Settings
edit the *values* inside that fixed membership (a URL, a token env name, the
texts), never the membership. Fixed sets enforced in code are what let the
reconcile pass treat "different from desired" as drift rather than as a choice.

## Skill text is served, not pushed

An admin edits `skillText`; the skill the hub registered has to change. The
plugin does **not** push it anywhere: it serves the composed text — edited text
if present, shipped default otherwise — at the manifest's `skills[].path`, and
the hub's plugin sync re-fetches every declared skill's body on every pass
(30 s), upserting when the body changed. Admin edits reach the skill registry
in half a minute with **no new hub permission**, and a failed fetch keeps the
stored body — including across plugin pod restarts. Convergence is
self-healing, so there is nothing to notify anyone about.

This is why `/skills/` is the natural seam: `Config.Skills` is where a managed
plugin composes per request instead of serving embedded bytes (see the field
comment in `internal/server/server.go`). The template serves the embedded
document only.

## Reconcile is triggered, never timed

One pass, one engine: read what each managed resource currently is (`GetAgent`
and friends), compute the desired state — shipped defaults × settings, fixed
membership from the manifest — diff, and write **only the diffs**. These
resources are the plugin's own; writing exact values back is not overreach. It
updates the install records and logs a summary ("N updated, M refused"); a
refused write is a logged warning in the summary, never a halt.

Triggers, and only triggers:

| Trigger | Scope |
|---|---|
| A settings save (`PUT /api/settings`) | exactly the resources the saved fields own |
| Pod start after an upgrade | full pass, after `AdoptDefaults` has moved un-edited fields |
| Manual "Check now" (admin-gated) | full pass, answers with the per-resource summary |

**There is no periodic timer.** Timed drift-fixing loops turn every transient
hub problem into a recurring write storm; triggered passes make the same fix
happen when the reason for the drift happened.

## Fresh-start cutover — no migration

When a plugin adopts this pattern, installs made under the old layout cannot be
migrated: their resources may be adopted ones in unknown states, and their
configuration lives in wizard payloads the new model does not read. So there is
no migration. Every install record the new wizard writes stamps a **layout
version** (`LayoutVersion int`, e.g. `const LayoutManagedAgents = 1`); on
startup, a cutover pass retires every row that predates the current layout:

- delete every resource the row still tracks by id (the row is the plugin's
  promise that it created them — that promise is exactly what makes deleting
  them safe);
- **leave anything adopted standing**, and log it — safer than the old removal,
  which deleted adopted agents too;
- drop the row, log loudly, and let the wizard run once per install again.

The pass is idempotent: a crash or a refused delete just means the next start
re-runs it.

The template has no install store, so it has no rows to stamp and no cutover to
run — both are documented here rather than invented as dead code. A plugin with
installs puts the field on its install record and the pass at startup, before
the server serves.

## `managedBy` — phase 2

Sole-writership is currently a convention: the hub's REST API forces
`managedBy: "user"` on resources a plugin creates
(refinement of [ainsel#146](https://github.com/ainsel-project/ainsel/issues/146);
the follow-up is
[ainsel#190](https://github.com/ainsel-project/ainsel/issues/190), which would
let plugin-authenticated callers stamp `managedBy: "plugin-<id>"` at create
time). When it lands, plugins set the stamp, and #146's 409s and read-only
console make the convention physical: the console itself refuses edits to
resources the plugin owns. Until then, the convention is the whole protection —
create-only and sole-writer discipline in your own code is what keeps the
pattern honest.

## What the template carries, and what it leaves to you

| Part of the pattern | In the template | Why |
|---|---|---|
| Settings store: `(role, field)` rows, dirty flag, `default_version`, `AdoptDefaults` | **Skeleton** — `internal/settings/`, in memory | The data model and the winner rule are the pattern's core; two files, tests included. Persist the rows in your store when you have one |
| `GET/PUT /api/settings` | **Skeleton** — `internal/api/settings.go`, mounted when `Config.Settings` is set | Shows the API shape: full set always, batched edits all-or-nothing, field-level refusal. 401 rule plus admin gate |
| Reconcile pass | **Documented only** | There are no install records and no managed resources to reconcile — an engine over nothing would be an invented subsystem |
| Install records, layout version, startup cutover | **Documented only** | Same reason: the template has no store |
| Skill text composed from settings | **Pointed out** — the `Config.Skills` seam | The `/skills/` mount already exists; the overlay is three lines in a plugin that has the settings to overlay |
| Settings page in the UI | **Documented only** | The template's UI is the hello demo, not a settings form — a copier adds a page in `ui/src/` that renders `GET /api/settings` and PUTs edits back |
