# What keeps the bill small. BigQuery bills a query by the bytes it
# reads, so the limits are on reading:
#
#   - all of the project's queries read at most daily_query_tib a day;
#   - one person or account at most user_daily_query_tib a day, so a
#     query that reads everything by mistake stops long before that;
#   - reports and daily_counts take no query without a filter on day
#     (require_partition_filter, bigquery.tf), and reports_once reads
#     only the days it is given;
#   - a monthly budget mails the billing account's admins at half, 90%
#     and all of monthly_budget, and when the month's forecast passes it.
#
# Both quotas are the project's: in a project that sets its own, set
# these to 0, or the two settings undo each other at every apply.
# Writing is bounded before BigQuery: Cloudflare's rate limit per
# address (cloudflare.tf), 1,200 reports a minute an instance and 0 to 3
# instances (run.tf), each report at most 32 KB gunzipped, 32 KB of JSON
# and 1,024 counters, with no bytes the format doesn't name, and 5 MB of
# rows a minute and 1 GB a day an instance (cmd/bento-reports): ~3 GB a
# day at most, under Storage Write's free 2 TiB a month. (Its 60 reports an hour per install stops a bento that
# misbehaves, never a sender: the id is theirs to make up.) The quotas'
# unit is MiB.

resource "google_service_usage_consumer_quota_override" "query_per_day" {
  count          = var.daily_query_tib > 0 ? 1 : 0
  provider       = google-beta
  project        = var.project
  service        = "bigquery.googleapis.com"
  metric         = urlencode("bigquery.googleapis.com/quota/query/usage")
  limit          = urlencode("/d/project")
  override_value = tostring(floor(var.daily_query_tib * 1024 * 1024))
  force          = true
  depends_on     = [google_project_service.apis]
}

resource "google_service_usage_consumer_quota_override" "query_per_user_per_day" {
  count          = var.user_daily_query_tib > 0 ? 1 : 0
  provider       = google-beta
  project        = var.project
  service        = "bigquery.googleapis.com"
  metric         = urlencode("bigquery.googleapis.com/quota/query/usage")
  limit          = urlencode("/d/project/user")
  override_value = tostring(floor(var.user_daily_query_tib * 1024 * 1024))
  force          = true
  depends_on     = [google_project_service.apis]
}

resource "google_billing_budget" "monthly" {
  count           = var.billing_account == "" ? 0 : 1
  billing_account = var.billing_account
  display_name    = "${var.service_name}: project ${var.project}"

  budget_filter {
    projects = ["projects/${data.google_project.this.number}"]
  }

  amount {
    specified_amount {
      units = tostring(var.monthly_budget)
    }
  }

  threshold_rules {
    threshold_percent = 0.5
  }
  threshold_rules {
    threshold_percent = 0.9
  }
  threshold_rules {
    threshold_percent = 1.0
  }
  threshold_rules {
    threshold_percent = 1.0
    spend_basis       = "FORECASTED_SPEND"
  }

  depends_on = [google_project_service.apis]
}
