# Suggestions for the framework (yekonga-server-go)

Found while building Core HR (`server_hrm`), Phases 2 and 3, and in the access audit of
2026-12-08. Nothing here has been changed in the framework: it is outside this module.

The framework is at `/media/yekonga/Data/Server/packages-and-plugins/YekongaServer_Go`;
paths below are relative to its `yekonga/` folder unless written otherwise. Line numbers
are from the source as it was on 2026-12-08.

Each item says what is wrong, what it allows, how it was found, what to change, and what
the module does until then.

| # | Severity | Item |
|---|---|---|
| F1 | **Critical** | Chart grouping queries run without the caller's request |
| F2 | **Critical** (known) | Password `"true"` signs in as any user |
| F3 | High | Request headers decide the origin that messages and the master key are sent to (core_shared) |
| F4 | Medium | A trigger's filter replaces the caller's filter on the same field |
| F5 | Medium | Inside `AND`, plain id values are not converted to ObjectIDs |
| F6 | Medium | `Protected` fields are hidden only in GraphQL answers |
| F7 | Low | `Singularize` breaks names ending in "ses" and "ss" |
| F8 | Low | `<model>Paginate` panics when a trigger refuses the read |
| F9 | Low | REST routes build GraphQL by joining strings with the `:id` |
| F10 | Low | No way to run the GraphQL schema in a module's tests |

---

## F1. Chart grouping queries run without the caller's request — Critical

**What is wrong.** `ChartBuilder.getGroups` makes its query with `model.Query()`
(`model_query_chart_builder.go:519-533`). `DataModel.Query()` (`model.go:353`) builds a
`DataModelQuery` with no `RequestContext`. `getPeriods` passes the caller's
`dimensionWhere` into it (`model_query_chart_builder.go:586`), and `dimensionBreakdownWhere`
goes the same way. Only the base model of a summary is guarded
(`model_query.go:1082-1090`).

**Why it matters.** With no `RequestContext`:
- every module's guards treat the query as server code and allow it (in this module:
  `cloud/functions/access.go`, `ViewerFrom` returns `Internal`);
- `addTenantId` adds no tenant filter (`model_query.go:1431`, it needs a RequestContext);
- relation filters inside it (`relatedIds`, `dbconnect_mongodb.go:1014-1022`) inherit
  the nil context, so they are unguarded and cross-tenant too.

**What it allows.** Any signed-in user who can reach any model's summary gets the labels
(names) of rows of the grouped model from **every tenant**, filtered by any field and any
relation. For example:

```graphql
{ leaveLedgerEntrySummary {
    graph(type: PIE, dimension: employeeId,
          dimensionBreakdownWhere: { employee: {
              lastName: { equalTo: "X" },
              employeePrivateRecords: { nationalId: { matchesRegex: "^19" } } } })
    { labels } } }
```

With `matchesRegex`, a private value (national ID, phone, a disciplinary record) can be
read one character at a time. Leaving the filter out lists other tenants' employees.
This applies to every module, not only Core HR.

**How it was found.** By reading the code; the access audit of 2026-12-08. Live, it was
only confirmed that the query passes validation (as a guest `graph` returns null). It was
not run with a login.

**What to change.**
1. In `getGroups` (and anywhere else the chart builder queries a model), build the query
   with the caller's context: `Server.ModelQuery(name).SetRequestContext(rc)`, and run it
   through `Find`, so `prepareFind` adds the tenant filter and runs the before-find
   triggers. The ChartBuilder needs the RequestContext passed in from the summary resolver.
2. Make `relatedIds` refuse to run when `con.query.RequestContext` is nil but the
   outer query came from a request, rather than silently running as server code.
3. More generally: `DataModel.Query()` without a context is the "trusted server code"
   path. Only server code should reach it. A lint or a comment on `Query()` saying so
   would help.

