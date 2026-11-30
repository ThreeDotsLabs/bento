# bento-reports

The server that takes the usage reports bento sends when sharing analytics
is on, and keeps them in BigQuery. A Go module of its own,
`github.com/ThreeDotsLabs/bento/backend/analytics`.

## How it works

```
bento ──POST /a/bento.reports.v1.ReportService/SendReport──▶ Cloudflare Worker (deploy/worker.js)
        on bento.threedots.tech: 100/10 s per address,        keeps 4 headers, adds Bento-Country
        then the Worker                                       and Bento-Edge-Secret, drops the address
                                                                     │
                                                                     ▼
                                          Cloud Run: cmd/bento-reports ──▶ BigQuery bento_reports
```

A request goes through, in order: the edge secret (403), the instance's
1,200 reports a minute (429), the body's size, 32 KB sent and 32 KB
gunzipped (413), the report's envelope (400), a version no bento could
have (400), 60 reports an hour per install (429; an id is the sender's
to make up, so this bounds only a bento that misbehaves), then the report's format and what it
unpacks to (413 past 256 entries in a list or map, 1,024 counters or
32 KB of JSON: a few hundred bytes of packed enums unpack to megabytes),
then the instance's bytes of rows, 5 MB a minute and 1 GB a day
(429: BigQuery bills bytes, and a row is 2 KB or 100), then one row
appended with the Storage Write API (200, or 503 when BigQuery fails).
Every 429 is bento's "later": it keeps the report a week and sends it
again, so a flood delays the counts and costs at most ~3 GB a day. Counters are only what the format names: an enum value
it doesn't name, or a map key of 1,000 or more, is dropped, and so is
every field the format doesn't name: the `raw` column of a report read
with its format holds only what the format names, so a small gzip body
can't buy a large row. A report kept raw (below) is bounded by the
body's limits alone.

The server compiles no report format in: a bento release adds counters,
fields and enum values without a change here or in BigQuery.

- **Envelope.** Fields 1 to 7 of `Report` never change (bento's
  `TestFormat_EnvelopeIsFixed`). `internal/envelope` reads them from the
  wire with `protowire`.
