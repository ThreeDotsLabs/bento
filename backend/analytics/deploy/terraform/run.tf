# The Cloud Run service and the secret only the edge knows.

resource "random_password" "edge" {
  length  = 48
  special = false
}

resource "google_secret_manager_secret" "edge" {
  project   = var.project
  secret_id = "${var.service_name}-edge"

  replication {
    auto {}
  }

  depends_on = [google_project_service.apis]
}

resource "google_secret_manager_secret_version" "edge" {
  secret      = google_secret_manager_secret.edge.id
  secret_data = random_password.edge.result
}

resource "google_secret_manager_secret_iam_member" "server_reads_edge" {
  project   = var.project
  secret_id = google_secret_manager_secret.edge.secret_id
  role      = "roles/secretmanager.secretAccessor"
  member    = "serviceAccount:${google_service_account.server.email}"
}

resource "google_cloud_run_v2_service" "server" {
  project  = var.project
  name     = var.service_name
  location = var.region
  ingress  = "INGRESS_TRAFFIC_ALL"
  # The service holds nothing: one whose first revision failed (Google's
  # "internal error" right after Cloud Run's API went on, 2026-11-27) is
  # made again by the next apply instead of blocking it.
  deletion_protection = false

  template {
    service_account = google_service_account.server.email
    # The first generation runs in 256 MiB; the second needs 512.
    execution_environment            = "EXECUTION_ENVIRONMENT_GEN1"
    max_instance_request_concurrency = 80
    timeout                          = "30s"

    scaling {
      min_instance_count = 0
      max_instance_count = 3
    }

    containers {
      image = var.image

      ports {
        container_port = 8080
      }

      resources {
        limits = {
          cpu    = "1"
          memory = "256Mi"
        }
        cpu_idle = true
      }

      env {
        name  = "BQ_PROJECT"
        value = var.project
      }
      env {
        name  = "BQ_DATASET"
        value = local.dataset
      }
      env {
        name  = "FORMAT_URL"
        value = var.format_url
      }
      env {
        name = "EDGE_SECRET"
        value_source {
          secret_key_ref {
            secret  = google_secret_manager_secret.edge.secret_id
            version = "latest"
          }
        }
      }
    }
  }

  # Deploys go by hand, gcloud run deploy --source (README): Terraform
  # makes the service and leaves its image, and what gcloud marks a
  # revision with, to them.
  lifecycle {
    ignore_changes = [template[0].containers[0].image, client, client_version]
  }

  depends_on = [
    google_secret_manager_secret_version.edge,
    google_secret_manager_secret_iam_member.server_reads_edge,
    google_bigquery_table_iam_member.server_appends,
  ]
}

# Anyone may call the service: the edge secret is what lets a request in,
# and it is only the Worker's.
resource "google_cloud_run_v2_service_iam_member" "public" {
  project  = var.project
  location = google_cloud_run_v2_service.server.location
  name     = google_cloud_run_v2_service.server.name
  role     = "roles/run.invoker"
  member   = "allUsers"
}

# Cloud Run logs each request with the caller's address and user agent:
# none of this service's request logs is kept. The server's own lines
# (one summary a minute) stay.
resource "google_logging_project_exclusion" "server_requests" {
  project     = var.project
  name        = "${var.service_name}-requests"
  description = "Cloud Run's request logs of ${var.service_name}: they hold the caller's address."
  filter = join(" AND ", [
    "resource.type = \"cloud_run_revision\"",
    "resource.labels.service_name = \"${var.service_name}\"",
    "log_name = \"projects/${var.project}/logs/run.googleapis.com%2Frequests\"",
  ])
}