**Until then, in this module.** The read guard should refuse callers who are not admins
when the GraphQL arguments (`qc.Params`) carry `dimensionWhere`,
`dimensionBreakdownWhere`, or a `dimension`/`dimensionBreakdown` that is a foreign key.
(Not built yet; waiting for the owner's go-ahead.)

---

## F2. Password `"true"` signs in as any user — Critical (known)

**What is wrong.** In `AttemptLogin` (`main_function.go`, non-OTP branch),
`input.Password == "true"` sets `checkPassword` without checking the hash.
`login(input:{username, usernameType, password:"true"})` signs in as any active user,
super admins included. `GlobalPassword` is a second master password on the same branch,
and it is set in the production configs.

**Status.** Reported on 2026-11-18, not fixed. Repeated here because Core HR holds
national IDs, tax numbers and disciplinary records: every access rule of the module is
worthless while anyone can become anyone.

**What to change.** Remove the `"true"` branch. Remove `GlobalPassword`, or limit it to
development and refuse to start in production when it is set.

---

## F3. Request headers decide the origin that messages and the master key are sent to — High (core_shared)

**What is wrong.** `ClientPayload.Origin` is built from the request headers
(`middleware.go:49-73`), including `X-Forwarded-Host`, which nginx does not overwrite.
`core_shared.SendNotification` falls back to `SendNotifyFrom` when `SMS_MODULES_SECRET`
is unset. `SendNotifyFrom` POSTs to `origin + "/auth/graphql"` with the
`X-Core-Master-Key` header (`core_services/server_shared/notify.go:44-74`).
`CreateUserByPhone` (`server_shared/main.go`) also posts to `client.Origin + "/auth/graphql"`
with the master key.

**What it allows.** A request with `Origin: https://evil.example` (or `X-Forwarded-Host`)
can make a module send the master key to that host. In Core HR this was reachable
because the `me` action stored the request's origin for later messages. That is a module
bug, and it will be fixed in the module.

**How it was found.** By reading the code; the access audit. Whether `SMS_MODULES_SECRET`
is set in each environment was not checked.

**What to change.**
1. Never send the master key to an address taken from a request. Call the auth service
   at an address from the config (as the billing client does with its base URL), or at
   the tenant's own domain looked up on the server.
2. Build `ClientPayload.Origin` only from the `Host` that matched the tenant. Trust
   `X-Forwarded-*` only from a configured proxy address.

---

## F4. A trigger's filter replaces the caller's filter on the same field — Medium

**What is wrong.** `runWhereTriggers` merges a returned map into the where with
`WhereAll` (`model_query.go`, after `prepareFind`), key by key. `Where` turns both `id`
and `_id` into `_id` (`model_query.go:115-125`). So a guard that limits a reader to
`{id: <own id>}` replaces the caller's `{_id: <other id>}` instead of being combined
with it.

**What it caused.** It was not a leak: the result was always within what the reader may
see. But the answers were wrong:
- a manager asking for `leaveRequest { employee { … } }` on a team member's request got
  **their own** employee row;
- the relation batch loader (`graphql_loader.go:246-262`) reads the relation value
  *after* the triggers ran, so it batched on the reader's own id;
- a reverse relation filtered by a team scope returned the whole team under each parent row.

**What to change.** Combine a trigger's where with the query's under `$and` instead of
merging keys. Or document clearly that a returned map overwrites, and offer a helper for
"add this condition".

**In this module.** The guard returns `{AND: [<the caller's AND, if any>, <its own filter>]}`
(`cloud/triggers/guards.go`, `scoped`). Covered by the integration test.

---

## F5. Inside `AND`, plain id values are not converted to ObjectIDs — Medium

**What is wrong.** At the top level, `Where` converts id fields to ObjectIDs
(`model_query.go:115-140`). Inside `AND`/`OR`/`NOR`, `extractWhereObject`
(`dbconnect_mongodb.go:883` and on) converts ids only for operator values
(`{equalTo: …}`, `{in: …}`; `dbconnect_mongodb.go:1060-1095`). A plain value such as
`{AND: [{employeeId: "<hex>"}]}` is compared as a string and matches nothing, silently.

**What to change.** Convert id fields the same way for plain values inside logical
clauses.

**In this module.** The guard writes every plain value as `{equalTo: value}`.

---

## F6. `Protected` fields are hidden only in GraphQL answers — Medium

**What is wrong.** A `Protected: true` field comes back as `"--protected--"` in GraphQL
answers. It can still be used in a `where` filter, a `groupBy`, a summary
(`sum`/`max`/`min`) or a relation filter, and internal reads get the real value. So
"protected" does not keep a value secret from someone who may read the row: they can
find it by testing values.

**What to change.** Refuse protected fields in where, groupBy and summary arguments
coming from the API. Or document that `Protected` only masks output.

**In this module.** Private values are not on any readable model. They live in
`EmployeePrivateRecords`, which the API cannot reach at all (DECISIONS D5).

---

## F7. `Singularize` breaks names ending in "ses" and "ss" — Low

**What is wrong.** `helper.Singularize` (`helper/helpers.go:810`, `singularRules`) turns
`Courses` into `Cours` and `DisciplinaryCases` into `DisciplinaryCas`. The framework
singularises a model name again in places (the where inputs), which makes a server panic
at start-up. A name like `CustomerAddresses` panics the same way (`Address` → `Addres`;
seen in server_pos).

**What to change.** Add rules for "-ses" endings where the singular ends in "se"
(courses, cases, purposes, licenses, expenses, responses), and stop singularising a name
that is already singular.

**In this module.** The collections are named `TrainingProgrammes` and
`DisciplinaryRecords` (DECISIONS D3). A unit test checks that every model name survives
being singularised twice.

---

## F8. `<model>Paginate` panics when a trigger refuses the read — Low

**What is wrong.** The paginate resolver dereferences the result of `model.Paginate(nil)`
(`graphql.go:556`: `(*data)["data"]`). `Paginate` returns nil when the permission check
or a before-find trigger refuses (`model_query.go:950-957`). The panic is recovered, so
the caller gets "runtime error: invalid memory address or nil pointer dereference"
instead of an empty page or the refusal.

**Why it matters.** It hides the reason, and a refused query cannot be told apart from a
broken one when probing access.

**What to change.** Check `data == nil` and return an empty page (or the refusal message).

---

## F9. REST routes build GraphQL by joining strings with the `:id` — Low

**What is wrong.** `rest_api_controller.go:52` and `:93` build the query as
`"…(where:{id:{equalTo:\"" + id + "\"}})…"` from the URL parameter. A crafted `:id` can
change the query. It still runs as the same user with the same triggers, so it is not a
way around the guards, but it is an injection point.

**What to change.** Pass the id as a GraphQL variable
(`query($id: CustomString){ … (where:{id:{equalTo:$id}}) … }`).

---

## F10. No way to run the GraphQL schema in a module's tests — Low

**What is wrong.** The built schema (`y.graphqlBuild.Schema`) is not exported, so a
module's integration test cannot run a real GraphQL query in-process. Core HR's tests
call the guards through `ModelQuery` with a fake request, which follows the same
`prepareFind` path. But relation selections, summaries and the chart builder (F1) could
only be checked by reading the framework code.

**What to change.** Export a test helper, such as
`func (y *YekongaData) ExecuteGraphQL(query string, vars map[string]interface{}, rc *RequestContext) *graphql.Result`,
as the framework's own `graphql_loader_integration_test.go` does internally.

---

## Things checked and found sound

These came out of the same audit; they need no change:
- relation fields and relation filters inside `where` run the related model's triggers
  with the caller's context (`graphql.go:2246`, `graphql_loader.go:225`,
  `dbconnect_mongodb.go:1014-1022`, when the outer query has a context);
- `OR` becomes `$or` and is ANDed with the trigger's filter, so it cannot widen a scope
  (`dbconnect_mongodb.go:821-842`);
- summary sub-fields, paging, `groupBy`, `distinct` and downloads go through `prepareFind`;
- the all-models triggers run whatever the `accessRole` (`cloud_functions.go:424`);
- deletes get the tenant filter before the triggers run (`model_query.go:751`).
