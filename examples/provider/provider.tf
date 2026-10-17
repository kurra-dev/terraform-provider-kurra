terraform {
  required_providers {
    kurra = {
      source = "kurra-dev/kurra"
    }
  }
}

provider "kurra" {
  # endpoint/token also fall back to the KURRA_ENDPOINT/KURRA_TOKEN
  # environment variables; prefer those over hardcoding a token here.
  endpoint = "https://kurra.example.com"
  token    = var.kurra_token
}

variable "kurra_token" {
  type      = string
  sensitive = true
}
