variable "project" {
  description = "The Google Cloud project of the service and the dataset."
  type        = string
}

variable "region" {
  description = "Where Cloud Run runs the service."
  type        = string
  default     = "europe-west1"
}

variable "image" {
  description = "The service's first image. Deploys after it go by gcloud run deploy --source (README), which Terraform leaves alone."
  type        = string
  default     = "us-docker.pkg.dev/cloudrun/container/hello"
}

variable "service_name" {
  description = "The Cloud Run service's name."
  type        = string
  default     = "bento-reports"
}

variable "format_url" {
  description = "Where a version's report format is; {version} stands for 0.15.0."
  type        = string
  default     = "https://github.com/ThreeDotsLabs/homebrew-tap/releases/download/v{version}/report-format.binpb"
}

variable "cloudflare_account_id" {
  description = "The Cloudflare account the Worker is in."
  type        = string
}

variable "cloudflare_zone_id" {
  description = "The Cloudflare zone of hostname."
  type        = string
}

variable "hostname" {
  description = "The host bento sends reports to, under /a/."
  type        = string
  default     = "bento.threedots.tech"
}

variable "dns_record" {
  description = "Make hostname's DNS record (AAAA 100::, proxied). false where the name has a record already, proxied."
  type        = bool
  default     = true
}

variable "daily_query_tib" {
  description = "The most all of the project's queries may read a day, in TiB (BigQuery's quota per project); 0 sets none. In a project that sets its own, 0: two settings of one quota undo each other."
  type        = number
  default     = 1
}

variable "user_daily_query_tib" {
  description = "The most one person or account may read a day, in TiB (BigQuery's quota per user, for every user of the project); 0 sets none. In a project that sets its own, 0."
  type        = number
  default     = 0.25
}

variable "billing_account" {
  description = "The billing account (012345-6789AB-CDEF01) to put the project's monthly budget on; empty for none."
  type        = string
  default     = ""
}

variable "monthly_budget" {
  description = "The project's monthly spend, in the billing account's currency, whose half, 90% and whole (spent or forecast) mail the billing account's admins. The whole project's: in a shared one, everything in it counts."
  type        = number
  default     = 50
}
