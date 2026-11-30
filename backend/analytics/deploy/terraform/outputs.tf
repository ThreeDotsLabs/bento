output "service_uri" {
  description = "The Cloud Run service's URL: the Worker's ORIGIN."
  value       = google_cloud_run_v2_service.server.uri
}

output "service_account" {
  description = "The server's service account."
  value       = google_service_account.server.email
}

output "dataset" {
  description = "The BigQuery dataset of the reports."
  value       = google_bigquery_dataset.reports.dataset_id
}
