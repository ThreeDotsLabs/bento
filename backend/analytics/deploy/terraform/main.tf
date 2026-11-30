# bento's report server: a Cloudflare Worker on <hostname>/a/* passes
# reports to a Cloud Run service, which appends them to BigQuery. See
# backend/analytics/README.md.

locals {
  # The dataset's name is in deploy/daily_counts.sql too.
  dataset = "bento_reports"
}

data "google_project" "this" {
  project_id = var.project
}

resource "google_project_service" "apis" {
  for_each = toset([
    "artifactregistry.googleapis.com",
    "bigquery.googleapis.com",
    "billingbudgets.googleapis.com",
    "cloudbuild.googleapis.com",
    "bigquerydatatransfer.googleapis.com",
    "bigquerystorage.googleapis.com",
    "iam.googleapis.com",
    "run.googleapis.com",
    "secretmanager.googleapis.com",
  ])
  project            = var.project
  service            = each.value
  disable_on_destroy = false
}

# The service's identity: it may append rows to reports and paths, read
# the edge secret, and nothing else.
resource "google_service_account" "server" {
  project      = var.project
  account_id   = var.service_name
  display_name = "bento report server"
}
