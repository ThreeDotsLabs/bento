# Deploying the report server by hand, from backend/analytics/. Terraform,
# gcloud, bq and the checks read the same variables. Set them once in your
# shell (or a file you source, outside the repository):
#
#   export BENTO_REPORTS_PROJECT=...      the Google Cloud project
#   export CLOUDFLARE_ACCOUNT_ID=...
#   export CLOUDFLARE_ZONE_ID=...         the zone of bento.threedots.tech
#   export CLOUDFLARE_API_TOKEN=...       README.md, Deploy, says what it may do
#
# Then: make infra (once, and after a change to deploy/), make deploy (the
# server's code, the first time and after every change), make check.
# The module's other variables go as TF_VAR_<name> (TF_VAR_daily_query_tib=0
# in a project with its own BigQuery quotas, TF_VAR_billing_account=...).

PROJECT ?= $(BENTO_REPORTS_PROJECT)
REGION ?= europe-west1
SERVICE ?= bento-reports
HOST ?= bento.threedots.tech
# Terraform's state and providers: the state holds the edge secret, so
# never in the repository.
STATE ?= $(HOME)/.config/bento-reports

METHOD = /bento.reports.v1.ReportService/SendReport
TF = terraform -chdir=deploy/terraform

export TF_VAR_project = $(PROJECT)
export TF_VAR_region = $(REGION)
export TF_VAR_service_name = $(SERVICE)
export TF_VAR_hostname = $(HOST)
export TF_VAR_cloudflare_account_id = $(CLOUDFLARE_ACCOUNT_ID)
export TF_VAR_cloudflare_zone_id = $(CLOUDFLARE_ZONE_ID)
export TF_DATA_DIR = $(STATE)/.terraform

.PHONY: help infra plan deploy check views

help:
	@echo "make infra    Terraform: dataset, tables, service, secret, Worker, DNS, limits (asks before it changes)"
	@echo "make plan     what make infra would change"
	@echo "make deploy   the server's code to Cloud Run (Cloud Build builds the Dockerfile)"
	@echo "make check    through the Worker 400, straight to Cloud Run 403"
	@echo "make views FORMAT=report-format.binpb   a release's BigQuery views"

infra: .need-cloudflare
	@mkdir -p -m 700 $(STATE)
	$(TF) init -input=false
	$(TF) apply -state=$(STATE)/terraform.tfstate; status=$$?; chmod 600 $(STATE)/terraform.tfstate*; exit $$status

plan: .need-cloudflare
	@mkdir -p -m 700 $(STATE)
	$(TF) init -input=false
	$(TF) plan -state=$(STATE)/terraform.tfstate

deploy: .need-project
	gcloud run deploy $(SERVICE) --source . --region $(REGION) --project $(PROJECT) --quiet

# A report with no body: 400 means the Worker, its secret and the server
# work (403 there is a secret that doesn't match); straight to Cloud Run,
# without the secret, 403.
check: .need-project
	@url=$$(gcloud run services describe $(SERVICE) --region $(REGION) --project $(PROJECT) --format='value(status.url)'); \
	edge=$$(curl -s -o /dev/null -w '%{http_code}' -X POST -H 'content-type: application/proto' --data-binary '' https://$(HOST)/a$(METHOD)); \
	direct=$$(curl -s -o /dev/null -w '%{http_code}' -X POST -H 'content-type: application/proto' --data-binary '' $$url$(METHOD)); \
	echo "through the Worker: $$edge (want 400)"; \
	echo "straight to Cloud Run: $$direct (want 403)"; \
	[ "$$edge" = 400 ] && [ "$$direct" = 403 ]

views: .need-project
	@[ -n "$(FORMAT)" ] || { echo "FORMAT=<a release's report-format.binpb>"; exit 1; }
	go run ./cmd/bento-views $(FORMAT) | bq query --project_id=$(PROJECT) --use_legacy_sql=false

.need-project:
	@[ -n "$(PROJECT)" ] || { echo "export BENTO_REPORTS_PROJECT=<the Google Cloud project>"; exit 1; }

.need-cloudflare: .need-project
	@[ -n "$(CLOUDFLARE_ACCOUNT_ID)" ] && [ -n "$(CLOUDFLARE_ZONE_ID)" ] || { echo "export CLOUDFLARE_ACCOUNT_ID and CLOUDFLARE_ZONE_ID"; exit 1; }
	@[ -n "$(CLOUDFLARE_API_TOKEN)" ] || { echo "export CLOUDFLARE_API_TOKEN=<an API token: README.md, Deploy>"; exit 1; }
