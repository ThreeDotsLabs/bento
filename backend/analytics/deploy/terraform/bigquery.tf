# The dataset, its tables and the nightly query. Each table's columns
# are deploy/schema/<table>.json, BigQuery's own schema format, read
# here and by internal/bq's test, which holds the server's rows to them.

resource "google_bigquery_dataset" "reports" {
  project     = var.project
  dataset_id  = local.dataset
  location    = "EU"
  description = "bento usage reports (backend/analytics/deploy)"
  depends_on  = [google_project_service.apis]
}

resource "google_bigquery_table" "reports" {
  project                  = var.project
  dataset_id               = google_bigquery_dataset.reports.dataset_id
  table_id                 = "reports"
  require_partition_filter = true
  clustering               = ["install_id"]

  time_partitioning {
    type  = "DAY"
    field = "day"
  }

  schema = file("${path.module}/../schema/reports.json")
}

resource "google_bigquery_table" "paths" {
  project    = var.project
  dataset_id = google_bigquery_dataset.reports.dataset_id
  table_id   = "paths"
  clustering = ["version", "path"]

  schema = file("${path.module}/../schema/paths.json")
}

resource "google_bigquery_table" "daily_counts" {
  project                  = var.project
  dataset_id               = google_bigquery_dataset.reports.dataset_id
  table_id                 = "daily_counts"
  require_partition_filter = true
  clustering               = ["path", "actor"]

  time_partitioning {
    type  = "DAY"
    field = "day"
  }

  schema = file("${path.module}/../schema/daily_counts.json")
}

resource "google_bigquery_routine" "reports_once" {
  project      = var.project
  dataset_id   = google_bigquery_dataset.reports.dataset_id
  routine_id   = "reports_once"
  routine_type = "TABLE_VALUED_FUNCTION"
  language     = "SQL"
  description  = "The reports of first_day to last_day, each once."

  arguments {
    name      = "first_day"
    data_type = jsonencode({ typeKind = "DATE" })
  }
  arguments {
    name      = "last_day"
    data_type = jsonencode({ typeKind = "DATE" })
  }

  definition_body = <<-SQL
    SELECT *
    FROM `${var.project}.${local.dataset}.reports`
    WHERE day BETWEEN first_day AND last_day
    QUALIFY ROW_NUMBER() OVER (PARTITION BY install_id, launch_id, part ORDER BY received_at) = 1
  SQL

  depends_on = [google_bigquery_table.reports]
}

# Appending is all the server may do to the two tables: the Storage Write
# API needs tables.updateData to append and tables.get to open the
# table's default stream.
resource "google_project_iam_custom_role" "append" {
  project     = var.project
  role_id     = "bentoReportsAppend"
  title       = "Append bento reports"
  description = "Append rows to a table through the Storage Write API."
  permissions = ["bigquery.tables.get", "bigquery.tables.updateData"]
}

resource "google_bigquery_table_iam_member" "server_appends" {
  for_each = {
    reports = google_bigquery_table.reports.table_id
    paths   = google_bigquery_table.paths.table_id
  }
  project    = var.project
  dataset_id = google_bigquery_dataset.reports.dataset_id
  table_id   = each.value
  role       = google_project_iam_custom_role.append.name
  member     = "serviceAccount:${google_service_account.server.email}"
}

# The nightly query runs as its own account: it reads reports and
# rewrites a day of daily_counts.
resource "google_service_account" "nightly" {
  project      = var.project
  account_id   = "${var.service_name}-nightly"
  display_name = "bento reports' nightly daily_counts"
}

resource "google_project_iam_member" "nightly_jobs" {
  project = var.project
  role    = "roles/bigquery.jobUser"
  member  = "serviceAccount:${google_service_account.nightly.email}"
}

# It reads the dataset (reports, reports_once) and writes daily_counts
# alone: it can't delete or rewrite a report.
resource "google_bigquery_dataset_iam_member" "nightly_data" {
  project    = var.project
  dataset_id = google_bigquery_dataset.reports.dataset_id
  role       = "roles/bigquery.dataViewer"
  member     = "serviceAccount:${google_service_account.nightly.email}"
}

resource "google_bigquery_table_iam_member" "nightly_writes_daily_counts" {
  project    = var.project
  dataset_id = google_bigquery_dataset.reports.dataset_id
  table_id   = google_bigquery_table.daily_counts.table_id
  role       = "roles/bigquery.dataEditor"
  member     = "serviceAccount:${google_service_account.nightly.email}"
}

# The Data Transfer Service's own account, made here: Google makes it
# only some time after the API goes on, and the grant below needs it.
resource "google_project_service_identity" "transfer" {
  provider   = google-beta
  project    = var.project
  service    = "bigquerydatatransfer.googleapis.com"
  depends_on = [google_project_service.apis]
}

# A new service agent is unknown to IAM for a while after it is made
# ("does not exist", 2026-11-27): the grant waits a minute for it.
resource "time_sleep" "transfer_known" {
  create_duration = "60s"
  depends_on      = [google_project_service_identity.transfer]
}

# The Data Transfer Service acts as the nightly account.
resource "google_service_account_iam_member" "nightly_transfer_agent" {
  service_account_id = google_service_account.nightly.name
  role               = "roles/iam.serviceAccountTokenCreator"
  member             = "serviceAccount:${google_project_service_identity.transfer.email}"
  depends_on         = [time_sleep.transfer_known]
}

resource "google_bigquery_data_transfer_config" "daily_counts" {
  project              = var.project
  location             = "EU"
  display_name         = "bento daily_counts"
  data_source_id       = "scheduled_query"
  schedule             = "every day 03:00"
  service_account_name = google_service_account.nightly.email

  params = {
    query = file("${path.module}/../daily_counts.sql")
  }

  depends_on = [
    google_bigquery_routine.reports_once,
    google_bigquery_table.daily_counts,
    google_project_iam_member.nightly_jobs,
    google_bigquery_dataset_iam_member.nightly_data,
    google_bigquery_table_iam_member.nightly_writes_daily_counts,
    google_service_account_iam_member.nightly_transfer_agent,
  ]
}