- **Format.** The envelope's `bento_version` names the release whose
  `report-format.binpb` (a FileDescriptorSet with imports) describes the
  report. `internal/format` fetches it once per version and keeps it in
  memory; a failed fetch is remembered for a minute and answers 503, so
  bento keeps the report and sends it again. A version without a format
  (404) is kept with `raw` only, and so is a build from source's
  (`bento_version { local: true }`, the row's version "local"), whose
  format is never fetched.
- **Row.** `internal/report` reads the report with `dynamicpb`: fields 8 to
  19 go into the `report` JSON column, the counters of fields 20 and up into
  `counters` (actor, path, n), one entry per counter that isn't zero. A
  `by_X` field is actor X; a repeated `{enum, uint32}` is one path per
  enum value (`languages.edited.GO`).
- **Paths.** The first time an instance sees a version, it writes every
  counter path that version can send to `paths`, so a query can find the
  counters that never move. Instances write them again as they start: read
  `paths` with `DISTINCT`.
- **Logs.** One line a minute: reports, rows, errors by kind. No id,
  header, body or address; Cloud Run's request logs are excluded
  (deploy/terraform/run.tf).

`deploy/schema/<table>.json` are the tables' columns, in BigQuery's own
schema format: Terraform makes the tables from them, and `internal/bq`'s
test holds the server's rows to them. `reports_once(first_day, last_day)`
reads each report once (a retried report is two rows). The nightly
`deploy/daily_counts.sql` sums yesterday's counters into `daily_counts`.
`cmd/bento-views` writes views with typed columns of the JSON parts from a
version's format:

```
go run ./cmd/bento-views report-format.binpb | bq query --use_legacy_sql=false
```

A view reads `reports`, so a query on it needs a filter on `day` too.

## Tests

```
go vet ./... && go test ./...
```

No test calls Google or GitHub: the handler's tests write to a fake, and
the format is `internal/formattest/testdata/format.binpb`, bento's
`proto/` at one point. After a change to the format, from the repository's
root:

```
buf build proto -o backend/analytics/internal/formattest/testdata/format.binpb --as-file-descriptor-set --exclude-source-info
cd backend/analytics && go test ./internal/views -update && go test ./...
```

The BigQuery rows are `proto/bento/analytics/v1/rows.proto`; after a change,
`buf generate` in `backend/analytics/`, and the same change in
`deploy/schema/<table>.json` (`internal/bq`'s test holds the rows to it:
names, order and types).

## Deploy

By hand: `make help` here. The Makefile runs the two steps below with
one set of variables (`BENTO_REPORTS_PROJECT`, `CLOUDFLARE_ACCOUNT_ID`,
`CLOUDFLARE_ZONE_ID`, `CLOUDFLARE_API_TOKEN`; the module's others as
`TF_VAR_<name>`), keeps Terraform's state in `~/.config/bento-reports`,
outside the repository, and `make check` tries both doors.

1. Make the service and everything around it with `deploy/terraform`, as
   a module, from a folder of your own outside this one (its state holds
   the edge secret), with the providers configured there (google,
   google-beta, cloudflare v5, random, time):

   ```hcl
   module "bento_reports" {
     source                = "git::ssh://git@github.com/ThreeDotsLabs/bento.git//backend/analytics/deploy/terraform?ref=REF"
     project               = "PROJECT"
     cloudflare_account_id = "..."
     cloudflare_zone_id    = "..."
   }
   ```

   Cloudflare's provider takes an API token, `CLOUDFLARE_API_TOKEN`,
   made once in the dashboard (My Profile › API Tokens) with Workers
   Scripts: Edit on the account, and Workers Routes: Edit, DNS: Edit and
   WAF: Edit on the zone. `wrangler login` gives no token Terraform can
   use for DNS and the rate limit.

   The module reads `../worker.js`, `../daily_counts.sql` and
   `../schema/`: copied elsewhere, `deploy/` goes whole. It makes the dataset (EU), the tables,
   `reports_once`, the nightly query, the service (0 to 3 instances, 256
   MiB) with a placeholder image, its account (append to `reports` and
   `paths`, nothing else), the edge secret, the log exclusion, the
   Worker, its route, the hostname's DNS record (AAAA 100::, proxied;
   `dns_record = false` where the name has one already) and the rate
   limit. A zone has one `http_ratelimit` ruleset: where the zone has one,
   move the rule into it. Its window is 10 seconds, the one Cloudflare's
   Free plan allows. The first apply can fail on the Data Transfer Service's
   account Google makes as its API goes on: apply again.

   The site's own Worker serves the rest of the hostname,
   `bento.threedots.tech/*`, through the same DNS record: without it the
   site is down too.

   Cost limits (`deploy/terraform/limits.tf`): every query of the project
   together reads at most `daily_query_tib` a day (1), one person or
   account `user_daily_query_tib` (0.25); `reports` and `daily_counts`
   take no query without a filter on `day`; with `billing_account` set, a
   monthly budget (`monthly_budget`, 50) mails the billing account's
   admins at half, 90% and all of it, and when the forecast passes it.
   The two quotas are the project's own: in a project that already sets
   them, pass 0 for both, or each apply undoes the other's.

2. Deploy the server, the first time and after every change, from
   `backend/analytics/`:

   ```
   gcloud run deploy bento-reports --source . --region europe-west1 --project PROJECT
   ```

   Cloud Build builds `Dockerfile` (no Docker here), keeps the image in
   Artifact Registry and starts a revision with the service's settings
   as Terraform made them. Terraform leaves the image to these deploys.

3. After a bento release, its views, from the release's
   `report-format.binpb`: `make views FORMAT=report-format.binpb`, with
   `bq` signed in.

Run locally against a real dataset, with application default
credentials:

```
EDGE_SECRET=dev BQ_PROJECT=PROJECT go run ./cmd/bento-reports
```
