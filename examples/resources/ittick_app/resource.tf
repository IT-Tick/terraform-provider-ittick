resource "ittick_app" "site" {
  domain      = "example.com"
  type        = "node"
  version     = "24"
  source      = "git"
  git         = "https://github.com/example/site.git"
  branch      = "main"
  build       = "npm run build"
  mode        = "always"
  health_path = "/healthz"
  enabled     = true
}

# A deploy is a one-off: run it again when the tag changes.
resource "ittick_operation" "deploy" {
  domain    = ittick_app.site.domain
  operation = "deploy_app"
  input     = { ref = var.release_tag }
}

variable "release_tag" {
  type = string
}
