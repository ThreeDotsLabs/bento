# The edge: deploy/worker.js on <hostname>/a/*, and a rate limit in front
# of it.

resource "cloudflare_workers_script" "edge" {
  account_id         = var.cloudflare_account_id
  script_name        = "${var.service_name}-edge"
  content            = file("${path.module}/../worker.js")
  main_module        = "worker.js"
  compatibility_date = "2026-11-01"

  bindings = [
    {
      name = "ORIGIN"
      type = "plain_text"
      text = google_cloud_run_v2_service.server.uri
    },
    {
      name = "EDGE_SECRET"
      type = "secret_text"
      text = random_password.edge.result
    },
  ]
}

# The hostname in Cloudflare's DNS, through its proxy: a Worker's route
# runs only on a name the proxy serves. 100:: is an address nothing
# answers on; the Worker answers before it would be asked. Off
# (dns_record = false) where the name has a record already, which must
# then be proxied.
resource "cloudflare_dns_record" "edge" {
  count   = var.dns_record ? 1 : 0
  zone_id = var.cloudflare_zone_id
  name    = var.hostname
  type    = "AAAA"
  content = "100::"
  proxied = true
  ttl     = 1
  comment = "bento's report server: the Worker on /a/* answers"
}

resource "cloudflare_workers_route" "edge" {
  zone_id = var.cloudflare_zone_id
  pattern = "${var.hostname}/a/*"
  script  = cloudflare_workers_script.edge.script_name
}

# 100 requests in 10 seconds from one address, then 10 seconds blocked:
# far above what one office sends, low enough to keep a flood off Cloud
# Run. Ten seconds is the window Cloudflare's Free plan allows (a minute
# needs Pro).
# A zone has one http_ratelimit ruleset: if the zone has one already, put
# this rule in it instead.
resource "cloudflare_ruleset" "edge_rate_limit" {
  zone_id = var.cloudflare_zone_id
  name    = "${var.service_name} rate limit"
  kind    = "zone"
  phase   = "http_ratelimit"

  rules = [
    {
      description = "bento reports: 100 in 10 seconds per address"
      expression  = "(http.host eq \"${var.hostname}\" and starts_with(http.request.uri.path, \"/a/\"))"
      action      = "block"
      ratelimit = {
        characteristics     = ["cf.colo.id", "ip.src"]
        period              = 10
        requests_per_period = 100
        mitigation_timeout  = 10
      }
    },
  ]
}
